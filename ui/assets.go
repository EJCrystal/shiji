// Package ui assembles the self-contained WebKit pages for the desktop windows.
package ui

import (
	"embed"
	"encoding/base64"
	"fmt"
	"strings"

	"shiji/internal/workcalendar"
)

// These IDs are shared with the GTK bridge and the page's kind constant.
const (
	Main = iota
	Widget
	Reminder
	WindowCount
)

//go:embed scripts/*.js styles/*.css land.svg icon.png
var assets embed.FS

// In each page, app.js binds events and signals readiness after the views load.
var pages = [WindowCount]struct {
	styles, scripts []string
}{
	Main: {
		styles:  []string{"base", "list", "main", "editor"},
		scripts: []string{"icons", "tasks", "list", "quick", "ai", "editor", "dialogs", "main", "app"},
	},
	Widget: {
		styles:  []string{"base", "list", "widget"},
		scripts: []string{"icons", "tasks", "list", "widget", "app"},
	},
	Reminder: {
		styles:  []string{"base", "reminder"},
		scripts: []string{"icons", "tasks", "reminder", "app"},
	},
}

func asset(name string) []byte {
	data, err := assets.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return data
}

// Icon returns the PNG used by GTK and the desktop launcher.
func Icon() []byte { return asset("icon.png") }

func join(dir, ext string, names []string) string {
	var b strings.Builder
	for _, name := range names {
		b.Write(asset(dir + "/" + name + ext))
		b.WriteByte('\n')
	}
	return b.String()
}

// HTML builds a page for Main, Widget or Reminder with no external resources.
func HTML(window int) string {
	page := pages[window]
	css := join("styles", ".css", page.styles)
	if window != Reminder {
		css = strings.ReplaceAll(css, "LANDSCAPE", "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(asset("land.svg")))
		css = strings.ReplaceAll(css, "APPICON", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(Icon()))
	}
	scripts := join("scripts", ".js", page.scripts)
	if window == Main {
		scripts = "const workCalendar = " + workcalendar.JSON() + ";\n" + scripts
	}
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
    <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; form-action 'none'; base-uri 'none'">
    <meta name="viewport" content="width=device-width, initial-scale=1"><title>时记</title><style>%s</style></head>
    <body class="w%d"><div id="root"></div><div id="popup"></div><div id="layer"></div><div id="toast" role="status"></div>
    <script>const kind=%d;
%s
</script></body></html>`, css, window, window, scripts)
}
