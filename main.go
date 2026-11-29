package main

import (
	"bufio"
	"context"
	"embed"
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

//go:embed stage-npm.cjs
var npmStage []byte

//go:embed translations/apply-pi.cjs
var applyPiTranslation []byte

//go:embed extensions/*.mjs
var extensionFiles embed.FS

const appVersion = "0.4.0"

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
		target, _ := ompTarget()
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
	translated := fs.Bool("translated", false, "require a tested Chinese translation at the requested version")
	piLanguage := fs.String("pi-language", "", "original, compatible, or adapted")
	ompLanguage := fs.String("omp-language", "", "original, compatible, or adapted")
	yes := fs.Bool("yes", false, "confirm changes without prompting")
	dry := fs.Bool("dry-run", false, "resolve versions and print plan without installation")
	addPath := fs.Bool("add-to-path", false, "append launcher directory to current-user PATH")
	showVersion := fs.Bool("version-info", false, "print installer version")
	plain := fs.Bool("plain", false, "use the numeric menu")
	piSource := fs.String("pi-source", "official", "official, npmmirror, huawei, tencent, or yarn")
	ompSource := fs.String("omp-source", "official", "official, github, or gh-proxy")
	extensions := fs.String("pi-extensions", "", "comma-separated context-meter,prompt-checklist")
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
	if *translated && (*piLanguage != "" || *ompLanguage != "") {
		return errors.New("--translated cannot be combined with explicit product language flags")
	}
	if *action != "install" && *action != "rollback" && *action != "status" {
		return errors.New("unsupported action")
	}
	interactive := *product == ""
	ui := installerUI{input: bufio.NewReader(os.Stdin), lang: language(*locale)}
	if interactive && !*plain {
		if restore, ok := openConsole(); ok {
			defer restore()
			ui.color = true
		}
	}
	fmt.Println(heading(*locale))
	if interactive {
		choice, err := ui.menu(ui.tr("Choose products", "选择产品", "Elegir productos", "製品を選択"), []string{"Pi", "OMP", ui.tr("Pi + OMP", "Pi + OMP（两者）", "Pi + OMP", "Pi + OMP")})
		if err != nil {
			return err
		}
		*product = []string{"pi", "omp", "both"}[choice]
		if ui.color {
			resetConsoleInput()
		}
		prompt := ui.tr("Install directory", "安装目录", "Directorio de instalación", "インストール先")
		v, err := readLine(ui.input, fmt.Sprintf("%s [%s]: ", prompt, *root))
		if err != nil {
			return errCancelled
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
	requestedVersions := map[string]string{}
	translations := map[string]*translationPack{}
	languageModes := map[string]string{"pi": *piLanguage, "omp": *ompLanguage}
	sources := map[string]string{"pi": *piSource, "omp": *ompSource}
	packs, err := loadTranslations()
	if err != nil {
		return err
	}
	for _, p := range list {
		if *action == "install" {
			v, e := resolve(ctx, client, p, *version)
			if e != nil {
				return fmt.Errorf("resolve %s: %w", p, e)
			}
			requestedVersions[p] = v
			compatible, adapted := translationOptions(packs, p, platformArch(), v, *version != "latest" || *translated)
			mode := languageModes[p]
			if *translated {
				mode = "compatible"
				if compatible == nil {
					mode = "adapted"
				}
			} else if interactive && mode == "" {
				mode, err = ui.chooseTranslation(p, v, compatible, adapted)
				if err != nil {
					return err
				}
			} else if mode == "" {
				mode = "original"
			}
			pack, err := pickTranslation(mode, p, v, compatible, adapted)
			if err != nil {
				return err
			}
			translations[p] = pack
			if pack != nil {
				v = pack.Version
			}
			versions[p] = v
			if interactive {
				picked, err := ui.chooseSource(ctx, client, p, v)
				if err != nil {
					return err
				}
				sources[p] = picked
			}
			if err := validateSource(p, sources[p]); err != nil {
				return err
			}
		}
	}
	if *action == "install" && versions["pi"] != "" && interactive && versions["pi"] != extensionVersion {
		fmt.Printf("Pi %s: optional extensions are validated for Pi %s only.\n", versions["pi"], extensionVersion)
	}
	if *action == "install" && versions["pi"] == extensionVersion && interactive {
		chosen, err := ui.selectExtensions()
		if err != nil {
			return err
		}
		*extensions = chosen
	}
	selectedExtensions, err := validateExtensions(*extensions, versions["pi"])
	if err != nil {
		return err
	}
	planTitle := ui.tr("Installation plan", "安装确认", "Plan de instalación", "インストール内容")
	plan := []string{ui.tr("Directory", "目录", "Directorio", "インストール先") + ": " + *root}
	for _, p := range list {
		productName := "Pi"
		if p == "omp" {
			productName = "OMP"
		}
		if *action == "install" {
			source := sourceName(p, sources[p])
			plan = append(plan, fmt.Sprintf("%s %s  ·  %s  ·  %s: %s", productName, versions[p], ui.describeTranslation(translations[p], requestedVersions[p]), ui.tr("Locked source", "锁定源", "Fuente fijada", "固定した配布元"), source))
		} else {
			plan = append(plan, fmt.Sprintf("%s %s", *action, productName))
		}
	}
	if versions["pi"] != "" {
		labels := strings.Join(selectedExtensions, ", ")
		if labels == "" {
			labels = ui.tr("None", "不安装", "Ninguna", "なし")
		}
		plan = append(plan, ui.tr("Pi extensions", "Pi 扩展", "Extensiones de Pi", "Pi 拡張")+": "+labels)
		plan = append(plan, ui.tr("Pi runtime and metadata use their upstream sites.", "Pi 运行时和版本清单从各自的上游站点下载。", "El entorno y los metadatos de Pi se descargan de sus sitios oficiales.", "Pi のランタイムとメタデータは配布元から取得します。"))
	}
	pathNote := ui.tr("User PATH: unchanged", "用户 PATH：保持原样", "PATH de usuario: sin cambios", "ユーザー PATH：変更なし")
	if *addPath {
		pathNote = ui.tr("User PATH: add launchers", "用户 PATH：添加启动器目录", "PATH de usuario: añadir iniciadores", "ユーザー PATH：起動コマンドを追加")
	}
	plan = append(plan, pathNote)
	if !ui.color || *yes || *dry {
		ui.section(planTitle)
		for _, line := range plan {
			fmt.Println("  " + line)
		}
	}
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
		if ui.color {
			choice, err := ui.keyMenu(planTitle, []string{ui.tr("Cancel", "取消", "Cancelar", "中止"), ui.tr("Install", "开始安装", "Instalar", "インストール開始")}, nil, plan)
			if err != nil || choice != 1 {
				return errCancelled
			}
		} else {
			s, err := readLine(ui.input, ui.tr("Proceed? [y/N]: ", "继续? [y/N]: ", "¿Continuar? [y/N]: ", "続けますか？ [y/N]: "))
			if err != nil || !strings.EqualFold(s, "y") {
				return errCancelled
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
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
	if versions["pi"] != "" {
		if err := os.WriteFile(filepath.Join(temp, "stage-npm.cjs"), npmStage, 0600); err != nil {
			return err
		}
	}
	if translations["pi"] != nil {
		for name, data := range map[string][]byte{"apply-pi.cjs": applyPiTranslation, "pi-zh.json": piTranslationDictionary} {
			if err := os.WriteFile(filepath.Join(temp, name), data, 0600); err != nil {
				return err
			}
		}
	}
	if pack := translations["omp"]; pack != nil {
		patches, err := json.Marshal(pack.Patches)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(temp, "omp-zh.json"), patches, 0600); err != nil {
			return err
		}
	}
	for _, id := range selectedExtensions {
		name := id + ".mjs"
		data, err := extensionFiles.ReadFile("extensions/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(temp, name), data, 0600); err != nil {
			return err
		}
	}
	for _, p := range list {
		a := []string{"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Product", p, "-Action", *action, "-Root", *root}
		if versions[p] != "" {
			a = append(a, "-Version", versions[p], "-Source", sources[p])
			a = append(a, translationArguments(translations[p])...)
		}
		if p == "pi" && len(selectedExtensions) != 0 {
			a = append(a, "-Extensions", strings.Join(selectedExtensions, ","))
		}
		if *addPath {
			a = append(a, "-AddToPath")
		}
		cmd := exec.CommandContext(ctx, "powershell.exe", a...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			if *action == "install" {
				return fmt.Errorf("%s failed with locked source %q: %w. Restart to retry or explicitly select another source", p, sources[p], err)
			}
			return fmt.Errorf("%s failed: %w", p, err)
		}
	}
	fmt.Println("Done. Open a new terminal if PATH was changed. Existing commands are not replaced.")
	if interactive && !*yes && *action == "install" && ctx.Err() == nil {
		if ui.color {
			resetConsoleInput()
		}
		ui.offerModelConfig(list)
	}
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
