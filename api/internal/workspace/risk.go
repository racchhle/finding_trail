package workspace

import "github.com/gin-gonic/gin"

func (s *Server) inventoryCVEComponents(c *gin.Context) {
	if !pentester(c) {
		return
	}
	s.list(c, `SELECT jsonb_build_object('asset',asset,'environment',environment,'label',trim(label),
		'sources',array_agg(DISTINCT source ORDER BY source))
		FROM risk_surface_services CROSS JOIN LATERAL jsonb_array_elements_text(metadata->'technologies') label
		WHERE project_id=$1 AND trim(label)<>'' GROUP BY environment,asset,trim(label)
		ORDER BY environment,asset,trim(label)`, c.Param("projectID"))
}

func (s *Server) riskEnvironments(c *gin.Context) {
	if !pentester(c) {
		return
	}
	s.list(c, `WITH env AS (
 SELECT environment FROM assets WHERE project_id=$1 UNION SELECT environment FROM inventory_evidence WHERE project_id=$1
 ), counts AS (
 SELECT environment,count(DISTINCT item) FILTER(WHERE metric='subdomains') subs,
 count(DISTINCT item) FILTER(WHERE metric='ports') ports,count(DISTINCT item) FILTER(WHERE metric='technologies') tech
 FROM risk_surface_items WHERE project_id=$1 GROUP BY environment
 ), risks AS (SELECT environment,count(*) findings FROM risk_findings WHERE project_id=$1 GROUP BY environment)
 SELECT jsonb_build_object('environment',environment,'subdomains',coalesce(subs,0),'ports',coalesce(ports,0),
 'technologies',coalesce(tech,0),'findings',coalesce(findings,0)) FROM env LEFT JOIN counts USING(environment)
 LEFT JOIN risks USING(environment) ORDER BY environment`, c.Param("projectID"))
}

func (s *Server) riskDetails(c *gin.Context) {
	if !pentester(c) {
		return
	}
	project, env, metric := c.Param("projectID"), c.Query("environment"), c.Query("metric")
	switch metric {
	case "findings":
		s.list(c, `SELECT jsonb_build_object('id',id,'value',title,'asset',asset,'severity',severity,'confidence',source_confidence,
 'sources',array[source],'score',score,'priority',priority,'status',status) FROM risk_findings WHERE project_id=$1 AND environment=$2 ORDER BY priority,score DESC,title,id`, project, env)
	case "subdomains", "ports", "technologies":
		s.list(c, `SELECT jsonb_build_object('value',item,'asset',asset,'sources',array_agg(DISTINCT source ORDER BY source))
 FROM risk_surface_items WHERE project_id=$1 AND environment=$2 AND metric=$3 GROUP BY item,asset ORDER BY item,asset`, project, env, metric)
	default:
		fail(c, 400, "Pilih metrik dashboard")
	}
}
