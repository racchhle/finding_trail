package auth

import (
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
)

type User struct {
	Subject  string `json:"subject"`
	Issuer   string `json:"issuer"`
	Username string `json:"username"`
}

func RequireToken(verifier *oidc.IDTokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		fields := strings.Fields(c.GetHeader("Authorization"))
		reject := func() {
			c.Header("WWW-Authenticate", `Bearer realm="findingtrail"`)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		}
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			reject()
			return
		}
		token, err := verifier.Verify(c.Request.Context(), fields[1])
		if err != nil || token.Subject == "" {
			reject()
			return
		}
		var claims struct {
			Type     string `json:"typ"`
			Username string `json:"preferred_username"`
		}
		// Keycloak access tokens carry typ=Bearer; ID tokens cannot call this API.
		if err := token.Claims(&claims); err != nil || claims.Type != "Bearer" {
			reject()
			return
		}
		c.Set("user", User{Subject: token.Subject, Issuer: token.Issuer, Username: claims.Username})
		c.Next()
	}
}

func Identity(c *gin.Context) { c.JSON(http.StatusOK, c.MustGet("user")) }
