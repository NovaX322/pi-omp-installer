package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLanguage(t *testing.T) {
	for input, want := range map[string]string{"zh-CN": "zh", "zh_TW": "zh", "es-ES": "es", "ja-JP": "ja", "fr-FR": "en", "": "en", "en-GB": "en"} {
		if got := language(input); got != want {
			t.Errorf("%q: %s != %s", input, got, want)
		}
	}
}
func TestProducts(t *testing.T) {
	for _, p := range []string{"pi", "omp", "both"} {
		if _, e := products(p); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := products("../pi"); e == nil {
		t.Fatal("invalid product accepted")
	}
}
func TestVersionValidation(t *testing.T) {
	for _, v := range []string{"1.7.0", "19.3.0"} {
		if got, e := resolve(context.Background(), nil, "pi", v); e != nil || got != v {
			t.Fatalf("%s: %s %v", v, got, e)
		}
	}
	for _, v := range []string{"v1.7.0", "../evil", "1.7.0-beta", "latest/../x", ""} {
		if _, e := resolve(context.Background(), nil, "pi", v); e == nil {
			t.Fatalf("accepted %q", v)
		}
	}
}
func TestJSONHTTPS(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"version":"1.7.0"}`)) }))
	defer s.Close()
	var v struct{ Version string }
	if e := getJSON(context.Background(), s.Client(), s.URL, &v); e != nil || v.Version != "1.7.0" {
		t.Fatalf("%+v %v", v, e)
	}
	if e := getJSON(context.Background(), s.Client(), "http://localhost", &v); e == nil {
		t.Fatal("accepted insecure URL")
	}
}
func TestJSONHTTPError(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer s.Close()
	if e := getJSON(context.Background(), s.Client(), s.URL, new(any)); e == nil || !strings.Contains(e.Error(), "503") {
		t.Fatal(e)
	}
}
func TestDryRunNoWrite(t *testing.T) {
	root := t.TempDir() + "/not-created"
	if e := run(context.Background(), []string{"--product", "both", "--version", "1.7.0", "--root", root, "--dry-run"}); e != nil {
		t.Fatal(e)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("dry run touched installation root: %v", err)
	}
}
func TestTranslationRefusal(t *testing.T) {
	e := run(context.Background(), []string{"--product", "pi", "--version", "0.0.0", "--translated", "--dry-run"})
	if e == nil || !strings.Contains(e.Error(), "Chinese translation unavailable") {
		t.Fatal(e)
	}
}
func TestTranslationSelection(t *testing.T) {
	packs, err := loadTranslations()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ product, latest, previous string }{
		{"pi", "1.7.0", "1.6.1"}, {"omp", "19.3.0", "19.2.1"},
	} {
		compatible, adapted := translationOptions(packs, tc.product, "amd64", tc.latest, false)
		if compatible == nil || compatible.Version != tc.previous || adapted == nil || adapted.Version != tc.latest {
			t.Fatalf("unexpected choices for %s", tc.product)
		}
		compatible, adapted = translationOptions(packs, tc.product, "amd64", tc.latest, true)
		if compatible != nil || adapted == nil {
			t.Fatalf("exact %s must not downgrade", tc.product)
		}
		compatible, adapted = translationOptions(packs, tc.product, "arm64", tc.latest, false)
		if compatible != nil || adapted != nil {
			t.Fatalf("enabled unverified architecture for %s", tc.product)
		}
	}
}

func TestBadAction(t *testing.T) {
	if e := run(context.Background(), []string{"--product", "pi", "--action", "erase"}); e == nil {
		t.Fatal("accepted erase")
	}
}
func TestCancelContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := resolve(ctx, http.DefaultClient, "pi", "latest"); e == nil {
		t.Fatal("cancelled metadata succeeded")
	}
}
