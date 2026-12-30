package workspace

import (
	"github.com/gin-gonic/gin"
	"net/url"
	"strings"
)

type inventoryPage struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Status int    `json:"status"`
}

func (s *Server) inventoryURLs(c *gin.Context) {
	if _, ok := s.mapAsset(c); !ok {
		return
	}
	s.list(c, `SELECT jsonb_build_object('id',id,'url',url,'sources',sources,'title',title,'status',status,'lastSeen',last_seen) FROM inventory_urls WHERE project_id=$1 AND asset_id=$2 ORDER BY url`, c.Param("projectID"), c.Param("assetID"))
}

func (s *Server) importURLs(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var in struct {
		Source   string
		Pages    []inventoryPage
		Reviewed bool
	}
	if !bindLimit(c, &in, 2<<20) {
		return
	}
	if !in.Reviewed || (in.Source != "Sitemap" && in.Source != "Crawler") || len(in.Pages) == 0 || len(in.Pages) > 500 {
		fail(c, 400, "Tinjau dan pilih 1 sampai 500 URL dari sitemap atau crawler")
		return
	}
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	var asset ScopeAsset
	project, id := c.Param("projectID"), c.Param("assetID")
	if !uuid.MatchString(id) {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	err := tx.QueryRow(ctx, "SELECT kind,value,ports,path FROM assets WHERE project_id=$1 AND id=$2 FOR SHARE", project, id).Scan(&asset.Kind, &asset.Value, &asset.Ports, &asset.Path)
	if isMissing(err) {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	skipped := 0
	for _, page := range in.Pages {
		target, err := parseNucleiTarget(page.URL, "")
		if err != nil || !target.HasPath || len(MatchNucleiScope(target, []ScopeAsset{asset})) == 0 {
			skipped++
			continue
		}
		u, err := url.Parse(target.Endpoint)
		if err != nil || len(page.Title) > 512 || (page.Status != 0 && (page.Status < 100 || page.Status > 599)) {
			fail(c, 400, "Metadata halaman tidak valid")
			return
		}
		u.RawQuery = ""
		u.ForceQuery = false
		u.Fragment = ""
		u.RawFragment = ""
		u.Path = Redact(u.Path)
		if u.Path == "" {
			u.Path = "/"
		}
		if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
			u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
		}
		if len(u.String()) > 1800 {
			fail(c, 400, "URL terlalu panjang")
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO inventory_urls(project_id,asset_id,url,sources,title,status) VALUES($1,$2,$3,ARRAY[$4::text],$5,nullif($6::integer,0))
 ON CONFLICT(asset_id,url) DO UPDATE SET sources=ARRAY(SELECT DISTINCT unnest(inventory_urls.sources || excluded.sources) ORDER BY 1),
 last_seen=clock_timestamp(),title=coalesce(nullif(excluded.title,''),inventory_urls.title),status=coalesce(excluded.status,inventory_urls.status)`, project, id, u.String(), in.Source, Redact(page.Title), page.Status)
		if err != nil {
			dbFail(c, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"saved": len(in.Pages) - skipped, "skipped": skipped})
}

func (s *Server) checkInventoryURL(c *gin.Context) bool {
	if _, ok := s.mapAsset(c); !ok {
		return false
	}
	var exists bool
	if !uuid.MatchString(c.Param("urlID")) {
		fail(c, 404, "URL tidak ditemukan")
		return false
	}
	err := s.DB.QueryRow(c.Request.Context(), "SELECT EXISTS(SELECT 1 FROM inventory_urls WHERE project_id=$1 AND asset_id=$2 AND id=$3)", c.Param("projectID"), c.Param("assetID"), c.Param("urlID")).Scan(&exists)
	if err != nil {
		dbFail(c, err)
		return false
	}
	if !exists {
		fail(c, 404, "URL tidak ditemukan")
		return false
	}
	return true
}

func (s *Server) urlEvidence(c *gin.Context) {
	if !s.checkInventoryURL(c) {
		return
	}
	s.list(c, `SELECT jsonb_build_object('id',id,'note',note,'hasImage',image IS NOT NULL,'createdAt',created_at) FROM inventory_url_evidence WHERE url_id=$1 ORDER BY created_at DESC,id`, c.Param("urlID"))
}

func (s *Server) saveURLEvidence(c *gin.Context) {
	if !s.checkInventoryURL(c) {
		return
	}
	var in struct {
		Note     string
		Image    []byte
		Reviewed bool
	}
	if !bindLimit(c, &in, 3<<20) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if !in.Reviewed || len(in.Note) > 65536 || (in.Note == "" && len(in.Image) == 0) {
		fail(c, 400, "Tinjau catatan atau screenshot sebelum menyimpan")
		return
	}
	var image []byte
	var err error
	if len(in.Image) > 0 {
		image, err = reviewedScreenshot(in.Image)
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	_, err = s.DB.Exec(c.Request.Context(), "INSERT INTO inventory_url_evidence(url_id,note,image,reviewed_by) VALUES($1,$2,$3,$4)", c.Param("urlID"), Redact(in.Note), image, subject(c))
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"saved": true})
}

func (s *Server) urlEvidenceImage(c *gin.Context) {
	if !s.checkInventoryURL(c) {
		return
	}
	if !uuid.MatchString(c.Param("evidenceID")) {
		fail(c, 404, "Screenshot tidak ditemukan")
		return
	}
	var data []byte
	err := s.DB.QueryRow(c.Request.Context(), "SELECT image FROM inventory_url_evidence WHERE url_id=$1 AND id=$2 AND image IS NOT NULL", c.Param("urlID"), c.Param("evidenceID")).Scan(&data)
	if isMissing(err) {
		fail(c, 404, "Screenshot tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(200, "image/png", data)
}
