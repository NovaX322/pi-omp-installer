package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

var errCancelled = errors.New("cancelled; no installation performed")

type installerUI struct {
	input *bufio.Reader
	color bool
	lang  string
}

func (ui installerUI) tr(en, zh, es, ja string) string {
	switch ui.lang {
	case "zh":
		return zh
	case "es":
		return es
	case "ja":
		return ja
	default:
		return en
	}
}

func (ui installerUI) section(title string) {
	if ui.color {
		fmt.Printf("\n\x1b[1;36m── %s ──\x1b[0m\n", title)
	} else {
		fmt.Printf("\n%s\n", title)
	}
}

func (ui installerUI) menu(title string, options []string) (int, error) {
	if !ui.color {
		ui.section(title)
		for i, option := range options {
			fmt.Printf("  %d. %s\n", i+1, option)
		}
		answer, err := readLine(ui.input, ui.tr("Select / 选择: ", "选择: ", "Elegir: ", "選択: "))
		if err != nil {
			return 0, errCancelled
		}
		n, err := strconv.Atoi(answer)
		if err != nil || n < 1 || n > len(options) {
			return 0, errors.New("invalid selection")
		}
		return n - 1, nil
	}
	return ui.keyMenu(title, options, nil, nil)
}

func (ui installerUI) keyMenu(title string, options []string, checked []bool, details []string) (int, error) {
	selected := 0
	if checked != nil {
		selected = len(checked)
	}
	fmt.Print("\x1b[?1049h\x1b[?25l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	for {
		fmt.Print("\x1b[H\x1b[2J")
		fmt.Printf("\x1b[1;36m  PI  /  OMP     WINDOWS     v%s\x1b[0m\n\n", appVersion)
		fmt.Printf("  \x1b[1m%s\x1b[0m\n\n", title)
		for _, detail := range details {
			fmt.Printf("  %s\n", detail)
		}
		if len(details) != 0 {
			fmt.Println()
		}
		for i, option := range options {
			pointer := "  "
			if i == selected {
				pointer = "› "
				fmt.Print("\x1b[1;36m")
			}
			prefix := ""
			if checked != nil && i < len(checked) {
				prefix = "[ ] "
				if checked[i] {
					prefix = "[x] "
				}
			}
			fmt.Printf("  %s%s%s\x1b[0m\n", pointer, prefix, option)
		}
		fmt.Printf("\n  %s\x1b[0m", ui.tr("↑ ↓ Move   Enter Select   Esc Cancel", "↑ ↓ 移动   Enter 选择   Esc 取消", "↑ ↓ Mover   Enter Elegir   Esc Cancelar", "↑ ↓ 移動   Enter 選択   Esc 中止"))
		if checked != nil {
			fmt.Print("   Space [x]")
		}
		key, err := consoleKey()
		if err != nil {
			return 0, err
		}
		switch key {
		case 0x1b:
			return 0, errCancelled
		case 0x26:
			selected = (selected + len(options) - 1) % len(options)
		case 0x28:
			selected = (selected + 1) % len(options)
		case 0x20:
			if checked != nil && selected < len(checked) {
				checked[selected] = !checked[selected]
			}
		case 0x0d:
			if checked == nil || selected == len(checked) {
				return selected, nil
			}
			checked[selected] = !checked[selected]
		}
	}
}

func (ui installerUI) chooseSource(ctx context.Context, client *http.Client, product, version string) (string, error) {
	sources, err := productSources(ctx, client, product, version)
	if err != nil {
		return "", err
	}
	for {
		ui.section(fmt.Sprintf("%s %s · %s", strings.ToUpper(product), version, ui.tr("Testing download sources…", "正在测速…", "Probando fuentes…", "ダウンロード元を測定中…")))
		results, best := testSources(ctx, client, sources, func(i int, source downloadSource) {
			fmt.Printf("  [%d/%d] %s\n", i+1, len(sources), source.name)
		})
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var options []string
		for i, source := range sources {
			result := results[i]
			stat := ui.tr("test failed", "测速失败", "prueba fallida", "測定失敗")
			if result.err == nil {
				stat = fmt.Sprintf("%d ms · %.2f MiB/s", result.latency.Milliseconds(), result.rate/(1<<20))
			}
			if i == best {
				stat += ui.tr(" · recommended", " · 推荐", " · recomendada", " · 推奨")
			}
			options = append(options, fmt.Sprintf("%s (%s) · %s", source.name, source.host, stat))
		}
		options = append(options, ui.tr("Test again", "重新测速", "Volver a probar", "再測定"), ui.tr("Cancel", "取消", "Cancelar", "中止"))
		title := fmt.Sprintf("%s %s · %s", strings.ToUpper(product), version, ui.tr("Choose a source to lock", "请选择下载源，本次安装锁定该源", "Elegir y fijar la fuente", "ダウンロード元を選択して固定"))
		choice, err := ui.menu(title, options)
		if err != nil || choice == len(sources)+1 {
			return "", errCancelled
		}
		if choice < len(sources) {
			return sources[choice].id, nil
		}
	}
}

func (ui installerUI) selectExtensions() (string, error) {
	title := ui.tr("Optional Pi extensions", "Pi 可选扩展", "Extensiones opcionales de Pi", "Pi のオプション拡張")
	labels := []string{ui.tr("Context meter", "上下文余量", "Medidor de contexto", "コンテキスト残量"), ui.tr("Prompt checklist (/prompt-checklist)", "提示词检查清单 (/prompt-checklist)", "Lista de comprobación (/prompt-checklist)", "プロンプトチェック (/prompt-checklist)")}
	if !ui.color {
		choice, err := ui.menu(title, []string{ui.tr("Skip extensions", "跳过扩展", "Omitir extensiones", "拡張なし"), labels[0], labels[1], ui.tr("Both extensions", "两个都装", "Ambas extensiones", "両方")})
		if err != nil {
			return "", err
		}
		return []string{"", "context-meter", "prompt-checklist", "context-meter,prompt-checklist"}[choice], nil
	}
	checked := make([]bool, len(labels))
	labels = append(labels, ui.tr("Continue", "继续", "Continuar", "続行"))
	if _, err := ui.keyMenu(title, labels, checked, nil); err != nil {
		return "", err
	}
	var selected []string
	for i, id := range []string{"context-meter", "prompt-checklist"} {
		if checked[i] {
			selected = append(selected, id)
		}
	}
	return strings.Join(selected, ","), nil
}
