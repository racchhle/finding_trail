package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

type xssBrowserProxy struct {
	URL       string
	server    *http.Server
	transport *http.Transport
}

func newXSSBrowserProxy(gatewayURL string) (*xssBrowserProxy, error) {
	gateway, err := url.Parse(gatewayURL)
	if err != nil || gateway.Scheme != "http" || gateway.Hostname() != "127.0.0.1" {
		return nil, errors.New("Gateway browser tidak valid")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(gateway)
			request.Out.Header.Del("Authorization")
			request.Out.Header.Del("Cookie")
		},
		Transport: transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Gateway browser unavailable", http.StatusBadGateway)
		},
	}
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect || r.URL.Scheme != "http" || r.URL.Host != gateway.Host {
				http.Error(w, "Outside browser scope", http.StatusForbidden)
				return
			}
			proxy.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() { _ = server.Serve(listener) }()
	return &xssBrowserProxy{URL: "http://" + listener.Addr().String(), server: server, transport: transport}, nil
}

func (p *xssBrowserProxy) Close() {
	_ = p.server.Close()
	p.transport.CloseIdleConnections()
}

func confirmXSSExecution(ctx context.Context, binary, proxyURL string, base *url.URL, parameter string, onPayload func(string)) (bool, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return false, errors.New("Marker browser tidak dapat dibuat")
	}
	token := hex.EncodeToString(random)
	payload := "<script>document.documentElement.setAttribute('data-ft-xss','" + token + "')</script>"
	target := *base
	target.RawQuery = url.Values{parameter: {payload}}.Encode()
	dir, err := os.MkdirTemp("", "findingtrail-xss-")
	if err != nil {
		return false, errors.New("Profil browser sementara tidak tersedia")
	}
	defer os.RemoveAll(dir)
	browserCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{
		"--headless=new", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--disable-background-networking", "--disable-component-update", "--disable-default-apps",
		"--disable-extensions", "--disable-sync", "--disable-features=WebRTC,MediaRouter,Translate,OptimizationHints",
		"--no-first-run", "--no-default-browser-check", "--incognito", "--user-data-dir=" + dir,
		"--proxy-server=" + proxyURL, "--proxy-bypass-list=<-loopback>",
		"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
		"--virtual-time-budget=2000", "--dump-dom", target.String(),
	}
	cmd := exec.CommandContext(browserCtx, binary, args...)
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "XDG_CACHE_HOME=" + dir, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, errors.New("Output browser tidak tersedia")
	}
	if err = cmd.Start(); err != nil {
		return false, errors.New("Chromium headless tidak dapat dimulai")
	}
	if onPayload != nil {
		onPayload(payload)
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, (2<<20)+1))
	waitErr := cmd.Wait()
	if browserCtx.Err() != nil {
		return false, browserCtx.Err()
	}
	if readErr != nil || len(data) > 2<<20 || waitErr != nil {
		return false, errors.New("Chromium headless berhenti dengan kegagalan")
	}
	return strings.Contains(string(data), `data-ft-xss="`+token+`"`), nil
}
