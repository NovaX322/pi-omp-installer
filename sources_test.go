package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPiSourceRoutes(t *testing.T) {
	const artifact = "/@earendil-works/pi-coding-agent/-/pi-coding-agent-1.7.0.tgz"
	want := map[string]string{
		"official":  "registry.npmjs.org",
		"npmmirror": "registry.npmmirror.com",
		"huawei":    "mirrors.huaweicloud.com/repository/npm",
		"tencent":   "mirrors.cloud.tencent.com/npm",
		"yarn":      "registry.yarnpkg.com",
	}
	sources, err := productSources(context.Background(), nil, "pi", "1.7.0")
	if err != nil || len(sources) != len(want) {
		t.Fatalf("productSources() = %v, %v", sources, err)
	}
	for _, source := range sources {
		if base, ok := want[source.id]; !ok || source.probe != "https://"+base+artifact || validateSource("pi", source.id) != nil {
			t.Errorf("unexpected Pi source: %+v", source)
		}
		delete(want, source.id)
	}
	if validateSource("pi", "gh-proxy") == nil || validateSource("omp", "yarn") == nil || validateSource("omp", "gh-proxy.org") == nil {
		t.Fatal("accepted source outside the product's route table")
	}
}

func TestOmpSourceRoutes(t *testing.T) {
	target, file := ompTarget()
	const official = "https://dl.stencil.so/builds/omp/test/"
	const github = "https://github.com/can1357/oh-my-pi/releases/download/v19.3.0/"
	client := &http.Client{Transport: sourceTestTransport(func(r *http.Request) (*http.Response, error) {
		if got := r.URL.String(); got != "https://build.stencil.so/api/products/omp/versions/19.3.0/"+target {
			t.Fatalf("unexpected metadata URL: %s", got)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"build":{"version":"19.3.0"},"download":%q,"file":{"name":%q,"size":4000000,"sha256":%q}}`, official+file, file, strings.Repeat("a", 64))))}, nil
	})}
	sources, err := productSources(context.Background(), client, "omp", "19.3.0")
	if err != nil || len(sources) != 3 {
		t.Fatalf("productSources() = %v, %v", sources, err)
	}
	for i, want := range []struct{ id, prefix string }{{"official", official}, {"github", github}, {"gh-proxy", "https://gh-proxy.org/" + github}} {
		if got := sources[i]; got.id != want.id || got.probe != want.prefix+file || got.size != 4000000 || got.peMachine == 0 || validateSource("omp", got.id) != nil {
			t.Errorf("unexpected OMP source: %+v", got)
		}
	}
}

func TestOmpMetadataRejectsRedirect(t *testing.T) {
	target, _ := ompTarget()
	client := &http.Client{Transport: sourceTestTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	if sources, err := productSources(context.Background(), client, "omp", "19.3.0"); err == nil || sources != nil {
		t.Fatalf("productSources() = %v, %v; want redirect rejection for %s", sources, err, target)
	}
}

func TestSourceNames(t *testing.T) {
	for _, tc := range []struct{ product, id, want string }{
		{"pi", "official", "npm (registry.npmjs.org)"},
		{"pi", "npmmirror", "npmmirror (registry.npmmirror.com)"},
		{"pi", "huawei", "Huawei Cloud npm (mirrors.huaweicloud.com)"},
		{"pi", "tencent", "Tencent Cloud npm (mirrors.cloud.tencent.com)"},
		{"pi", "yarn", "Yarn Registry (registry.yarnpkg.com)"},
		{"omp", "official", "Stencil"},
		{"omp", "github", "GitHub Releases (github.com)"},
		{"omp", "gh-proxy", "GH-Proxy (public relay) (gh-proxy.org)"},
		{"omp", "unknown", "unknown"},
	} {
		if got := sourceName(tc.product, tc.id); got != tc.want {
			t.Errorf("sourceName(%q, %q) = %q; want %q", tc.product, tc.id, got, tc.want)
		}
	}
}

type sourceTestTransport func(*http.Request) (*http.Response, error)

func (f sourceTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSourceAllowsOnlyLockedHosts(t *testing.T) {
	for _, tc := range []struct {
		route sourceRoute
		url   string
		allow bool
	}{
		{piRoutes[1], "https://cdn.npmmirror.com/package.tgz", true},
		{piRoutes[2], "https://registry.npmjs.org/package.tgz", false},
		{ompRoutes[1], "https://release-assets.githubusercontent.com/file.exe", true},
		{ompRoutes[2], "https://gh-proxy.org:443/file.exe", true},
		{ompRoutes[2], "https://gh-proxy.com/file.exe", false},
		{ompRoutes[2], "https://github.com/file.exe", false},
		{ompRoutes[2], "https://gh-proxy.org.example.com/file.exe", false},
		{ompRoutes[2], "https://gh-proxy.org:444/file.exe", false},
		{ompRoutes[2], "https://user@gh-proxy.org/file.exe", false},
		{ompRoutes[2], "http://gh-proxy.org/file.exe", false},
	} {
		u, err := url.Parse(tc.url)
		if err != nil {
			t.Fatal(err)
		}
		if got := (downloadSource{sourceRoute: tc.route}).allows(u); got != tc.allow {
			t.Errorf("%s allows %s = %t; want %t", tc.route.id, tc.url, got, tc.allow)
		}
	}
}

func TestMeasure(t *testing.T) {
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0644}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	pack := make([]byte, probeBytes+1)
	copy(pack, compressed.Bytes())
	exe := make([]byte, probeBytes+1)
	copy(exe, "MZ")
	binary.LittleEndian.PutUint32(exe[60:], 120)
	copy(exe[120:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(exe[124:], peARM64)
	badExe := bytes.Clone(exe)
	binary.LittleEndian.PutUint32(badExe[60:], ^uint32(0))
	partial := fmt.Sprintf("bytes %s/%d", probeRange, len(pack))
	for _, tc := range []struct {
		name, rangeHeader, encoding, location string
		status                                int
		body                                  []byte
		machine                               uint16
		size                                  int64
		chunked                               bool
		wantError                             string
	}{
		{name: "partial tarball", status: 206, rangeHeader: partial, body: pack[:probeBytes]},
		{name: "server ignores range", status: 200, body: pack},
		{name: "chunked partial", status: 206, rangeHeader: partial, chunked: true, body: pack[:probeBytes]},
		{name: "overlong chunked partial", status: 206, rangeHeader: partial, chunked: true, body: pack, wantError: "did not end"},
		{name: "partial PE", status: 206, rangeHeader: partial, body: exe[:probeBytes], machine: peARM64, size: int64(len(exe))},
		{name: "wrong PE architecture", status: 206, rangeHeader: partial, body: exe[:probeBytes], machine: peAMD64, wantError: "not a Windows executable"},
		{name: "malformed PE offset", status: 206, rangeHeader: partial, body: badExe[:probeBytes], machine: peARM64, wantError: "not a Windows executable"},
		{name: "unexpected upstream size", status: 206, rangeHeader: partial, body: exe[:probeBytes], machine: peARM64, size: 4000000, wantError: "unexpected partial response"},
		{name: "malformed range", status: 206, rangeHeader: "bytes 1-2097152/7000000", body: pack[:probeBytes], wantError: "unexpected partial response"},
		{name: "short body", status: 206, rangeHeader: partial, chunked: true, body: pack[:32], wantError: "received only 32 bytes"},
		{name: "binary-labeled error page", status: 200, body: bytes.Repeat([]byte("<html>"), probeBytes/6+1), wantError: "not an npm tarball"},
		{name: "content encoding", status: 206, rangeHeader: partial, encoding: "gzip", body: pack[:probeBytes], wantError: "unexpected response encoding"},
		{name: "cross-host redirect", status: 302, location: "https://example.invalid/tarball", wantError: "unsupported redirect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Keep the route at HTTPS port 443 while dialing a local TLS test server.
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") != "bytes="+probeRange || r.Header.Get("Accept-Encoding") != "identity" {
					t.Error("missing sample request headers")
				}
				w.Header().Set("Content-Type", "application/octet-stream")
				if tc.rangeHeader != "" {
					w.Header().Set("Content-Range", tc.rangeHeader)
				}
				if tc.location != "" {
					w.Header().Set("Location", tc.location)
				}
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				if !tc.chunked {
					w.Header().Set("Content-Length", fmt.Sprint(len(tc.body)))
				}
				w.WriteHeader(tc.status)
				if tc.chunked {
					w.(http.Flusher).Flush()
				}
				_, _ = w.Write(tc.body)
			}))
			defer server.Close()
			client := server.Client()
			transport := client.Transport.(*http.Transport)
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			source := downloadSource{sourceRoute: sourceRoute{host: "example.com"}, probe: "https://example.com/artifact", peMachine: tc.machine, size: tc.size}
			got := measure(context.Background(), client, source)
			if tc.wantError != "" {
				if got.err == nil || !strings.Contains(got.err.Error(), tc.wantError) {
					t.Fatalf("measure() error = %v, want %q", got.err, tc.wantError)
				}
				return
			}
			if got.err != nil || got.latency <= 0 || got.rate <= 0 {
				t.Fatalf("unexpected measurement: %+v", got)
			}
		})
	}
}
