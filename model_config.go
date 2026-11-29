package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type modelConfigSpec struct {
	name, docs, starter string
	files               []string
}

var modelConfigs = map[string]modelConfigSpec{
	"pi": {
		name:    "Pi",
		docs:    "https://docs.pi.dev/latest/models#configure-a-compatible-endpoint",
		starter: "{\n  \"providers\": {}\n}\n",
		files:   []string{"models.json"},
	},
	"omp": {
		name:    "OMP",
		docs:    "https://github.com/can1357/oh-my-pi/blob/main/docs/models.md",
		starter: "providers: {}\n",
		// OMP reads .yml first, falls back to .yaml, and migrates .json only when neither exists.
		files: []string{"models.yml", "models.yaml", "models.json"},
	},
}

func (ui installerUI) offerModelConfig(products []string) {
	ui.offerModelConfigWithEditor(products, openModelConfigInNotepad)
}

func (ui installerUI) offerModelConfigWithEditor(products []string, openEditor func(string) error) {
	for _, product := range products {
		spec, ok := modelConfigs[product]
		if !ok {
			continue
		}
		ui.section(spec.name + " · " + ui.tr("Custom model configuration", "自定义模型配置", "Configuración de modelos personalizados", "カスタムモデルの設定"))
		docs := ui.tr("Documentation", "文档", "Documentación", "ドキュメント") + ": " + spec.docs
		fmt.Println(docs)
		if err := ui.offerProductModelConfig(product, spec, docs, openEditor); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %s: %v\n", spec.name, ui.tr("Could not open model configuration", "无法打开模型配置", "No se pudo abrir la configuración de modelos", "モデル設定を開けませんでした"), err)
		}
	}
}

func (ui installerUI) offerProductModelConfig(product string, spec modelConfigSpec, docs string, openEditor func(string) error) error {
	dir, err := modelConfigAgentDir(product)
	if err != nil {
		return err
	}
	path, exists, err := findModelConfig(dir, spec)
	if err != nil {
		return err
	}
	fileLabel := ui.tr("File", "文件", "Archivo", "ファイル")
	details := []string{fileLabel + ": " + path, docs}
	if filepath.Base(path) == "models.json" && product == "omp" {
		details = append(details, ui.tr("OMP may migrate this legacy file to models.yml on startup.", "OMP 可能在启动时将此旧版文件迁移为 models.yml。", "OMP puede migrar este archivo antiguo a models.yml al iniciarse.", "OMP は起動時にこの旧形式のファイルを models.yml に移行することがあります。"))
	}
	if !exists {
		details = append(details, ui.tr("Opening creates an empty configuration if the file is missing.", "选择打开时，如果文件不存在，将创建空配置。", "Al abrir, se creará una configuración vacía si el archivo no existe.", "ファイルがない場合は、開く際に空の設定を作成します。"))
	}
	fmt.Println(details[0])
	for _, note := range details[2:] {
		fmt.Println(note)
	}
	if !ui.confirmModelConfig(spec.name, details) {
		return nil
	}
	// OMP may have created or migrated its file while the prompt was open.
	selectedPath, exists, err := findModelConfig(dir, spec)
	if err != nil {
		return err
	}
	if selectedPath != path {
		fmt.Println(fileLabel + ": " + selectedPath)
	}
	if !exists {
		if err := createModelConfig(selectedPath, spec.starter); err != nil {
			return err
		}
	}
	if err := openEditor(selectedPath); err != nil {
		return fmt.Errorf("%s: %w", selectedPath, err)
	}
	return nil
}

func (ui installerUI) confirmModelConfig(name string, details []string) bool {
	title := name + ": " + ui.tr("Open custom model configuration in Notepad?", "在记事本中打开自定义模型配置？", "¿Abrir la configuración de modelos en el Bloc de notas?", "カスタムモデルの設定をメモ帳で開きますか？")
	if ui.color {
		choice, err := ui.keyMenu(title, []string{ui.tr("Skip", "跳过", "Omitir", "スキップ"), ui.tr("Open in Notepad", "用记事本打开", "Abrir en el Bloc de notas", "メモ帳で開く")}, nil, details)
		return err == nil && choice == 1
	}
	answer, err := readLine(ui.input, title+" [y/N]: ")
	return err == nil && strings.EqualFold(answer, "y")
}

func modelConfigAgentDir(product string) (string, error) {
	override := os.Getenv("PI_CODING_AGENT_DIR")
	if product == "pi" && override != "" {
		return piModelConfigAgentDir(override)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if product == "pi" {
		return filepath.Abs(filepath.Join(home, ".pi", "agent"))
	}
	configDir := os.Getenv("PI_CONFIG_DIR")
	if configDir == "" {
		configDir = ".omp"
	}
	root := filepath.Join(home, configDir)
	profile, ok := os.LookupEnv("OMP_PROFILE")
	piProfile := ompModelConfigProfile(os.Getenv("PI_PROFILE"))
	if !ok {
		profile = piProfile
	}
	if profile = ompModelConfigProfile(profile); profile != "" {
		return filepath.Abs(filepath.Join(root, "profiles", profile, "agent"))
	}
	// OMP ignores an inherited override pointing to the prior PI_PROFILE's agent directory.
	if override != "" && (piProfile == "" || override != filepath.Join(root, "profiles", piProfile, "agent")) {
		return filepath.Abs(override)
	}
	return filepath.Abs(filepath.Join(root, "agent"))
}

var ompModelProfileName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
var ompModelReservedProfile = regexp.MustCompile(`(?i)^(?:CON|PRN|AUX|NUL|COM[0-9]|LPT[0-9])(?:\.|$)`)
var piModelWindowsShellPath = regexp.MustCompile(`(?i)^/(?:mnt/|cygdrive/)?([a-z])(?:/(.*))?$`)

func ompModelConfigProfile(value string) string {
	name := strings.TrimSpace(value)
	if name == "default" || !ompModelProfileName.MatchString(name) || strings.HasSuffix(name, ".") || ompModelReservedProfile.MatchString(name) {
		return ""
	}
	return name
}

func piModelConfigAgentDir(dir string) (string, error) {
	if runtime.GOOS == "windows" && !strings.Contains(dir, `\`) {
		if parts := piModelWindowsShellPath.FindStringSubmatch(dir); parts != nil {
			dir = strings.ToUpper(parts[1]) + `:\` + filepath.FromSlash(parts[2])
		}
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(dir, `~\`)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[2:])
		}
	}
	if strings.HasPrefix(dir, "file://") {
		u, err := url.Parse(dir)
		if err != nil || u.User != nil || u.Port() != "" || !strings.HasPrefix(u.Path, "/") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
			return "", errors.New("invalid file URL in PI_CODING_AGENT_DIR")
		}
		dir = u.Path
		if runtime.GOOS == "windows" {
			if strings.Contains(strings.ToLower(u.EscapedPath()), "%5c") {
				return "", errors.New("invalid file URL in PI_CODING_AGENT_DIR")
			}
			if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
				dir = `\\` + u.Host + filepath.FromSlash(dir)
			} else if len(dir) >= 3 && dir[2] == ':' && filepath.VolumeName(dir[1:]) != "" {
				dir = dir[1:]
			} else {
				return "", errors.New("invalid file URL in PI_CODING_AGENT_DIR")
			}
		} else if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return "", errors.New("invalid file URL in PI_CODING_AGENT_DIR")
		}
	}
	return filepath.Abs(dir)
}

func findModelConfig(dir string, spec modelConfigSpec) (string, bool, error) {
	for _, name := range spec.files {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil && info.Mode()&fs.ModeSymlink != 0 {
			info, err = os.Stat(path)
		}
		if err != nil {
			return "", false, err
		}
		if !info.Mode().IsRegular() {
			return "", false, fmt.Errorf("%s is not a regular file", path)
		}
		return path, true, nil
	}
	return filepath.Join(dir, spec.files[0]), false, nil
}

func createModelConfig(path, starter string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(file, starter)
	return errors.Join(writeErr, file.Close())
}

func openModelConfigInNotepad(path string) error {
	if runtime.GOOS != "windows" {
		return errors.New("Notepad is available only on Windows")
	}
	systemRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(systemRoot) {
		return errors.New("Windows SystemRoot is unavailable")
	}
	cmd := exec.Command(filepath.Join(systemRoot, "System32", "notepad.exe"), path)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
