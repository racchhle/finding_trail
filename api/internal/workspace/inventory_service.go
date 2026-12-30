package workspace

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/netip"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type serviceMetadata struct {
	RedirectTo      string     `json:"redirectTo,omitempty"`
	TLSVersion      string     `json:"tlsVersion,omitempty"`
	CipherSuite     string     `json:"cipherSuite,omitempty"`
	InsecureCipher  *bool      `json:"insecureCipher,omitempty"`
	ChainVerified   *bool      `json:"chainVerified,omitempty"`
	Source          string     `json:"source,omitempty"`
	Status          int        `json:"status,omitempty"`
	Title           string     `json:"title,omitempty"`
	ASN             string     `json:"asn,omitempty"`
	Provider        string     `json:"provider,omitempty"`
	Technologies    []string   `json:"technologies,omitempty"`
	Issuer          string     `json:"issuer,omitempty"`
	CertificateName string     `json:"certificateName,omitempty"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
	Thumbnail       string     `json:"thumbnail,omitempty"`
}

func validServiceThumbnail(value string) bool {
	if value == "" {
		return true
	}
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || (header != "data:image/png;base64" && header != "data:image/jpeg;base64") {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > 32<<10 {
		return false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && header == "data:image/"+format+";base64" && config.Width <= 640 && config.Height <= 480
}

func (s *Server) importService(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Hostname    string
		Environment string
		Port        int
		ObservedAt  time.Time
		IPs         []string
		serviceMetadata
	}
	if !bindLimit(c, &input, 64<<10) {
		return
	}
	env := strings.TrimSpace(input.Environment)
	host, err := NormalizeAsset("domain", input.Hostname)
	if err != nil {
		host, err = NormalizeAsset("ip", strings.TrimSpace(input.Hostname))
	}
	if err != nil || env == "" || len(env) > 80 || input.Port < 1 || input.Port > 65535 || input.ObservedAt.IsZero() {
		fail(c, 400, "Periksa hostname, environment, port, dan observedAt (waktu observasi berzona).")
		return
	}
	if (input.Status != 0 && (input.Status < 100 || input.Status > 599)) || len(input.TLSVersion) > 32 || len(input.CipherSuite) > 128 || len(input.Title) > 512 || len(input.ASN) > 100 || len(input.Provider) > 200 || len(input.Issuer) > 256 || len(input.CertificateName) > 256 || len(input.Technologies) > 32 || len(input.IPs) > 64 {
		fail(c, 400, "Status HTTP atau ukuran metadata tidak valid.")
		return
	}
	for _, label := range input.Technologies {
		if len(label) > 100 {
			fail(c, 400, "Nama teknologi terlalu panjang.")
			return
		}
	}
	if input.Source != "" && input.Source != "httpx" {
		fail(c, 400, "Sumber layanan tidak valid.")
		return
	}
	if !validServiceThumbnail(input.Thumbnail) {
		fail(c, 400, "Thumbnail harus berupa data URL PNG/JPEG, maksimal 640×480 dan 32 KiB.")
		return
	}
	ips := []string{}
	seen := map[string]bool{}
	for _, value := range input.IPs {
		ip, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || ip.Zone() != "" {
			fail(c, 400, "Alamat IP tidak valid.")
			return
		}
		value = ip.Unmap().String()
		if !seen[value] {
			seen[value] = true
			ips = append(ips, value)
		}
	}
	metadata, err := json.Marshal(input.serviceMetadata)
	if err != nil {
		dbFail(c, err)
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(), `INSERT INTO inventory_services(project_id,environment,hostname,port,observed_at,ips,metadata)
		VALUES($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT(project_id,environment,hostname,port) DO UPDATE SET observed_at=excluded.observed_at,ips=excluded.ips,metadata=excluded.metadata
		WHERE inventory_services.observed_at<=excluded.observed_at`, c.Param("projectID"), env, host, input.Port, input.ObservedAt, ips, metadata)
	if err != nil {
		dbFail(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, 409, "Observasi yang tersimpan lebih baru.")
		return
	}
	c.JSON(200, gin.H{"hostname": host, "port": input.Port})
}
