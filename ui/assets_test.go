package ui_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"strings"
	"testing"

	"shiji/ui"
)

func TestWindowAssets(t *testing.T) {
	if _, err := png.DecodeConfig(bytes.NewReader(ui.Icon())); err != nil {
		t.Fatal("invalid desktop icon", err)
	}
	for window := range ui.WindowCount {
		page := ui.HTML(window)
		for marker, want := range map[string]bool{
			fmt.Sprintf(`<body class="w%d">`, window): true,
			fmt.Sprintf("const kind=%d;", window):     true,
			"default-src 'none'":                      true,
			"window.receive =":                        true,
			"post('ready')":                           true,
			"LANDSCAPE":                               false,
			"APPICON":                                 false,
			"data:image/png;base64," + base64.StdEncoding.EncodeToString(ui.Icon()): window != ui.Reminder,
			"data:image/svg+xml;base64,": window != ui.Reminder,
			"function row(":              window != ui.Reminder,
			"globalThis.parseQuick =":    window == ui.Main,
			"window.openEditor =":        window == ui.Main,
			".modal.editor":              window == ui.Main,
			"function mainShell(":        window == ui.Main,
			"function renderWidget(":     window == ui.Widget,
			".widget-list":               window == ui.Widget,
			"function renderReminder(":   window == ui.Reminder,
			".snoozes":                   window == ui.Reminder,
		} {
			if strings.Contains(page, marker) != want {
				t.Errorf("window %d: expected %.60q present=%v", window, marker, want)
			}
		}
	}
}
