package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	probeBytes   = 2 << 20
	probeTimeout = 8 * time.Second
	peAMD64      = 0x8664
	peARM64      = 0xaa64
)

var probeRange = fmt.Sprintf("0-%d", probeBytes-1)

type sourceRoute struct {
	id, name, host, pathPrefix string
}

var piRoutes = []sourceRoute{
	{id: "official", name: "npm", host: "registry.npmjs.org"},
	{id: "npmmirror", name: "npmmirror", host: "registry.npmmirror.com"},
	{id: "huawei", name: "Huawei Cloud npm", host: "mirrors.huaweicloud.com", pathPrefix: "/repository/npm"},
	{id: "tencent", name: "Tencent Cloud npm", host: "mirrors.cloud.tencent.com", pathPrefix: "/npm"},
	{id: "yarn", name: "Yarn Registry", host: "registry.yarnpkg.com"},
}

var ompRoutes = []sourceRoute{
	{id: "official", name: "Stencil"},
	{id: "github", name: "GitHub Releases", host: "github.com"},
	{id: "gh-proxy", name: "GH-Proxy (public relay)", host: "gh-proxy.org"},
}

type downloadSource struct {
	sourceRoute
	probe     string
	size      int64  // Complete artifact size, if known from upstream metadata.
	peMachine uint16 // Zero denotes an npm tarball.
}

type measurement struct {
	latency time.Duration
	rate    float64
	err     error
}

func ompTarget() (string, string) {
	if platformArch() == "arm64" {
		return "windows-arm64", "omp-windows-arm64.exe"
	}
	return "windows-x86_64", "omp-windows-x64.exe"
}

func productSources(ctx context.Context, client *http.Client, product, version string) ([]downloadSource, error) {
	if product == "pi" {
		path := "/@earendil-works/pi-coding-agent/-/pi-coding-agent-" + version + ".tgz"
		sources := make([]downloadSource, 0, len(piRoutes))
		for _, route := range piRoutes {
			sources = append(sources, downloadSource{sourceRoute: route, probe: "https://" + route.host + route.pathPrefix + path})
		}
		return sources, nil
	}
	target, file := ompTarget()
	var metadata struct {
		Build    struct{ Version string }
		Download string
		File     struct {
			Name, SHA256 string
			Size         int64
		}
	}
	metadataClient := *client
	metadataClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if err := getJSON(ctx, &metadataClient, "https://build.stencil.so/api/products/omp/versions/"+version+"/"+target, &metadata); err != nil {
		return nil, err
	}
	u, err := url.Parse(metadata.Download)
	digest, hashErr := hex.DecodeString(metadata.File.SHA256)
	if err != nil || !isSourceHTTPS(u) || metadata.Build.Version != version || metadata.File.Name != file || metadata.File.Size < probeBytes || hashErr != nil || len(digest) != 32 {
		return nil, fmt.Errorf("invalid OMP artifact metadata for %s", version)
	}
	github := "https://github.com/can1357/oh-my-pi/releases/download/v" + version + "/" + file
	machine := uint16(peAMD64)
	if target == "windows-arm64" {
		machine = peARM64
	}
	sources := make([]downloadSource, 0, len(ompRoutes))
	for _, route := range ompRoutes {
		probe := github
		switch route.id {
		case "official":
			route.host, probe = u.Hostname(), metadata.Download
		case "gh-proxy":
			probe = "https://" + route.host + "/" + github
		}
		sources = append(sources, downloadSource{sourceRoute: route, probe: probe, size: metadata.File.Size, peMachine: machine})
	}
	return sources, nil
}

func sourceRoutes(product string) []sourceRoute {
	switch product {
	case "pi":
		return piRoutes
	case "omp":
		return ompRoutes
	default:
		return nil
	}
}

func sourceName(product, id string) string {
	for _, route := range sourceRoutes(product) {
		if route.id == id {
			if route.host != "" {
				return route.name + " (" + route.host + ")"
			}
			return route.name
		}
	}
	return id
}

func isSourceHTTPS(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && u.Hostname() != "" && (u.Port() == "" || u.Port() == "443")
}

func (source downloadSource) allows(u *url.URL) bool {
	if !isSourceHTTPS(u) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.EqualFold(host, source.host) ||
		source.id == "npmmirror" && host == "cdn.npmmirror.com" ||
		source.id == "github" && (host == "release-assets.githubusercontent.com" || host == "objects.githubusercontent.com")
}

func (source downloadSource) checkProbeResponse(resp *http.Response) error {
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return fmt.Errorf("unexpected response encoding %q", encoding)
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "html") {
		return fmt.Errorf("unexpected response type %s", ct)
	}
	rangeHeader := resp.Header.Get("Content-Range")
	switch resp.StatusCode {
	case http.StatusPartialContent:
		total, ok := strings.CutPrefix(rangeHeader, "bytes "+probeRange+"/")
		size, err := strconv.ParseInt(total, 10, 64)
		if !ok || err != nil || size < probeBytes || (source.size > 0 && size != source.size) || (resp.ContentLength >= 0 && resp.ContentLength != probeBytes) {
			return fmt.Errorf("unexpected partial response: %q (%d bytes)", rangeHeader, resp.ContentLength)
		}
	case http.StatusOK:
		// A server may ignore Range. Read only the same prefix used for a 206.
		if rangeHeader != "" || (resp.ContentLength >= 0 && (resp.ContentLength < probeBytes || (source.size > 0 && resp.ContentLength != source.size))) {
			return fmt.Errorf("unexpected full response: %q (%d bytes)", rangeHeader, resp.ContentLength)
		}
	default:
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (source downloadSource) checkProbeArtifact(sample []byte) error {
	if source.peMachine == 0 {
		r, err := gzip.NewReader(bytes.NewReader(sample))
		if err == nil {
			defer r.Close()
			entry, err := tar.NewReader(io.LimitReader(r, 64<<10)).Next()
			if err == nil && (entry.Name == "package" || strings.HasPrefix(entry.Name, "package/")) {
				return nil
			}
		}
		return fmt.Errorf("not an npm tarball")
	}
	offset := int64(binary.LittleEndian.Uint32(sample[60:64]))
	if string(sample[:2]) != "MZ" || offset < 64 || offset > int64(len(sample))-6 || string(sample[offset:offset+4]) != "PE\x00\x00" || binary.LittleEndian.Uint16(sample[offset+4:offset+6]) != source.peMachine {
		return fmt.Errorf("not a Windows executable for this architecture")
	}
	return nil
}

func measure(ctx context.Context, client *http.Client, source downloadSource) measurement {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.probe, nil)
	if err != nil {
		return measurement{err: err}
	}
	if !source.allows(req.URL) {
		return measurement{err: fmt.Errorf("invalid source URL")}
	}
	probeClient := *client
	probeClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !source.allows(req.URL) || len(via) > 5 {
			return fmt.Errorf("unsupported redirect from %s", source.name)
		}
		return nil
	}
	req.Header.Set("Range", "bytes="+probeRange)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "pi-omp-installer/"+appVersion)
	start := time.Now()
	resp, err := probeClient.Do(req)
	if err != nil {
		return measurement{err: err}
	}
	defer resp.Body.Close()
	if err := source.checkProbeResponse(resp); err != nil {
		return measurement{err: err}
	}
	sample := make([]byte, probeBytes)
	if _, err := io.ReadFull(resp.Body, sample[:1]); err != nil {
		return measurement{err: fmt.Errorf("reading first byte: %w", err)}
	}
	latency := time.Since(start)
	n, err := io.ReadFull(resp.Body, sample[1:])
	elapsed := time.Since(start)
	if err != nil {
		return measurement{err: fmt.Errorf("received only %d bytes: %w", n+1, err)}
	}
	if resp.StatusCode == http.StatusPartialContent && resp.ContentLength < 0 {
		var extra [1]byte
		if _, err := io.ReadFull(resp.Body, extra[:]); err != io.EOF {
			return measurement{err: fmt.Errorf("partial response did not end at the requested byte")}
		}
	}
	if err := source.checkProbeArtifact(sample); err != nil {
		return measurement{err: err}
	}
	return measurement{latency: latency, rate: float64(probeBytes) / elapsed.Seconds()}
}

func testSources(ctx context.Context, client *http.Client, sources []downloadSource, onProbe func(int, downloadSource)) ([]measurement, int) {
	results := make([]measurement, len(sources))
	// Never pit sources against each other for the user's bandwidth.
	for i, source := range sources {
		if err := ctx.Err(); err != nil {
			results[i] = measurement{err: err}
			continue
		}
		if onProbe != nil {
			onProbe(i, source)
		}
		results[i] = measure(ctx, client, source)
	}
	return results, recommendSource(results)
}

func recommendSource(results []measurement) int {
	best := -1
	for i, result := range results {
		if result.err == nil && (best < 0 || result.rate > results[best].rate) {
			best = i
		}
	}
	return best
}

func validateSource(product, source string) error {
	for _, route := range sourceRoutes(product) {
		if route.id == source {
			return nil
		}
	}
	return fmt.Errorf("unsupported %s download source %q", product, source)
}
