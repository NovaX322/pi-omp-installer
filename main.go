package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

//go:embed adapter.ps1
var adapter []byte

const appVersion = "0.1.0"

var stable = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func language(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	for _, lang := range []string{"zh", "es", "ja"} {
		if strings.HasPrefix(s, lang) {
			return lang
		}
	}
	return "en"
}
func heading(lang string) string {
	switch language(lang) {
	case "zh":
		return "Pi / OMP 安装器 — 独立目录，不覆盖现有配置"
	case "es":
		return "Instalador Pi / OMP — directorio aislado, conserva la configuración"
	case "ja":
		return "Pi / OMP インストーラー — 独立ディレクトリ、既存設定を保持"
	default:
		return "Pi / OMP Installer — isolated directory, preserves existing settings"
	}
}
func getJSON(ctx context.Context, client *http.Client, url string, dst any) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("metadata requires HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "pi-omp-installer/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("metadata HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(dst)
}
func resolve(ctx context.Context, client *http.Client, product, requested string) (string, error) {
	if requested != "latest" {
		if !stable.MatchString(requested) {
			return "", errors.New("version must be latest or exact stable X.Y.Z")
		}
		return requested, nil
	}
	var version string
	if product == "pi" {
		var data struct {
			Version string `json:"version"`
		}
		if err := getJSON(ctx, client, "https://pi.dev/api/installer/releases/latest", &data); err != nil {
			return "", err
		}
		version = data.Version
	} else {
		target := "windows-x86_64"
		if runtime.GOARCH == "arm64" {
			target = "windows-arm64"
		}
		var data struct {
			Build struct {
				Version string `json:"version"`
			} `json:"build"`
		}
		if err := getJSON(ctx, client, "https://build.stencil.so/api/products/omp/latest/"+target+"?channel=stable", &data); err != nil {
			return "", err
		}
		version = data.Build.Version
	}
	if !stable.MatchString(version) {
		return "", fmt.Errorf("invalid stable version in metadata: %q", version)
	}
	return version, nil
}
func products(p string) ([]string, error) {
	switch p {
	case "pi", "omp":
		return []string{p}, nil
	case "both":
		return []string{"pi", "omp"}, nil
	default:
		return nil, errors.New("product must be pi, omp or both")
	}
}
func readLine(r *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	s, e := r.ReadString('\n')
	return strings.TrimSpace(s), e
}
func run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("pi-omp-installer", flag.ContinueOnError)
	product := fs.String("product", "", "pi, omp or both (blank: menu)")
	version := fs.String("version", "latest", "latest or exact stable X.Y.Z")
	action := fs.String("action", "install", "install, rollback or status")
	root := fs.String("root", filepath.Join(os.Getenv("LOCALAPPDATA"), "PiOmpInstaller"), "owned installation root")
	locale := fs.String("lang", os.Getenv("PI_INSTALLER_LANG"), "UI locale: zh, en, es, ja (unknown falls back to en)")
	translated := fs.Bool("translated", false, "require a version-matched tested translation pack")
	yes := fs.Bool("yes", false, "confirm changes without prompting")
	dry := fs.Bool("dry-run", false, "resolve versions and print plan without installation")
	addPath := fs.Bool("add-to-path", false, "append launcher directory to current-user PATH")
	showVersion := fs.Bool("version-info", false, "print installer version")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *showVersion {
		fmt.Println(appVersion)
		return nil
	}
	if *translated {
		return errors.New("no tested translation packs are published; original-language install is available without --translated (no silent downgrade)")
	}
	if *action != "install" && *action != "rollback" && *action != "status" {
		return errors.New("unsupported action")
	}
	fmt.Println(heading(*locale))
	fmt.Println("Product UI language is separate; translations/plugins are not bundled.")
	reader := bufio.NewReader(os.Stdin)
	if *product == "" {
		v, e := readLine(reader, "1. Pi  2. OMP  3. Both / 两者\nSelect / 选择 [1-3]: ")
		if e != nil {
			return errors.New("input required: use --product pi|omp|both for noninteractive mode")
		}
		switch v {
		case "1":
			*product = "pi"
		case "2":
			*product = "omp"
		case "3":
			*product = "both"
		default:
			return errors.New("invalid selection")
		}
		v, e = readLine(reader, "Install directory / 安装目录 ["+*root+"]: ")
		if e != nil {
			return e
		}
		if v != "" {
			*root = v
		}
	}
	list, err := products(*product)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	*root = abs
	if *action == "status" {
		for _, p := range list {
			b, e := os.ReadFile(filepath.Join(*root, p, "current.json"))
			if e != nil {
				return e
			}
			fmt.Printf("%s: %s\n", p, b)
		}
		return nil
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("insecure redirect")
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	versions := map[string]string{}
	for _, p := range list {
		if *action == "install" {
			v, e := resolve(ctx, client, p, *version)
			if e != nil {
				return fmt.Errorf("resolve %s: %w", p, e)
			}
			versions[p] = v
		}
		fmt.Printf("%s %s %s -> %s\n", *action, p, versions[p], *root)
	}
	fmt.Printf("PATH change: %t; configs/credentials: untouched; portable dependencies: automatic\n", *addPath)
	if *dry {
		fmt.Println("Dry run: no install files or PATH changes.")
		return nil
	}
	if runtime.GOOS != "windows" {
		return errors.New("installation requires Windows; use --dry-run for inspection")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return errors.New("Windows x64/ARM64 only")
	}
	if !*yes {
		s, e := readLine(reader, "Proceed / 继续? [y/N]: ")
		if e != nil || !strings.EqualFold(s, "y") {
			return errors.New("cancelled; no installation performed")
		}
	}
	temp, err := os.MkdirTemp("", "pi-omp-adapter-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	script := filepath.Join(temp, "adapter.ps1")
	if err := os.WriteFile(script, adapter, 0600); err != nil {
		return err
	}
	for _, p := range list {
		a := []string{"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Product", p, "-Action", *action, "-Root", *root}
		if versions[p] != "" {
			a = append(a, "-Version", versions[p])
		}
		if *addPath {
			a = append(a, "-AddToPath")
		}
		cmd := exec.CommandContext(ctx, "powershell.exe", a...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s failed (other products are independent): %w", p, err)
		}
	}
	fmt.Println("Done. Open a new terminal if PATH was changed. Existing commands are not replaced.")
	return nil
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
