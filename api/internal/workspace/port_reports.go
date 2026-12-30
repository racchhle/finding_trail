package workspace

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type portRecord struct {
	host, protocol, service string
	port                    int
	ips                     []string
	observed                time.Time
}

func parsePortReport(source, content string) ([]portRecord, error) {
	var rows []portRecord
	switch source {
	case "Naabu":
		for i, line := range strings.Split(content, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var item struct {
				Host, IP, Protocol, Name, Product, Version string
				Port                                       int
				Timestamp                                  time.Time
				Dead                                       bool `json:"is_dead_host"`
			}
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				return nil, fmt.Errorf("JSON Naabu tidak valid pada baris %d", i+1)
			}
			if item.Dead || item.Port == 0 {
				continue
			}
			if item.Host == "" {
				item.Host = item.IP
			}
			if item.Protocol == "" {
				item.Protocol = "tcp"
			}
			ips := []string{}
			if item.IP != "" {
				ips = append(ips, item.IP)
			}
			rows = append(rows, portRecord{item.Host, item.Protocol, strings.TrimSpace(strings.Join([]string{item.Name, item.Product, item.Version}, " ")), item.Port, ips, item.Timestamp})
		}
	case "Nmap":
		var report struct {
			XMLName xml.Name `xml:"nmaprun"`
			Start   int64    `xml:"start,attr"`
			Hosts   []struct {
				End       int64 `xml:"endtime,attr"`
				Addresses []struct {
					Type  string `xml:"addrtype,attr"`
					Value string `xml:"addr,attr"`
				} `xml:"address"`
				Names []struct {
					Value string `xml:"name,attr"`
					Type  string `xml:"type,attr"`
				} `xml:"hostnames>hostname"`
				Ports []struct {
					Number   int    `xml:"portid,attr"`
					Protocol string `xml:"protocol,attr"`
					State    struct {
						Value string `xml:"state,attr"`
					} `xml:"state"`
					Service struct {
						Name    string `xml:"name,attr"`
						Product string `xml:"product,attr"`
						Version string `xml:"version,attr"`
					} `xml:"service"`
				} `xml:"ports>port"`
			} `xml:"host"`
		}
		if err := xml.Unmarshal([]byte(content), &report); err != nil {
			return nil, errors.New("XML Nmap tidak valid")
		}
		for _, host := range report.Hosts {
			ips := []string{}
			for _, addr := range host.Addresses {
				if addr.Type == "ipv4" || addr.Type == "ipv6" {
					ips = append(ips, addr.Value)
				}
			}
			name := ""
			if len(ips) > 0 {
				name = ips[0]
			}
			for _, n := range host.Names {
				if n.Value != "" {
					name = n.Value
					if n.Type == "user" {
						break
					}
				}
			}
			stamp := host.End
			if stamp == 0 {
				stamp = report.Start
			}
			for _, port := range host.Ports {
				if port.State.Value != "open" {
					continue
				}
				if stamp <= 0 {
					return nil, errors.New("Waktu observasi Nmap tidak tersedia")
				}
				service := port.Service
				rows = append(rows, portRecord{name, port.Protocol, strings.TrimSpace(strings.Join([]string{service.Name, service.Product, service.Version}, " ")), port.Number, ips, time.Unix(stamp, 0).UTC()})
			}
		}
	default:
		return nil, errors.New("Pilih format Naabu atau Nmap")
	}
	if len(rows) > 5000 {
		return nil, errors.New("Maksimal 5000 observasi per laporan")
	}
	for i := range rows {
		r := &rows[i]
		name, err := NormalizeAsset("domain", r.host)
		if err != nil {
			name, err = NormalizeAsset("ip", r.host)
		}
		r.host = name
		r.protocol = strings.ToLower(r.protocol)
		if err != nil || r.port < 1 || r.port > 65535 || (r.protocol != "tcp" && r.protocol != "udp" && r.protocol != "sctp") || r.observed.IsZero() || len(r.service) > 512 {
			return nil, fmt.Errorf("Host, port, protokol, layanan, atau waktu tidak valid pada observasi %d", i+1)
		}
		for j, value := range r.ips {
			ip, err := netip.ParseAddr(value)
			if err != nil || ip.Zone() != "" {
				return nil, fmt.Errorf("IP tidak valid pada observasi %d", i+1)
			}
			r.ips[j] = ip.Unmap().String()
		}
	}
	return rows, nil
}

func (s *Server) importPortReport(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct{ Environment, Source, Content string }
	if !bindLimit(c, &input, 8<<20) {
		return
	}
	env := strings.TrimSpace(input.Environment)
	if env == "" || len(env) > 80 {
		fail(c, 400, "Periksa environment")
		return
	}
	rows, err := parsePortReport(input.Source, strings.TrimPrefix(input.Content, "\uFEFF"))
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	saved := int64(0)
	for _, r := range rows {
		tag, err := tx.Exec(ctx, `INSERT INTO inventory_port_reports(project_id,environment,hostname,port,protocol,source,observed_at,ips,service)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
  ON CONFLICT(project_id,environment,hostname,port,protocol,source) DO UPDATE SET
  observed_at=excluded.observed_at,ips=excluded.ips,service=excluded.service
  WHERE inventory_port_reports.observed_at<=excluded.observed_at`, c.Param("projectID"), env, r.host, r.port, r.protocol, input.Source, r.observed, r.ips, r.service)
		if err != nil {
			dbFail(c, err)
			return
		}
		saved += tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"saved": saved, "older": int64(len(rows)) - saved})
}
