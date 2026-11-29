package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed translations/catalog.json
var translationCatalog []byte

//go:embed translations/pi-zh.json
var piTranslationDictionary []byte

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var piChunkPattern = regexp.MustCompile(`^dist/bundle/chunks/chunk-[A-Z0-9]+\.js$`)

type translationPack struct {
	Product       string           `json:"product"`
	Version       string           `json:"version"`
	Arch          string           `json:"arch"`
	Kind          string           `json:"kind"`
	Enabled       bool             `json:"enabled"`
	SourceVersion string           `json:"sourceVersion"`
	Source        string           `json:"source"`
	File          string           `json:"file"`
	InputSHA256   string           `json:"inputSHA256,omitempty"`
	OutputSHA256  string           `json:"outputSHA256"`
	Markers       []string         `json:"markers,omitempty"`
	Patches       []ompStringPatch `json:"patches,omitempty"`
}

type ompStringPatch struct {
	Offset int64  `json:"offset"`
	From   string `json:"from"`
	To     string `json:"to"`
}

func loadTranslations() ([]translationPack, error) {
	var packs []translationPack
	if err := json.Unmarshal(translationCatalog, &packs); err != nil {
		return nil, err
	}
	seen := map[[4]string]bool{}
	for _, p := range packs {
		key := [4]string{p.Product, p.Version, p.Arch, p.Kind}
		valid := stable.MatchString(p.Version) && stable.MatchString(p.SourceVersion) &&
			(p.Arch == "amd64" || p.Arch == "arm64") && (p.Kind == "native" || p.Kind == "adapted") &&
			sha256Pattern.MatchString(p.OutputSHA256) && !seen[key]
		switch p.Product {
		case "pi":
			valid = valid && piChunkPattern.MatchString(p.File) && sha256Pattern.MatchString(p.InputSHA256) && len(p.Markers) > 0 && len(p.Patches) == 0
		case "omp":
			valid = valid && p.File == "omp.exe" && sha256Pattern.MatchString(p.InputSHA256) && len(p.Patches) > 0
		default:
			valid = false
		}
		if !valid {
			return nil, fmt.Errorf("invalid translation catalog entry: %v", key)
		}
		seen[key] = true
	}
	return packs, nil
}

func compareVersions(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		// Compare decimal components without integer overflow.
		xi, yi := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		if len(xi) != len(yi) {
			return len(xi) - len(yi)
		}
		if order := strings.Compare(xi, yi); order != 0 {
			return order
		}
	}
	return 0
}

func translationOptions(packs []translationPack, product, arch, requested string, exact bool) (compatible, adapted *translationPack) {
	for i := range packs {
		p := &packs[i]
		if !p.Enabled || p.Product != product || p.Arch != arch {
			continue
		}
		if p.Kind == "adapted" && p.Version == requested {
			adapted = p
		}
		// A separately verified adaptation does not stand in for the compatible-version choice.
		if p.Kind == "native" && (p.Version == requested || !exact && compareVersions(p.Version, requested) <= 0) &&
			(compatible == nil || compareVersions(p.Version, compatible.Version) > 0) {
			compatible = p
		}
	}
	return compatible, adapted
}

func pickTranslation(mode, product, requested string, compatible, adapted *translationPack) (*translationPack, error) {
	var p *translationPack
	switch mode {
	case "original":
		return nil, nil
	case "compatible":
		p = compatible
	case "adapted":
		p = adapted
	default:
		return nil, fmt.Errorf("unknown translation mode %q", mode)
	}
	if p == nil {
		return nil, fmt.Errorf("%s %s: %s Chinese translation unavailable for this Windows architecture/version", strings.ToUpper(product), requested, mode)
	}
	return p, nil
}

func (ui installerUI) chooseTranslation(product, version string, compatible, adapted *translationPack) (string, error) {
	label := func(name string, pack *translationPack) string {
		if pack == nil {
			return name + ui.tr(" · unavailable", " · 暂不可用", " · no disponible", " · 利用不可")
		}
		if pack.Kind == "adapted" {
			return name + " · " + pack.SourceVersion + " → " + pack.Version
		}
		return name + " · " + pack.Version
	}
	options := []string{
		ui.tr("Original language", "原文界面", "Idioma original", "元の言語") + " · " + version,
		label(ui.tr("Latest compatible Chinese version", "安装支持汉化的最新版", "Última versión compatible en chino", "中国語対応の最新バージョン"), compatible),
		label(ui.tr("Adapt older Chinese translation", "在目标版本上使用旧版译文", "Adaptar una traducción anterior", "旧版の中国語訳を適用"), adapted),
		ui.tr("Cancel", "取消", "Cancelar", "中止"),
	}
	modes := []string{"original", "compatible", "adapted"}
	title := strings.ToUpper(product) + " " + version + " · " + ui.tr("Product language", "产品界面语言", "Idioma del producto", "製品の表示言語")
	for {
		choice, err := ui.menu(title, options)
		if err != nil || choice == len(modes) {
			return "", errCancelled
		}
		if _, err := pickTranslation(modes[choice], product, version, compatible, adapted); err == nil {
			return modes[choice], nil
		}
		message := ui.tr("This translation is unavailable for the selected version and architecture.", "当前版本和架构没有已验证的该类汉化。", "No hay traducción verificada para esta versión y arquitectura.", "このバージョンとアーキテクチャでは未検証です。")
		if ui.color {
			if _, err := ui.keyMenu(title, []string{ui.tr("Back", "返回", "Volver", "戻る")}, nil, []string{message}); err != nil {
				return "", err
			}
		} else {
			fmt.Println(message)
		}
	}
}

func (ui installerUI) describeTranslation(p *translationPack, requested string) string {
	if p == nil {
		return ui.tr("Original language", "原文界面", "Idioma original", "元の言語")
	}
	label := ui.tr("Simplified Chinese (partial)", "简体中文（部分界面）", "Chino simplificado (parcial)", "簡体字中国語（一部）")
	if p.Kind == "adapted" {
		label += " · " + p.SourceVersion + " → " + p.Version
	} else if p.Version != requested {
		label += " · " + requested + " → " + p.Version
	}
	return label
}

func translationArguments(p *translationPack) []string {
	if p == nil {
		return nil
	}
	return []string{"-TranslationSHA256", p.OutputSHA256, "-TranslationArch", p.Arch, "-TranslationKind", p.Kind, "-TranslationFile", p.File, "-TranslationInputSHA256", p.InputSHA256}
}
