package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func desktopValue(value string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(value)
}

// Desktop readers decode the key file first, then interpret Exec quoting
// and percent field codes. Escape these layers in reverse order.
func desktopExec(path string) string {
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`", "%", "%%").Replace(path)
	return `"` + desktopValue(quoted) + `"`
}

func writeDesktop(path, entry string) error {
	if !utf8.ValidString(entry) || strings.ContainsRune(entry, 0) {
		return errors.New("桌面快捷方式的路径无效")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".shiji-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(entry)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func autostartFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "shiji.desktop"), nil
}

func setAutostart(enabled bool) error {
	path, err := autostartFile()
	if err != nil {
		return err
	}
	if !enabled {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeDesktop(path, fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=时记
Exec=%s --background
Terminal=false
X-GNOME-Autostart-enabled=true
`, desktopExec(exe)))
}

func autostartEnabled() bool {
	path, err := autostartFile()
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	// Respect a user disabling the entry from GNOME's startup settings.
	section, hasExec := false, false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line == "[Desktop Entry]"
		}
		if !section {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		switch strings.TrimSpace(key) {
		case "Hidden":
			if strings.TrimSpace(value) == "true" {
				return false
			}
		case "X-GNOME-Autostart-enabled":
			if strings.TrimSpace(value) == "false" {
				return false
			}
		case "Exec":
			hasExec = strings.TrimSpace(value) != ""
		}
	}
	return hasExec
}

func installLauncher(iconPath string) error {
	dir := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".local", "share")
	}
	if iconPath == "" {
		return errors.New("未指定时记图标")
	}
	icon, err := filepath.Abs(iconPath)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeDesktop(filepath.Join(dir, "applications", "shiji.desktop"), fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=时记
Comment=待办清单与倒计时提醒
Exec=%[1]s
Icon=%[2]s
Terminal=false
Categories=Utility;
StartupWMClass=shiji
Actions=Add;

[Desktop Action Add]
Name=新建待办
Exec=%[1]s --add
`, desktopExec(exe), desktopValue(icon)))
}
