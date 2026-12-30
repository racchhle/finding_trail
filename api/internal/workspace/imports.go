package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/gin-gonic/gin"
)

func (s *Server) importScope(c *gin.Context) ([]ScopeAsset, bool) {
	rows, err := s.DB.Query(c.Request.Context(), "SELECT id::text,kind,value,environment,ports,path FROM assets WHERE project_id=$1 ORDER BY environment,kind,value,id LIMIT 10001", c.Param("projectID"))
	if err != nil {
		dbFail(c, err)
		return nil, false
	}
	defer rows.Close()
	assets := []ScopeAsset{}
	for rows.Next() {
		var asset ScopeAsset
		if err = rows.Scan(&asset.ID, &asset.Kind, &asset.Value, &asset.Environment, &asset.Ports, &asset.Path); err != nil {
			dbFail(c, err)
			return nil, false
		}
		assets = append(assets, asset)
	}
	if err = rows.Err(); err != nil {
		dbFail(c, err)
		return nil, false
	}
	if len(assets) > 10000 {
		fail(c, 400, "Impor mendukung maksimal 10000 aset scope per project")
		return nil, false
	}
	return assets, true
}
func (s *Server) importRows(c *gin.Context, content, source, endpoint string) ([]NucleiRow, string, bool) {
	rows, err := parseWebReport(content, source, endpoint)
	if err != nil {
		fail(c, 400, err.Error())
		return nil, "", false
	}
	scope, ok := s.importScope(c)
	if !ok {
		return nil, "", false
	}
	for i := range rows {
		if rows[i].Error == "" {
			rows[i].Candidates = MatchNucleiScope(rows[i].Target, scope)
			if len(rows[i].Candidates) > 20 {
				rows[i].Candidates = []ScopeAsset{}
				rows[i].Error = "Lebih dari 20 aset cocok; scope perlu diperjelas atau catat temuan secara manual"
			}
		}
	}
	hash := sha256.Sum256([]byte(content))
	return rows, hex.EncodeToString(hash[:]), true
}
func (s *Server) previewNuclei(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Content  string `json:"content"`
		Source   string `json:"source"`
		Endpoint string `json:"endpoint"`
	}
	if !bindLimit(c, &input, 5<<20) {
		return
	}
	items, fileHash, ok := s.importRows(c, input.Content, input.Source, input.Endpoint)
	if !ok {
		return
	}
	fingerprints := []string{}
	for _, item := range items {
		if item.Error == "" {
			fingerprints = append(fingerprints, item.Fingerprint)
		}
	}
	rows, err := s.DB.Query(c.Request.Context(), "SELECT n.fingerprint,n.finding_id::text,f.asset_id::text FROM nuclei_results n JOIN findings f ON f.id=n.finding_id WHERE n.project_id=$1 AND fingerprint=ANY($2::text[])", c.Param("projectID"), fingerprints)
	if err != nil {
		dbFail(c, err)
		return
	}
	defer rows.Close()
	existing := map[string][2]string{}
	for rows.Next() {
		var fingerprint, id, assetID string
		if err = rows.Scan(&fingerprint, &id, &assetID); err != nil {
			dbFail(c, err)
			return
		}
		existing[fingerprint] = [2]string{id, assetID}
	}
	if err = rows.Err(); err != nil {
		dbFail(c, err)
		return
	}
	for i := range items {
		match := existing[items[i].Fingerprint]
		items[i].ExistingFindingID = match[0]
		items[i].ExistingAssetID = match[1]
	}
	c.JSON(200, gin.H{"fileHash": fileHash, "items": items})
}

type importSelection struct {
	Line     int    `json:"line"`
	AssetID  string `json:"assetId"`
	Severity string `json:"severity"`
}
type importedItem struct {
	Line      int    `json:"line"`
	FindingID string `json:"findingId"`
	Created   bool   `json:"created"`
}

func (s *Server) importNuclei(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Content       string            `json:"content"`
		Source        string            `json:"source"`
		Endpoint      string            `json:"endpoint"`
		RefreshSource bool              `json:"refreshSource"`
		Selections    []importSelection `json:"selections"`
		Reviewed      bool              `json:"reviewed"`
	}
	if !bindLimit(c, &input, 5<<20) {
		return
	}
	if !input.Reviewed || len(input.Selections) < 1 || len(input.Selections) > 100 {
		fail(c, 400, "Tinjau hasil dan pilih 1 sampai 100 baris untuk diimpor")
		return
	}
	if input.Source == "" {
		input.Source = "nuclei"
	}
	rows, fileHash, ok := s.importRows(c, input.Content, input.Source, input.Endpoint)
	if !ok {
		return
	}
	byLine := map[int]NucleiRow{}
	for _, row := range rows {
		byLine[row.Line] = row
	}
	selectedLines := map[int]bool{}
	for _, selection := range input.Selections {
		row, exists := byLine[selection.Line]
		matched := false
		for _, asset := range row.Candidates {
			if asset.ID == selection.AssetID {
				matched = true
				break
			}
		}
		if !exists || row.Error != "" || !matched || (!input.RefreshSource && !severity(selection.Severity)) || selectedLines[selection.Line] {
			fail(c, 400, fmt.Sprintf("Pilihan baris %d tidak valid, duplikat, atau tidak cocok dengan scope saat ini", selection.Line))
			return
		}
		selectedLines[selection.Line] = true
	}
	tx, err := s.DB.Begin(c.Request.Context())
	if err != nil {
		dbFail(c, err)
		return
	}
	defer tx.Rollback(c.Request.Context())
	if _, err = tx.Exec(c.Request.Context(), "SET LOCAL lock_timeout='5s'"); err != nil {
		dbFail(c, err)
		return
	}
	// Serialize imports and membership changes for this project; the unique key is the final safeguard.
	var project string
	if err = tx.QueryRow(c.Request.Context(), "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", c.Param("projectID")).Scan(&project); err != nil {
		dbFail(c, err)
		return
	}
	var currentRole string
	if err = tx.QueryRow(c.Request.Context(), "SELECT role FROM members WHERE project_id=$1 AND subject=$2", project, subject(c)).Scan(&currentRole); err != nil {
		if isMissing(err) {
			fail(c, 404, "Project tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return
	}
	if currentRole != "pentester" {
		fail(c, 403, "Keanggotaan telah berubah; impor memerlukan pentester")
		return
	}
	created, skipped := 0, 0
	items := []importedItem{}
	for _, selection := range input.Selections {
		row := byLine[selection.Line]
		var asset ScopeAsset
		err = tx.QueryRow(c.Request.Context(), "SELECT kind,value,ports,path FROM assets WHERE project_id=$1 AND id=$2 FOR SHARE", project, selection.AssetID).Scan(&asset.Kind, &asset.Value, &asset.Ports, &asset.Path)
		if isMissing(err) || (err == nil && len(MatchNucleiScope(row.Target, []ScopeAsset{asset})) == 0) {
			fail(c, 409, "Scope berubah. Buat pratinjau ulang.")
			return
		}
		if err != nil {
			dbFail(c, err)
			return
		}
		var id string
		err = tx.QueryRow(c.Request.Context(), "SELECT finding_id::text FROM nuclei_results WHERE project_id=$1 AND fingerprint=$2", project, row.Fingerprint).Scan(&id)
		if err == nil {
			if input.RefreshSource {
				tag, e := tx.Exec(c.Request.Context(), `UPDATE findings SET source_confidence=coalesce(nullif($4,''),source_confidence),source_severity=coalesce(nullif($5,'unknown'),source_severity) WHERE id=$1 AND asset_id=$2 AND source=$3`, id, selection.AssetID, input.Source, row.Confidence, row.SourceSeverity)
				if e != nil {
					dbFail(c, e)
					return
				}
				if tag.RowsAffected() != 1 {
					fail(c, 409, "Aset atau sumber temuan telah berubah")
					return
				}
			}
			skipped++
			items = append(items, importedItem{Line: row.Line, FindingID: id, Created: false})
			continue
		}
		if !isMissing(err) {
			dbFail(c, err)
			return
		}
		if input.RefreshSource {
			fail(c, 409, "Temuan sumber tidak ditemukan")
			return
		}
		err = tx.QueryRow(c.Request.Context(), `INSERT INTO findings(project_id,asset_id,title,endpoint,description,recommendation,source,source_severity,severity,template_id,source_endpoint,source_confidence) VALUES($1,$2,$3,$4,$5,$6,$10,$7,$8,$9,$4,nullif($11,'')) RETURNING id::text`, project, selection.AssetID, row.Title, row.Endpoint, row.Description, row.Recommendation, row.SourceSeverity, selection.Severity, row.TemplateID, input.Source, row.Confidence).Scan(&id)
		if err != nil {
			dbFail(c, err)
			return
		}
		_, err = tx.Exec(c.Request.Context(), "INSERT INTO nuclei_results(project_id,fingerprint,finding_id,file_hash,source_line,imported_by) VALUES($1,$2,$3,$4,$5,$6)", project, row.Fingerprint, id, fileHash, row.Line, subject(c))
		if err != nil {
			dbFail(c, err)
			return
		}
		created++
		items = append(items, importedItem{Line: row.Line, FindingID: id, Created: true})
	}
	if err = tx.Commit(c.Request.Context()); err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"created": created, "skipped": skipped, "items": items})
}
