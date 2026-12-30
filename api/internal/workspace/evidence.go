package workspace

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) preview(c *gin.Context) {
	var input struct {
		Text string `json:"text"`
	}
	if !bind(c, &input) {
		return
	}
	if len(input.Text) > 65536 {
		fail(c, 400, "Bukti teks maksimal 64 KiB")
		return
	}
	c.JSON(200, gin.H{"text": Redact(input.Text)})
}
func (s *Server) evidence(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('id',id,'kind',kind,'title',title,'text',text,'mime',mime,'reviewedBy',reviewed_by,'createdAt',created_at) FROM evidence WHERE finding_id=$1 ORDER BY created_at,id`, c.Param("findingID"))
}
func (s *Server) createEvidence(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		Text     string `json:"text"`
		Image    []byte `json:"image"`
		Reviewed bool   `json:"reviewed"`
	}
	if !bind(c, &input) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if !input.Reviewed || input.Title == "" || len(input.Title) > 160 || len(input.Text) > 65536 {
		fail(c, 400, "Judul dan konfirmasi peninjauan wajib; teks maksimal 64 KiB")
		return
	}
	mime := ""
	var binary []byte
	switch input.Kind {
	case "request_response", "sqlmap", "note":
		if strings.TrimSpace(input.Text) == "" || len(input.Image) > 0 {
			fail(c, 400, "Bukti teks wajib diisi")
			return
		}
	case "screenshot":
		var err error
		binary, err = reviewedScreenshot(input.Image)
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
		mime = "image/png"
	default:
		fail(c, 400, "Jenis bukti tidak valid")
		return
	}
	tx, err := s.DB.Begin(c.Request.Context())
	if err != nil {
		dbFail(c, err)
		return
	}
	defer tx.Rollback(c.Request.Context())
	var status string
	if err = tx.QueryRow(c.Request.Context(), "SELECT status FROM findings WHERE id=$1 AND project_id=$2 FOR UPDATE", c.Param("findingID"), c.Param("projectID")).Scan(&status); err != nil {
		dbFail(c, err)
		return
	}
	if status != "draft" {
		fail(c, 409, "Bukti hanya dapat ditambahkan pada draf")
		return
	}
	var id string
	err = tx.QueryRow(c.Request.Context(), "INSERT INTO evidence(finding_id,kind,title,text,image,mime,reviewed_by) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id::text", c.Param("findingID"), input.Kind, Redact(input.Title), Redact(input.Text), binary, mime, subject(c)).Scan(&id)
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
func (s *Server) evidenceFile(c *gin.Context) {
	if !uuid.MatchString(c.Param("evidenceID")) {
		fail(c, 404, "Bukti tidak ditemukan")
		return
	}
	var data []byte
	var mime string
	err := s.DB.QueryRow(c.Request.Context(), "SELECT image,mime FROM evidence WHERE id=$1 AND finding_id=$2 AND kind='screenshot'", c.Param("evidenceID"), c.Param("findingID")).Scan(&data, &mime)
	if err != nil {
		if isMissing(err) {
			fail(c, 404, "Bukti tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Content-Disposition", `attachment; filename="evidence.png"`)
	c.Data(200, mime, data)
}

func reviewedScreenshot(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > 2<<20 {
		return nil, errors.New("Screenshot PNG/JPEG maksimal 2 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 4000000 {
		return nil, errors.New("Gambar tidak valid; maksimal 4 juta piksel dan sisi 4096 piksel")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("Gambar tidak dapat dibaca")
	}
	var output bytes.Buffer
	if err = png.Encode(&output, img); err != nil || output.Len() > 8<<20 {
		return nil, errors.New("Gambar terlalu besar setelah diproses")
	}
	return output.Bytes(), nil

}
