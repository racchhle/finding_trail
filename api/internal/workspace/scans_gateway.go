package workspace

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"
)

type scanRunState struct {
	authorize     func(context.Context) error
	requests      atomic.Int64
	successful    atomic.Int64
	bytes         atomic.Int64
	limited       atomic.Bool
	blocked       atomic.Bool
	failed        atomic.Bool
	observed      sync.Map
	baseResponses sync.Map
	pages         *sync.Map // Optional base-page snapshots for local postprocessing.
}

type observedService struct {
	AssetID string `json:"asset_id"`
	IP      string `json:"ip"`
	Origin  string `json:"origin"`
}

// Capture only the configured page; a template-specific URL can legitimately return a different status.
func pageMetadata(res *http.Response, data []byte) serviceMetadata {
	meta := serviceMetadata{Status: res.StatusCode}
	if server := strings.TrimSpace(res.Header.Get("Server")); server != "" && len(server) <= 100 {
		meta.Technologies = []string{Redact(server)}
	}
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		cert := res.TLS.PeerCertificates[0]
		meta.Issuer = cert.Issuer.CommonName
		meta.CertificateName = cert.Subject.CommonName
		if meta.CertificateName == "" && len(cert.DNSNames) > 0 {
			meta.CertificateName = cert.DNSNames[0]
		}
		meta.ExpiresAt = &cert.NotAfter
	}
	if strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
		tokens := html.NewTokenizer(bytes.NewReader(data))
		for {
			kind := tokens.Next()
			if kind == html.ErrorToken {
				break
			}
			if kind != html.StartTagToken {
				continue
			}
			name, _ := tokens.TagName()
			if string(name) == "title" && tokens.Next() == html.TextToken {
				title := []rune(strings.TrimSpace(string(tokens.Text())))
				meta.Title = Redact(string(title[:min(200, len(title))]))
				break
			}
		}
	}
	return meta
}

type scanGateway struct {
	URL       string
	target    ScanTarget
	server    *http.Server
	listener  net.Listener
	transport *http.Transport
}

func (g *scanGateway) Close() { g.server.Close(); g.transport.CloseIdleConnections() }
func scanResolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}
func newScanGateway(ctx context.Context, target ScanTarget, allow []netip.Prefix, denyHosts []string, ticker *time.Ticker, state *scanRunState) (*scanGateway, error) {
	base, err := url.Parse(target.URL)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	g := &scanGateway{URL: "http://" + listener.Addr().String(), target: target, listener: listener}
	g.transport = &http.Transport{
		Proxy: nil, DisableKeepAlives: true, DisableCompression: true, ResponseHeaderTimeout: 8 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
		DialContext: func(dctx context.Context, network, address string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(address)
			if e != nil || host != base.Hostname() {
				state.blocked.Store(true)
				return nil, errors.New("blocked")
			}
			ips, e := scanResolve(dctx, host)
			if e != nil || len(ips) == 0 {
				return nil, errors.New("resolve failed")
			}
			denied := map[netip.Addr]bool{}
			for _, name := range denyHosts {
				protected, e := scanResolve(dctx, name)
				if e != nil {
					state.blocked.Store(true)
					return nil, errors.New("protected network unavailable")
				}
				for _, ip := range protected {
					denied[ip.Unmap()] = true
				}
			}
			for _, ip := range ips {
				if !scanIPAllowed(ip, allow) || denied[ip.Unmap()] {
					state.blocked.Store(true)
					return nil, errors.New("blocked")
				}
			}
			// Validate all answers, then dial a literal IP: no second DNS lookup/rebinding window.
			var last error
			for _, ip := range ips {
				conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dctx, network, net.JoinHostPort(ip.String(), port))
				if e == nil {
					return conn, nil
				}
				last = e
			}
			return nil, last
		},
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != "GET" && r.Method != "HEAD") || r.Host != listener.Addr().String() || r.URL.IsAbs() || r.URL.RawQuery != "" || r.URL.ForceQuery || strings.IndexFunc(r.URL.Path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 || strings.ContainsAny(r.URL.Path, "%\\\x00") || !withinPath(r.URL.Path, base.Path) || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") && r.URL.Path != "/" {
			state.blocked.Store(true)
			http.Error(w, "Outside scan scope", 403)
			return
		}
		requestCtx, cancelRequest := context.WithTimeout(r.Context(), 8*time.Second)
		stopJob := context.AfterFunc(ctx, cancelRequest)
		defer func() { stopJob(); cancelRequest() }()
		select {
		case <-requestCtx.Done():
			http.Error(w, "Scan stopped", 503)
			return
		case <-ticker.C:
		}
		if state.authorize != nil {
			if e := state.authorize(requestCtx); e != nil {
				state.blocked.Store(true)
				http.Error(w, "Scan no longer authorized", 403)
				return
			}
		}
		if state.requests.Add(1) > 200 {
			state.limited.Store(true)
			http.Error(w, "Request limit", 429)
			return
		}
		outbound := *base
		outbound.Path = r.URL.Path
		outbound.RawPath = ""
		outbound.RawQuery = ""
		req, e := http.NewRequestWithContext(requestCtx, r.Method, outbound.String(), nil)
		if e != nil {
			state.failed.Store(true)
			http.Error(w, "Invalid target", 502)
			return
		}
		req.Header.Set("User-Agent", "FindingTrail/1.0 (authorized HTTP baseline)")
		var peer atomic.Pointer[net.TCPAddr]
		req = req.WithContext(httptrace.WithClientTrace(requestCtx, &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) {
				if addr, ok := info.Conn.RemoteAddr().(*net.TCPAddr); ok {
					peer.Store(addr)
				}
			},
		}))
		res, e := g.transport.RoundTrip(req)
		if e != nil {
			state.failed.Store(true)
			http.Error(w, "Target unavailable", 502)
			return
		}
		defer res.Body.Close()
		data, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
		if e != nil {
			state.failed.Store(true)
			http.Error(w, "Response unavailable", 502)
			return
		}
		if len(data) > 1<<20 || state.bytes.Add(int64(len(data))) > 16<<20 {
			state.limited.Store(true)
			http.Error(w, "Response limit", 502)
			return
		}
		state.successful.Add(1)
		if addr := peer.Load(); addr != nil {
			service := observedService{target.Asset.ID, addr.AddrPort().Addr().Unmap().String(), base.Scheme + "://" + base.Host}
			now := time.Now().UTC()
			state.observed.Store(service, now)
			if r.Method == "GET" && path.Clean("/"+r.URL.Path) == path.Clean("/"+base.Path) {
				state.baseResponses.Store(service, pageMetadata(res, data))
				if state.pages != nil {
					state.pages.Store(service, scanPage{status: res.StatusCode, contentType: res.Header.Get("Content-Type"), server: res.Header.Get("Server"), body: data})
				}
			}
		}
		for k, values := range res.Header {
			switch strings.ToLower(k) {
			case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade", "set-cookie", "content-length":
				continue
			}
			for _, value := range values {
				w.Header().Add(k, value)
			}
		}
		w.WriteHeader(res.StatusCode)
		_, _ = w.Write(data)
	})
	g.server = &http.Server{Handler: handler, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() { _ = g.server.Serve(listener) }()
	return g, nil
}
