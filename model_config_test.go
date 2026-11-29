package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func modelConfigTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"PI_CODING_AGENT_DIR", "PI_CONFIG_DIR", "PI_PROFILE", "OMP_PROFILE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestModelConfigAgentDir(t *testing.T) {
	home := modelConfigTestHome(t)
	pi := filepath.Join(home, ".pi", "agent")
	omp := filepath.Join(home, ".omp", "agent")
	alternate := filepath.Join(home, "alternate agent")
	check := func(product, want string) {
		t.Helper()
		got, err := modelConfigAgentDir(product)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", product, got, err, want)
		}
	}
	check("pi", pi)
	check("omp", omp)
	t.Setenv("PI_CONFIG_DIR", ".custom")
	omp = filepath.Join(home, ".custom", "agent")
	check("pi", pi)
	check("omp", omp)
	t.Setenv("PI_CODING_AGENT_DIR", alternate)
	check("pi", alternate)
	check("omp", alternate)
	t.Setenv("PI_PROFILE", "fallback")
	fallback := filepath.Join(home, ".custom", "profiles", "fallback", "agent")
	check("pi", alternate)
	check("omp", fallback)
	t.Setenv("OMP_PROFILE", " primary ")
	check("omp", filepath.Join(home, ".custom", "profiles", "primary", "agent"))
	t.Setenv("OMP_PROFILE", "default")
	check("omp", alternate)
	t.Setenv("PI_CODING_AGENT_DIR", fallback)
	check("omp", omp)
	for _, profile := range []string{"", "../escape", "trailing.", "com9.profile", "UPPER"} {
		t.Setenv("OMP_PROFILE", profile)
		check("omp", omp)
	}
}

func TestPiModelConfigAgentDir(t *testing.T) {
	home := modelConfigTestHome(t)
	want := filepath.Join(home, "custom agent")
	path := filepath.ToSlash(want)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	fileURL := (&url.URL{Scheme: "file", Path: path}).String()
	inputs := []string{"~/custom agent", fileURL}
	if runtime.GOOS == "windows" {
		slashPath := strings.ToLower(filepath.VolumeName(want)[:1]) + filepath.ToSlash(want[2:])
		inputs = append(inputs, `~\custom agent`, "/"+slashPath, "/mnt/"+slashPath, "/cygdrive/"+slashPath)
	}
	for _, input := range inputs {
		got, err := piModelConfigAgentDir(input)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", input, got, err, want)
		}
	}
}

func TestFindModelConfigOMPPrecedence(t *testing.T) {
	dir := t.TempDir()
	spec := modelConfigs["omp"]
	check := func(want string, exists bool) {
		t.Helper()
		got, found, err := findModelConfig(dir, spec)
		if err != nil || found != exists || got != filepath.Join(dir, want) {
			t.Errorf("got %q, %t, %v; want %q, %t", got, found, err, want, exists)
		}
	}
	check("models.yml", false)
	for _, name := range []string{"models.json", "models.yaml", "models.yml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		check(name, true)
	}
}

func TestCreateModelConfigDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new agent", "models.json")
	if err := createModelConfig(path, modelConfigs["pi"].starter); err != nil {
		t.Fatal(err)
	}
	if err := createModelConfig(path, "do not overwrite"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second creation: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]map[string]any
	if err := json.Unmarshal(data, &config); err != nil || len(config) != 1 || config["providers"] == nil || len(config["providers"]) != 0 {
		t.Fatalf("not a minimal Pi config: %q, %v", data, err)
	}
}

func TestOfferModelConfigDefaultSkipAndOptIn(t *testing.T) {
	home := modelConfigTestHome(t)
	ui := installerUI{input: bufio.NewReader(strings.NewReader("\ny\n"))}
	var opened []string
	ui.offerModelConfigWithEditor([]string{"pi", "omp"}, func(path string) error {
		opened = append(opened, path)
		return nil
	})
	if _, err := os.Stat(filepath.Join(home, ".pi")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("skipping Pi modified its profile: %v", err)
	}
	want := filepath.Join(home, ".omp", "agent", "models.yml")
	if len(opened) != 1 || opened[0] != want {
		t.Fatalf("opened %q; want just %q", opened, want)
	}
	if data, err := os.ReadFile(want); err != nil || string(data) != "providers: {}\n" {
		t.Fatalf("not a minimal OMP config: %q, %v", data, err)
	}
}

func TestOfferModelConfigRespectsAgentDirOverride(t *testing.T) {
	home := modelConfigTestHome(t)
	override := filepath.Join(home, "custom agent")
	t.Setenv("PI_CODING_AGENT_DIR", override)
	ui := installerUI{input: bufio.NewReader(strings.NewReader("y\n"))}
	var opened []string
	ui.offerModelConfigWithEditor([]string{"pi"}, func(path string) error {
		opened = append(opened, path)
		return nil
	})
	want := filepath.Join(override, "models.json")
	if len(opened) != 1 || opened[0] != want {
		t.Fatalf("opened %q; want just %q", opened, want)
	}
	if data, err := os.ReadFile(want); err != nil || string(data) != modelConfigs["pi"].starter {
		t.Fatalf("not the minimal Pi starter: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".pi")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("override was ignored and the default profile was touched: %v", err)
	}
}

func TestOfferModelConfigContinuesAfterEditorFailure(t *testing.T) {
	home := modelConfigTestHome(t)
	ui := installerUI{input: bufio.NewReader(strings.NewReader("y\ny\n"))}
	piPath := filepath.Join(home, ".pi", "agent", "models.json")
	ompPath := filepath.Join(home, ".omp", "agent", "models.yaml")
	for _, path := range []string{piPath, ompPath} {
		if err := createModelConfig(path, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	var opened []string
	ui.offerModelConfigWithEditor([]string{"pi", "omp"}, func(path string) error {
		opened = append(opened, path)
		if path == piPath {
			return errors.New("fake editor failure")
		}
		return nil
	})
	if len(opened) != 2 || opened[0] != piPath || opened[1] != ompPath {
		t.Fatalf("opened %q; want %q, %q", opened, piPath, ompPath)
	}
	for _, path := range opened {
		if data, err := os.ReadFile(path); err != nil || string(data) != "fixture" {
			t.Fatalf("%q changed: %q, %v", path, data, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".omp", "agent", "models.yml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("existing models.yaml was shadowed: %v", err)
	}
}
