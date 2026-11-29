package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const probeBytes = 256 << 10

var contentRange = regexp.MustCompile(`^bytes 0-262143/[0-9]+$`)

type downloadSource struct {
	id, name, host, probe string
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
		const path = "/@earendil-works/pi-coding-agent/-/pi-coding-agent-"
		return []downloadSource{
			{"official", "npm", "registry.npmjs.org", "https://registry.npmjs.org" + path + version + ".tgz"},
			{"npmmirror", "npmmirror", "registry.npmmirror.com", "https://registry.npmmirror.com" + path + version + ".tgz"},
		}, nil
	}
	target, file := ompTarget()
	var metadata struct {
		Build    struct{ Version string }
		Download string
		File     struct{ SHA256 string }
	}
	if err := getJSON(ctx, client, "https://build.stencil.so/api/products/omp/versions/"+version+"/"+target, &metadata); err != nil {
		return nil, err
	}
	u, err := url.Parse(metadata.Download)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || metadata.Build.Version != version || len(metadata.File.SHA256) != 64 {
		return nil, fmt.Errorf("invalid OMP artifact metadata for %s", version)
	}
	return []downloadSource{
		{"official", "Stencil", u.Hostname(), metadata.Download},
		{"github", "GitHub Releases", "github.com", "https://github.com/can1357/oh-my-pi/releases/download/v" + version + "/" + file},
	}, nil
}

func sourceName(product, id string) string {
	switch id {
	case "npmmirror":
		return "npmmirror (registry.npmmirror.com)"
	case "github":
		return "GitHub Releases (github.com)"
	default:
		if product == "pi" {
			return "npm (registry.npmjs.org)"
		}
		return "Stencil"
	}
}

func (source downloadSource) allows(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == strings.ToLower(source.host) ||
		source.id == "npmmirror" && host == "cdn.npmmirror.com" ||
		source.id == "github" && (host == "release-assets.githubusercontent.com" || host == "objects.githubusercontent.com")
}

func measure(ctx context.Context, client *http.Client, source downloadSource) measurement {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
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
	req.Header.Set("Range", "bytes=0-262143")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "pi-omp-installer/"+appVersion)
	start := time.Now()
	resp, err := probeClient.Do(req)
	if err != nil {
		return measurement{err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && (resp.StatusCode != http.StatusPartialContent || !contentRange.MatchString(resp.Header.Get("Content-Range"))) {
		return measurement{err: fmt.Errorf("HTTP %d", resp.StatusCode)}
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") {
		return measurement{err: fmt.Errorf("unexpected response type %s", ct)}
	}
	latency := time.Since(start)
	n, err := io.CopyN(io.Discard, resp.Body, probeBytes)
	if err != nil {
		return measurement{err: fmt.Errorf("received only %d bytes", n)}
	}
	return measurement{latency: latency, rate: float64(n) / time.Since(start).Seconds()}
}

func testSources(ctx context.Context, client *http.Client, sources []downloadSource) ([]measurement, int) {
	results := make([]measurement, len(sources))
	var wg sync.WaitGroup
	for i, source := range sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = measure(ctx, client, source)
		}()
	}
	wg.Wait()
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
	if source == "official" || product == "pi" && source == "npmmirror" || product == "omp" && source == "github" {
		return nil
	}
	return fmt.Errorf("unsupported %s download source %q", product, source)
}
