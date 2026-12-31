package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func desktopEnv(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	config := filepath.Join(root, "配置")
	data := filepath.Join(root, "user data")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	return filepath.Join(config, "autostart", "shiji.desktop"), filepath.Join(data, "applications", "shiji.desktop")
}

func checkDesktop(t *testing.T, path string, want ...string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range want {
		if !strings.Contains("\n"+string(b), "\n"+line+"\n") {
			t.Fatalf("missing %q in %s", line, b)
		}
	}
	if validator, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(validator, path).CombinedOutput(); err != nil {
			t.Fatalf("invalid desktop entry: %v, %s", err, out)
		}
	}
	return string(b)
}

func TestAutostart(t *testing.T) {
	path, _ := desktopEnv(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if autostartEnabled() {
		t.Fatal("enabled by default")
	}
	if err := setAutostart(true); err != nil {
		t.Fatal(err)
	}
	if !autostartEnabled() {
		t.Fatal("not enabled")
	}
	entry := checkDesktop(t, path, "X-GNOME-Autostart-enabled=true", "Exec="+desktopExec(exe)+" --background")
	for _, disabled := range []string{entry + "Hidden=true\n", strings.Replace(entry, "enabled=true", "enabled=false", 1)} {
		if err := os.WriteFile(path, []byte(disabled), 0600); err != nil {
			t.Fatal(err)
		}
		if autostartEnabled() {
			t.Fatal("ignored external disable")
		}
	}
	for _, state := range []bool{true, false, false} {
		if err := setAutostart(state); err != nil {
			t.Fatal(err)
		}
		if autostartEnabled() != state {
			t.Fatalf("expected enabled=%t", state)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("autostart file remains (%v)", err)
	}
}

func TestLauncher(t *testing.T) {
	_, path := desktopEnv(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(os.Getenv("HOME"), "图 标%\\.png")
	if err := installLauncher(icon); err != nil {
		t.Fatal(err)
	}
	checkDesktop(t, path, "StartupWMClass=shiji", "Exec="+desktopExec(exe),
		"Actions=Add;", "[Desktop Action Add]", "Exec="+desktopExec(exe)+" --add",
		"Icon="+os.Getenv("HOME")+"/图 标%\\\\.png")
	if autostartEnabled() {
		t.Fatal("launcher enabled autostart")
	}
	t.Setenv("XDG_DATA_HOME", "")
	if err := installLauncher("icon.png"); err != nil {
		t.Fatal(err)
	}
	absolute, err := filepath.Abs("icon.png")
	if err != nil {
		t.Fatal(err)
	}
	checkDesktop(t, filepath.Join(os.Getenv("HOME"), ".local/share/applications/shiji.desktop"),
		"Icon="+desktopValue(absolute))
}

func TestDesktopEscaping(t *testing.T) {
	input := "/dir with space/时记%f \\\"$`\n\r\t"
	want := `"/dir with space/时记%%f \\\\\\"\\$` + "\\\\`" + `\n\r\t"`
	if got := desktopExec(input); got != want {
		t.Fatalf("escaped %q, expected %q", got, want)
	}
}
