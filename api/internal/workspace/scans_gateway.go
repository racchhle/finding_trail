package workspace

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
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

const scanRequestLimit = 200

type scanRunState struct {
	requestSlots  atomic.Int64
	slotMu        sync.Mutex
	activeSlots   int
	stopAtLimit   context.CancelFunc
	authorize     func(context.Context) error
	progress      func(string)
	requests      atomic.Int64
	successful    atomic.Int64
	bytes         atomic.Int64
	nucleiBytes   atomic.Int64
	nucleiResults atomic.Int64
	limited       atomic.Bool
	blocked       atomic.Bool
	failed        atomic.Bool
	observed      sync.Map
	zapPages      sync.Map
	baseResponses sync.Map
	pages         *sync.Map // Optional base-page snapshots for local postprocessing.
}

type observedService struct {
	AssetID string `json:"asset_id"`
	IP      string `json:"ip"`
	Origin  string `json:"origin"`
}

func scanQueryValueAllowed(value string, maxRunes int) bool {
	return len([]rune(value)) <= maxRunes && strings.IndexFunc(value, func(r rune) bool { return r < 32 || r == 127 }) < 0
}

func scanQueryAllowed(target ScanTarget, query url.Values) bool {
	if target.NucleiSQLiMode == "tags" {
		if len(query) < 1 || len(query) > 32 {
			return false
		}
		for _, values := range query {
			if len(values) < 1 || len(values) > 8 {
				return false
			}
			for _, value := range values {
				if !scanQueryValueAllowed(value, 4096) {
					return false
				}
			}
		}
		return true
	}
	if len(target.Parameters) == 0 {
		return false
	}
	if target.NucleiSQLiMode == "dast" {
		if len(query) < 1 || len(query) > len(target.Parameters) {
			return false
		}
	} else if len(query) != 1 {
		return false
	}
	for name, values := range query {
		allowed := false
		for _, candidate := range target.Parameters {
			allowed = allowed || name == candidate
		}
		maxRunes := 200
		if target.NucleiSQLiMode == "dast" {
			maxRunes = 4096
		}
		if !allowed || len(values) != 1 || !scanQueryValueAllowed(values[0], maxRunes) {
			return false
		}
	}
	return true
}

func reportNucleiSQLiRequest(state *scanRunState, target ScanTarget, method string, endpoint *url.URL, bodyBytes int) {
	message := Redact(endpoint.String())
	runes := []rune(message)
	if len(runes) > 300 {
		message = string(runes[:299]) + "…"
	}
	state.report(fmt.Sprintf("Nuclei SQLi %s · %s %s · body %d byte", target.NucleiSQLiMode, method, message, bodyBytes))
}

func redirectDestination(base *url.URL, res *http.Response) string {
	switch res.StatusCode {
	case 301, 302, 303, 307, 308:
	default:
		return ""
	}
	location := res.Header.Get("Location")
	if location == "" || len(location) > 4096 {
		return ""
	}
	dest, err := base.Parse(location)
	if err != nil || dest.Hostname() == "" || (dest.Scheme != "https" && dest.Scheme != "http") {
		return ""
	}
	// Redirects may contain login tokens. Keep only the destination origin and path.
	dest.User, dest.RawQuery, dest.ForceQuery, dest.Fragment, dest.RawFragment = nil, "", false, "", ""
	return Redact(dest.String())
}

// Capture only the configured page; a template-specific URL can legitimately return a different status.
func pageMetadata(res *http.Response, data []byte) serviceMetadata {
	meta := serviceMetadata{Status: res.StatusCode}
	if server := strings.TrimSpace(res.Header.Get("Server")); server != "" && len(server) <= 100 {
		meta.Technologies = []string{Redact(server)}
	}
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		meta.TLSVersion = tls.VersionName(res.TLS.Version)
		meta.CipherSuite = tls.CipherSuiteName(res.TLS.CipherSuite)
		verified := len(res.TLS.VerifiedChains) > 0
		meta.ChainVerified = &verified
		for _, suite := range tls.InsecureCipherSuites() {
			if suite.ID == res.TLS.CipherSuite {
				insecure := true
				meta.InsecureCipher = &insecure
				break
			}
		}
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
	if len(target.Parameters) > 0 {
		if _, err = safeInjectionParameters(target.Parameters); err != nil {
			return nil, err
		}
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
				if !scanIPAllowed(ip, allow) || denied[ip.Unmap()] || (len(target.Parameters) > 0 || target.NucleiSQLiMode != "") && !scanIPListed(ip, allow) {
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
		nucleiSQLi := target.NucleiSQLiMode != ""
		parsedQuery, queryErr := url.ParseQuery(r.URL.RawQuery)
		queryAllowed := queryErr == nil && (r.URL.RawQuery == "" || scanQueryAllowed(target, parsedQuery))
		methodAllowed := r.Method == http.MethodGet || r.Method == http.MethodHead || nucleiSQLi && (r.Method == http.MethodPost || r.Method == http.MethodPut)
		if !methodAllowed || r.Host != listener.Addr().String() || r.URL.IsAbs() || !queryAllowed || r.URL.ForceQuery || strings.IndexFunc(r.URL.Path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 || strings.ContainsAny(r.URL.Path, "%\\\x00") || !withinPath(r.URL.Path, base.Path) || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") && r.URL.Path != "/" {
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
		if nucleiSQLi {
			state.slotMu.Lock()
			if state.requestSlots.Load() >= scanRequestLimit {
				state.slotMu.Unlock()
				http.Error(w, "Request limit", 429)
				return
			}
			state.requestSlots.Add(1)
			state.activeSlots++
			state.slotMu.Unlock()
			defer func() {
				state.slotMu.Lock()
				defer state.slotMu.Unlock()
				state.activeSlots--
				if state.activeSlots == 0 && state.requestSlots.Load() == scanRequestLimit && state.stopAtLimit != nil {
					state.stopAtLimit()
				}
			}()
		} else if state.requests.Add(1) > scanRequestLimit {
			state.limited.Store(true)
			http.Error(w, "Request limit", 429)
			return
		}
		var requestBody []byte
		if nucleiSQLi && r.Body != nil {
			body, bodyErr := io.ReadAll(io.LimitReader(r.Body, (64<<10)+1))
			if bodyErr != nil || len(body) > 64<<10 {
				state.blocked.Store(true)
				http.Error(w, "Outside scan scope", 403)
				return
			}
			requestBody = body
		}
		outbound := *base
		outbound.Path = r.URL.Path
		outbound.RawPath = ""
		outbound.RawQuery = r.URL.RawQuery
		req, e := http.NewRequestWithContext(requestCtx, r.Method, outbound.String(), bytes.NewReader(requestBody))
		if e != nil {
			state.failed.Store(true)
			http.Error(w, "Invalid target", 502)
			return
		}
		if contentType := r.Header.Get("Content-Type"); nucleiSQLi && contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if target.CORSMode {
			req.Header.Set("Origin", r.Header.Get("Origin"))
		}
		req.Header.Set("User-Agent", "FindingTrail/1.0 (authorized HTTP baseline)")
		if nucleiSQLi {
			reportNucleiSQLiRequest(state, target, r.Method, &outbound, len(requestBody))
		}
		var peer atomic.Pointer[net.TCPAddr]
		req = req.WithContext(httptrace.WithClientTrace(requestCtx, &httptrace.ClientTrace{
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				if nucleiSQLi && info.Err == nil {
					state.requests.Add(1)
				}
			},
			GotConn: func(info httptrace.GotConnInfo) {
				if addr, ok := info.Conn.RemoteAddr().(*net.TCPAddr); ok {
					peer.Store(addr)
				}
			},
		}))
		res, e := g.transport.RoundTrip(req)
		if e != nil {
			state.failed.Store(true)
			if nucleiSQLi {
				state.report(fmt.Sprintf("Nuclei SQLi %s · %s · request gagal", target.NucleiSQLiMode, r.Method))
			}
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
		if nucleiSQLi {
			state.report(fmt.Sprintf("Nuclei SQLi %s · %s · respons HTTP %d · body %d byte", target.NucleiSQLiMode, r.Method, res.StatusCode, len(data)))
		}
		if addr := peer.Load(); addr != nil {
			service := observedService{target.Asset.ID, addr.AddrPort().Addr().Unmap().String(), base.Scheme + "://" + base.Host}
			now := time.Now().UTC()
			state.observed.Store(service, now)
			if r.Method == "GET" && r.URL.RawQuery == "" && path.Clean("/"+r.URL.Path) == path.Clean("/"+base.Path) {
				state.zapPages.Store(outbound.String(), zapSample(outbound.String(), res, len(data) > 0))
				meta := pageMetadata(res, data)
				meta.RedirectTo = redirectDestination(&outbound, res)
				state.baseResponses.Store(service, meta)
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
