package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"finding_trail/api/internal/auth"
	"finding_trail/api/internal/workspace"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
)

func required(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s must be set", name)
	}
	return value
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "zap-worker" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		app, err := workspace.Open(ctx)
		if err != nil {
			log.Fatal("ZAP worker database unavailable")
		}
		defer app.DB.Close()
		app.RunZapWorker(ctx)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "certspotter-inventory" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		app, err := workspace.Open(ctx)
		if err != nil {
			log.Fatal("Cert Spotter inventory database unavailable")
		}
		defer app.DB.Close()
		app.ImportCertSpotter(ctx, "/state/certs")
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "scan-worker" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		cfg, err := workspace.ScanConfigFromEnv()
		if err != nil {
			log.Fatal("Invalid scan worker configuration")
		}
		app, err := workspace.Open(ctx)
		if err != nil {
			log.Fatal("Scan worker database unavailable")
		}
		defer app.DB.Close()
		if err = app.RunScanWorker(ctx, cfg); err != nil {
			log.Fatal("Scan worker stopped")
		}
		return
	}
	issuer := required("OIDC_ISSUER")
	audience := required("OIDC_AUDIENCE")
	// JWKS uses the internal Docker address; issuer validation always uses the public URL.
	keysURL := required("OIDC_JWKS_URL")
	lifetime, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &http.Client{Timeout: 5 * time.Second}
	keyContext := oidc.ClientContext(lifetime, client)
	verifier := oidc.NewVerifier(issuer, oidc.NewRemoteKeySet(keyContext, keysURL), &oidc.Config{
		ClientID: audience, SupportedSigningAlgs: []string{"RS256"},
	})
	dbContext, dbCancel := context.WithTimeout(lifetime, 20*time.Second)
	app, err := workspace.Open(dbContext)
	dbCancel()
	if err != nil {
		log.Fatal("Application database unavailable")
	}
	defer app.DB.Close()
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	_ = router.SetTrustedProxies(nil)
	router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/api/me", auth.RequireToken(verifier), auth.Identity)
	app.Register(router.Group("/api", auth.RequireToken(verifier)))
	server := &http.Server{Addr: ":8081", Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() {
		log.Print("FindingTrail API listening on :8081")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-lifetime.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		log.Print("HTTP shutdown failed")
	}
}
