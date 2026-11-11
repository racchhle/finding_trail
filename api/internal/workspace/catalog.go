package workspace

import (
	_ "embed"
	"encoding/json"
	"sort"

	"github.com/gin-gonic/gin"
)

// VRT data is a checked-in snapshot. See VRT-LICENSE and docs/m2-manual-findings.md.
//
//go:embed vrt.json
var vrtJSON []byte

type CatalogEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Priority *int   `json:"priority"`
	Severity string `json:"severity"`
}

var catalogEntries []CatalogEntry
var catalogVersion string
var catalogByID map[string]CatalogEntry

func init() {
	type node struct {
		ID       string            `json:"id"`
		Name     string            `json:"name"`
		Priority *int              `json:"priority"`
		Children []json.RawMessage `json:"children"`
	}
	var source struct {
		Metadata struct {
			ReleaseDate string `json:"release_date"`
		} `json:"metadata"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(vrtJSON, &source); err != nil {
		panic("invalid bundled VRT catalogue")
	}
	catalogVersion = source.Metadata.ReleaseDate
	catalogByID = map[string]CatalogEntry{}
	var walk func([]json.RawMessage, string, string)
	walk = func(items []json.RawMessage, path, label string) {
		for _, raw := range items {
			var n node
			if err := json.Unmarshal(raw, &n); err != nil {
				panic("invalid VRT entry")
			}
			id := path + n.ID
			name := label + n.Name
			if len(n.Children) > 0 {
				walk(n.Children, id+"/", name+" / ")
				continue
			}
			rating := ""
			if n.Priority != nil {
				rating = map[int]string{1: "critical", 2: "high", 3: "medium", 4: "low", 5: "info"}[*n.Priority]
			}
			entry := CatalogEntry{ID: id, Name: name, Priority: n.Priority, Severity: rating}
			catalogEntries = append(catalogEntries, entry)
			catalogByID[id] = entry
		}
	}
	walk(source.Content, "", "")
	sort.Slice(catalogEntries, func(i, j int) bool { return catalogEntries[i].Name < catalogEntries[j].Name })
}
func (s *Server) catalog(c *gin.Context) {
	c.JSON(200, gin.H{"items": catalogEntries, "version": catalogVersion, "sourceUrl": "https://github.com/bugcrowd/vulnerability-rating-taxonomy"})
}
