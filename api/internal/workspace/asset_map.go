package workspace

import (
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) mapAsset(c *gin.Context) (string, bool) {
	if !pentester(c) {
		return "", false
	}
	id := c.Param("assetID")
	if !uuid.MatchString(id) {
		fail(c, 404, "Aset tidak ditemukan")
		return "", false
	}
	var kind string
	err := s.DB.QueryRow(c.Request.Context(), "SELECT kind FROM assets WHERE project_id=$1 AND id=$2", c.Param("projectID"), id).Scan(&kind)
	if isMissing(err) {
		fail(c, 404, "Aset tidak ditemukan")
		return "", false
	}
	if err != nil {
		dbFail(c, err)
		return "", false
	}
	return kind, true
}

func (s *Server) assetMap(c *gin.Context) {
	if _, ok := s.mapAsset(c); !ok {
		return
	}
	s.list(c, `WITH selected AS (
		SELECT * FROM assets WHERE project_id=$1 AND id=$2
	), entries AS (
		SELECT 0 AS sort, o.observed_at AS seen, a.id::text || '/' || host(o.ip) || '/' || o.origin AS key,
			jsonb_build_object('kind','observation','assetId',a.id,'assetValue',a.value,'ip',host(o.ip),
				'origin',o.origin,'observedAt',o.observed_at,'scanId',o.scan_id,'scanStatus',j.status,
				'scanHasFindings',EXISTS(SELECT 1 FROM scan_results r
					WHERE r.project_id=o.project_id AND r.scan_id=o.scan_id AND r.asset_id=o.asset_id)) AS item
		FROM selected s JOIN asset_observations o ON o.project_id=s.project_id
			AND (o.asset_id=s.id OR o.ip=(CASE WHEN s.kind='ip' THEN s.value END)::inet)
		JOIN assets a ON a.project_id=o.project_id AND a.id=o.asset_id
		LEFT JOIN scan_jobs j ON j.project_id=o.project_id AND j.id=o.scan_id
		WHERE o.asset_id=s.id OR (a.kind IN ('domain','subdomain') AND a.environment=s.environment)
		UNION ALL
		SELECT 0,d.last_seen,'dns/' || d.hostname || '/' || ip,
			jsonb_build_object('kind','observation','assetId','dns/' || d.hostname,'assetValue',d.hostname,
				'ip',ip,'origin','','observedAt',d.last_seen,'scanId',NULL,'scanStatus',NULL,'scanHasFindings',false)
		FROM selected s JOIN latest_inventory_dns d ON d.project_id=s.project_id AND d.environment=s.environment
		CROSS JOIN unnest(d.ips) ip
		WHERE (s.kind IN ('domain','subdomain') AND (s.value=d.hostname OR right(d.hostname,length(s.value)+1)='.' || s.value))
			OR (s.kind='ip' AND s.value=ip)
		UNION ALL
		SELECT 0,max(h.last_seen),'subdomain/' || h.hostname,
			jsonb_build_object('kind','subdomain','hostname',h.hostname,'observedAt',max(h.last_seen),'source',string_agg(h.source,' · ' ORDER BY h.source))
		FROM selected s JOIN passive_subdomains h ON h.project_id=s.project_id AND h.environment=s.environment
		WHERE s.kind IN ('domain','subdomain') AND right(h.hostname,length(s.value)+1)='.' || s.value
		GROUP BY h.hostname
		UNION ALL
		SELECT 1,f.created_at,f.id::text,
			jsonb_build_object('kind','finding','id',f.id,'title',f.title,'severity',f.severity,'status',f.status)
		FROM selected s JOIN finding_affected_assets a ON a.asset_id=s.id
		JOIN findings f ON f.id=a.finding_id AND f.project_id=s.project_id
	)
	SELECT item FROM entries ORDER BY sort,seen DESC,key`, c.Param("projectID"), c.Param("assetID"))
}

// Return one DNS label per level, including intermediate branches without their own record.
func (s *Server) subdomainChildren(c *gin.Context) {
	kind, ok := s.mapAsset(c)
	if !ok {
		return
	}
	if kind != "domain" && kind != "subdomain" {
		fail(c, 400, "Pilih domain atau subdomain dalam scope")
		return
	}
	parent, err := NormalizeAsset("domain", c.Query("parent"))
	if err != nil {
		fail(c, 400, "Nama cabang tidak valid")
		return
	}
	s.list(c, `WITH root AS (
		SELECT project_id,environment FROM assets WHERE project_id=$1 AND id=$2
		AND ($3=value OR right($3,length(value)+1)='.' || value)
	), names AS (
		SELECT a.value AS hostname,'Scope' AS source FROM root r JOIN assets a USING(project_id,environment)
		WHERE a.kind IN ('domain','subdomain')
		UNION ALL
		SELECT e.hostname,e.source FROM root r JOIN inventory_evidence e USING(project_id,environment)
	), children AS (
		SELECT hostname,source,reverse(split_part(reverse(left(hostname,length(hostname)-length($3)-1)),'.',1)) || '.' || $3 AS child
		FROM names WHERE right(hostname,length($3)+1)='.' || $3 AND hostname !~ '[/ :]'
	)
	SELECT jsonb_build_object('hostname',child,'hasChildren',bool_or(hostname<>child),
		'sources',COALESCE(array_agg(DISTINCT source ORDER BY source) FILTER (WHERE hostname=child),ARRAY[]::text[]))
	FROM children GROUP BY child ORDER BY child`, c.Param("projectID"), c.Param("assetID"), parent)
}

func (s *Server) importAssetIPs(c *gin.Context) {
	kind, ok := s.mapAsset(c)
	if !ok {
		return
	}
	if kind != "domain" && kind != "subdomain" {
		fail(c, 400, "Impor DNS memerlukan aset domain atau subdomain")
		return
	}
	var input struct {
		IPs []string `json:"ips"`
	}
	if !bindLimit(c, &input, 8<<10) {
		return
	}
	if len(input.IPs) < 1 || len(input.IPs) > 100 {
		fail(c, 400, "Masukkan 1 sampai 100 alamat IP")
		return
	}
	ips := make([]string, 0, len(input.IPs))
	for _, value := range input.IPs {
		ip, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || ip.Zone() != "" {
			fail(c, 400, "Gunakan alamat IPv4 atau IPv6 tanpa port atau mask")
			return
		}
		ips = append(ips, ip.Unmap().String())
	}
	result, err := s.DB.Exec(c.Request.Context(), `INSERT INTO asset_observations(project_id,asset_id,ip)
		SELECT $1,$2,ip::inet FROM (SELECT DISTINCT unnest($3::text[]) AS ip) imported
		ORDER BY ip
		ON CONFLICT(project_id,asset_id,ip,origin) DO UPDATE SET observed_at=GREATEST(asset_observations.observed_at,EXCLUDED.observed_at)`,
		c.Param("projectID"), c.Param("assetID"), ips)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"count": result.RowsAffected()})
}
