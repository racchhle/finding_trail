package workspace

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s *Server) inventory(c *gin.Context) {
	if !pentester(c) {
		return
	}
	ownership := c.Query("ownership")
	switch ownership {
	case "", "pending", "confirmed", "excluded":
	default:
		fail(c, 400, "Filter kepemilikan tidak valid")
		return
	}
	s.list(c, `WITH records AS (
		SELECT value,environment,'Scope' AS source,NULL::timestamptz first_seen,NULL::timestamptz last_seen
		FROM assets WHERE project_id=$1
		UNION ALL
		SELECT address,environment,source,first_seen,last_seen FROM inventory_evidence
		CROSS JOIN LATERAL unnest(array_prepend(hostname,ips)) address WHERE project_id=$1
	), grouped AS (
		SELECT value,environment,array_agg(DISTINCT source ORDER BY source) sources,
		       min(first_seen) first_seen,max(last_seen) last_seen
		FROM records WHERE ($4='' OR environment=$4) AND ($5='' OR value=$5) AND strpos(lower(value),lower($2))>0 GROUP BY environment,value
	)
	SELECT jsonb_build_object('value',g.value,'environment',g.environment,'sources',g.sources,
		'services',COALESCE((SELECT jsonb_agg(v.metadata || jsonb_build_object('port',v.port,'ips',v.ips,'observedAt',v.observed_at) ORDER BY v.port)
			FROM (SELECT metadata,port,ips,observed_at FROM inventory_services WHERE project_id=$1 AND environment=g.environment AND hostname=g.value
			      UNION ALL SELECT jsonb_build_object('source',source,'protocol',protocol,'service',service),port,ips,observed_at
			      FROM inventory_port_reports WHERE project_id=$1 AND environment=g.environment AND hostname=g.value) v),'[]'::jsonb),
		'network',COALESCE((SELECT jsonb_agg(jsonb_build_object('origin',o.origin,'ip',host(o.ip),'observedAt',o.observed_at,'details',o.service_details,'source',o.source) ORDER BY o.observed_at DESC,o.origin,o.ip)
			FROM (SELECT origin,ip,observed_at,service_details,'Scan HTTP' AS source FROM asset_observations WHERE project_id=$1 AND asset_id=a.id
			      UNION ALL SELECT origin,ip,observed_at,service_details,'httpx' FROM httpx_observations WHERE project_id=$1 AND asset_id=a.id) o),'[]'::jsonb),
		'dnsIPs',COALESCE((SELECT to_jsonb(d.ips) FROM latest_inventory_dns d WHERE d.project_id=$1 AND d.environment=g.environment AND d.hostname=g.value),'[]'::jsonb),
		'firstSeen',g.first_seen,'lastSeen',g.last_seen,'asset',CASE WHEN a.id IS NOT NULL THEN
		jsonb_build_object('id',a.id,'kind',a.kind,'value',a.value,'ports',a.ports,'path',a.path,'environment',a.environment) END,
		'parent',CASE WHEN a.id IS NULL THEN (
			SELECT jsonb_build_object('id',p.id,'kind',p.kind,'value',p.value,'ports',p.ports,'path',p.path,'environment',p.environment)
			FROM assets p WHERE p.project_id=$1 AND p.environment=g.environment AND p.kind IN ('domain','subdomain')
			AND right(g.value,length(p.value)+1)='.' || p.value
			ORDER BY length(p.value) DESC,p.id LIMIT 1) END,
		'ownership',CASE WHEN state.status IS NOT NULL THEN
			jsonb_build_object('status',state.status,'version',coalesce(review.version,0),'note',review.note,
				'reviewer',review.reviewer,'reviewedAt',review.reviewed_at,'sources',coalesce(discovery.sources,ARRAY[]::text[])) END,
		'scanId',job.id,'scanStatus',job.status,'hasResults',EXISTS(SELECT 1 FROM scan_results r WHERE r.asset_id=a.id AND r.scan_id=job.id))
	FROM grouped g LEFT JOIN assets a ON a.project_id=$1 AND a.environment=g.environment AND a.value=g.value
	LEFT JOIN LATERAL (SELECT array_agg(DISTINCT d.source ORDER BY d.source) AS sources
		FROM passive_subdomains d WHERE d.project_id=$1 AND d.environment=g.environment AND d.hostname=g.value) discovery ON true
	LEFT JOIN LATERAL (SELECT version,status,note,reviewer,reviewed_at FROM inventory_ownership_reviews
		WHERE project_id=$1 AND environment=g.environment AND hostname=g.value ORDER BY version DESC LIMIT 1) review ON true
	CROSS JOIN LATERAL (SELECT coalesce(review.status,CASE WHEN a.id IS NULL AND discovery.sources IS NOT NULL THEN 'pending' END) AS status) state
	LEFT JOIN LATERAL (SELECT j.id,j.status FROM scan_jobs j WHERE a.id IS NOT NULL AND j.project_id=$1 AND
		j.targets @> jsonb_build_array(jsonb_build_object('asset',jsonb_build_object('id',a.id)))
		ORDER BY j.created_at DESC,j.id LIMIT 1) job ON true
	WHERE ($3='all' OR ($3='scope' AND a.id IS NOT NULL) OR ($3='found' AND a.id IS NULL))
		AND ($6='' OR state.status=$6)
	ORDER BY g.value,g.environment,a.id`, c.Param("projectID"), c.Query("q"), c.DefaultQuery("status", "all"), c.Query("environment"), c.Query("value"), ownership)
}

func (s *Server) exposureHistory(c *gin.Context) {
	if !pentester(c) {
		return
	}
	if !uuid.MatchString(c.Param("assetID")) {
		fail(c, 400, "ID aset tidak valid")
		return
	}
	s.list(c, `SELECT jsonb_build_object('id',id::text,'origin',origin,'source',source,'at',observed_at,
		'previous',previous,'current',current_state) FROM exposure_events WHERE project_id=$1 AND asset_id=$2
		ORDER BY observed_at DESC,id DESC`, c.Param("projectID"), c.Param("assetID"))
}

func (s *Server) inventoryHistory(c *gin.Context) {
	if !pentester(c) {
		return
	}
	s.list(c, `SELECT jsonb_build_object('hostname',hostname,'ips',ips,'source',source,'firstSeen',first_seen,'lastSeen',last_seen)
		FROM inventory_evidence WHERE project_id=$1 AND environment=$2 AND (hostname=$3 OR $3=ANY(ips))
		ORDER BY last_seen DESC,first_seen DESC,hostname,ips,source`, c.Param("projectID"), c.Query("environment"), c.Query("value"))
}

func (s *Server) inventoryImport(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Environment string
		Text        string
		Versions    map[string]int64
	}
	if !bindLimit(c, &input, 64<<10) {
		return
	}
	env := strings.TrimSpace(input.Environment)
	lines := strings.Split(strings.TrimSpace(input.Text), "\n")
	if env == "" || len(env) > 80 || len(lines) > 250 {
		fail(c, 400, "Isi environment dan maksimal 250 baris DNS")
		return
	}
	groups := map[string][]string{}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			fail(c, 400, "Gunakan satu domain dan satu IP per baris")
			return
		}
		host, err := NormalizeAsset("domain", fields[0])
		ip, ipErr := netip.ParseAddr(fields[1])
		if err != nil || ipErr != nil || ip.Zone() != "" {
			fail(c, 400, "Nama domain atau alamat IP tidak valid")
			return
		}
		groups[host] = append(groups[host], ip.Unmap().String())
	}
	if len(groups) == 0 {
		fail(c, 400, "Data DNS kosong")
		return
	}
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	project := c.Param("projectID")
	save := strings.HasSuffix(c.FullPath(), "/import")
	hosts := make([]string, 0, len(groups))
	for host := range groups {
		hosts = append(hosts, host)
	}
	slices.Sort(hosts)
	items := []gin.H{}
	for _, host := range hosts {
		ips := groups[host]
		slices.Sort(ips)
		ips = slices.Compact(ips)
		var version int64
		var before []string
		var scoped bool
		err := tx.QueryRow(ctx, `SELECT coalesce(d.id,0),coalesce(d.ips,'{}'::text[]),
			EXISTS(SELECT 1 FROM assets WHERE project_id=$1 AND environment=$2 AND value=$3)
			FROM (VALUES(1)) seed(n) LEFT JOIN latest_inventory_dns d ON d.project_id=$1 AND d.environment=$2 AND d.hostname=$3`,
			project, env, host).Scan(&version, &before, &scoped)
		if err != nil {
			dbFail(c, err)
			return
		}
		items = append(items, gin.H{"hostname": host, "ips": ips, "before": before, "version": version, "scoped": scoped})
		if !save {
			continue
		}
		expected, previewed := input.Versions[host]
		if !previewed || expected != version {
			fail(c, 409, "Data berubah. Tinjau pratinjau terbaru.")
			return
		}
		err = saveInventoryDNS(ctx, tx, project, env, host, version, before, ips)
		if err != nil {
			dbFail(c, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items})
}

func saveInventoryDNS(ctx context.Context, tx pgx.Tx, project, env, host string, version int64, before, ips []string) error {
	if slices.Equal(before, ips) {
		_, err := tx.Exec(ctx, "UPDATE inventory_dns SET last_seen=clock_timestamp() WHERE id=$1", version)
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO inventory_dns(project_id,environment,hostname,ips) VALUES($1,$2,$3,$4)", project, env, host, ips)
	return err
}

var lookupInventoryIP = (&net.Resolver{PreferGo: true, StrictErrors: true}).LookupNetIP

func (s *Server) resolveInventoryDNS(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct{ Environment, Hostname string }
	if !bindLimit(c, &input, 4096) {
		return
	}
	host, err := NormalizeAsset("domain", input.Hostname)
	if err != nil || input.Environment == "" {
		fail(c, 400, "Pilih hostname dan environment inventaris")
		return
	}
	ctx := c.Request.Context()
	project := c.Param("projectID")
	const state = `SELECT coalesce(d.id,0),coalesce(d.ips,'{}'::text[])
	FROM (SELECT 1 WHERE EXISTS (SELECT 1 FROM assets WHERE project_id=$1 AND environment=$2 AND value=$3 AND kind IN ('domain','subdomain'))
	OR EXISTS (SELECT 1 FROM inventory_evidence WHERE project_id=$1 AND environment=$2 AND hostname=$3)) known
	LEFT JOIN latest_inventory_dns d ON d.project_id=$1 AND d.environment=$2 AND d.hostname=$3`
	var version int64
	var before []string
	err = s.DB.QueryRow(ctx, state, project, input.Environment, host).Scan(&version, &before)
	if isMissing(err) {
		fail(c, 404, "Hostname tidak ditemukan di inventaris")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addresses, err := lookupInventoryIP(lookupCtx, "ip", host+".")
	if err != nil || len(addresses) == 0 {
		fail(c, 502, "Resolusi DNS gagal. Observasi sebelumnya tetap tersimpan.")
		return
	}
	ips := make([]string, 0, len(addresses))
	for _, addr := range addresses {
		ips = append(ips, addr.Unmap().String())
	}
	slices.Sort(ips)
	ips = slices.Compact(ips)
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	var current int64
	err = tx.QueryRow(ctx, state, project, input.Environment, host).Scan(&current, &before)
	if isMissing(err) || (err == nil && current != version) {
		fail(c, 409, "Inventaris berubah. Ulangi resolusi DNS.")
		return
	}
	if err == nil {
		err = saveInventoryDNS(ctx, tx, project, input.Environment, host, current, before, ips)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"ips": ips})
}
