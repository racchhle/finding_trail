package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
)

func TestProtectedIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256",
			"n": enc(key.N.Bytes()), "e": enc(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()
	verifier := oidc.NewVerifier("https://identity.example/realms/findingtrail",
		oidc.NewRemoteKeySet(context.Background(), jwks.URL),
		&oidc.Config{ClientID: "findingtrail-api", SupportedSigningAlgs: []string{"RS256"}})
	router := gin.New()
	router.GET("/api/me", RequireToken(verifier), Identity)
	cases := []struct {
		name, issuer, audience, subject, typ string
		expiry                               int64
		signingKey                           *rsa.PrivateKey
		status                               int
	}{
		{"valid", "https://identity.example/realms/findingtrail", "findingtrail-api", "pentester-id", "Bearer", time.Now().Add(time.Hour).Unix(), key, 200},
		{"expired", "https://identity.example/realms/findingtrail", "findingtrail-api", "pentester-id", "Bearer", time.Now().Add(-time.Hour).Unix(), key, 401},
		{"wrong issuer", "https://evil.example", "findingtrail-api", "pentester-id", "Bearer", time.Now().Add(time.Hour).Unix(), key, 401},
		{"wrong audience", "https://identity.example/realms/findingtrail", "other-api", "pentester-id", "Bearer", time.Now().Add(time.Hour).Unix(), key, 401},
		{"forged signature", "https://identity.example/realms/findingtrail", "findingtrail-api", "pentester-id", "Bearer", time.Now().Add(time.Hour).Unix(), otherKey, 401},
		{"missing subject", "https://identity.example/realms/findingtrail", "findingtrail-api", "", "Bearer", time.Now().Add(time.Hour).Unix(), key, 401},
		{"id token", "https://identity.example/realms/findingtrail", "findingtrail-api", "pentester-id", "ID", time.Now().Add(time.Hour).Unix(), key, 401},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			header := enc([]byte(`{"alg":"RS256","kid":"test"}`))
			payload, err := json.Marshal(map[string]any{"iss": tc.issuer, "aud": tc.audience, "sub": tc.subject, "typ": tc.typ, "exp": tc.expiry, "preferred_username": "tester"})
			if err != nil {
				t.Fatal(err)
			}
			unsigned := header + "." + enc(payload)
			digest := sha256.Sum256([]byte(unsigned))
			signature, err := rsa.SignPKCS1v15(rand.Reader, tc.signingKey, crypto.SHA256, digest[:])
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/api/me", nil)
			req.Header.Set("Authorization", "Bearer "+unsigned+"."+enc(signature))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("status = %d; want %d: %s", res.Code, tc.status, res.Body.String())
			}
			if tc.status == 200 {
				var identity map[string]string
				if err := json.Unmarshal(res.Body.Bytes(), &identity); err != nil {
					t.Fatal(err)
				}
				if identity["subject"] != tc.subject || identity["issuer"] != tc.issuer {
					t.Fatalf("wrong identity: %v", identity)
				}
			}
		})
	}
	for _, value := range []string{"", "Basic abc", "Bearer", "Bearer invalid", "Bearer a b"} {
		req := httptest.NewRequest("GET", "/api/me", nil)
		req.Header.Set("Authorization", value)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != 401 {
			t.Fatalf("header %q returned %d", value, res.Code)
		}
	}
}
