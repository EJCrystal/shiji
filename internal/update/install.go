package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type asset struct {
	Name   string
	Size   int64
	Digest string
}

func (a asset) valid() bool {
	digest, ok := strings.CutPrefix(a.Digest, "sha256:")
	decoded, err := hex.DecodeString(digest)
	return ok && err == nil && len(decoded) == sha256.Size && a.Size > 0 && a.Size <= 32<<20
}

func (a asset) download(url string) ([]byte, error) {
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, errors.New("下载失败，请检查网络后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("无法下载更新包，请稍后重试")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, a.Size+1))
	if err != nil || int64(len(data)) != a.Size || fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != a.Digest {
		return nil, errors.New("更新包校验失败，请重新检查更新")
	}
	return data, nil
}

func (r Result) Install(executable string, progress func(string)) Result {
	if !r.CanInstall || r.Tag == "" {
		return r
	}
	url := "https://github.com/" + Repository + "/releases/download/" + r.Tag + "/" + r.file.Name
	data, err := r.file.download(url)
	if err != nil {
		r.Message = err.Error()
		return r
	}
	// Another process may already have replaced the executable since startup.
	running, err := os.Stat("/proc/self/exe")
	target, statErr := os.Stat(executable)
	if err != nil || statErr != nil || !os.SameFile(running, target) {
		return Result{Message: "程序文件已变更，请重新启动时记"}
	}
	version := strings.TrimPrefix(r.Tag, "v")
	if executable == systemPath {
		progress("请在系统窗口授权安装 " + r.Tag)
		err = installDeb(data, version)
	} else {
		progress("正在更新至 " + r.Tag)
		err = installPortable(data, executable, version, target.Mode().Perm())
	}
	if err != nil {
		r.Message = err.Error()
		return r
	}
	return Result{Restart: true, Message: "已安装 " + r.Tag + "，重启后生效"}
}

func installDeb(data []byte, version string) error {
	dir, err := os.MkdirTemp("/tmp", "shiji-update-*")
	if err != nil {
		return errors.New("无法创建临时目录")
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, debName)
	if os.WriteFile(path, data, 0600) != nil {
		return errors.New("无法保存更新包，请检查磁盘空间")
	}
	fields, err := exec.Command("/usr/bin/dpkg-deb", "-f", path, "Package", "Version", "Architecture").Output()
	want := fmt.Sprintf("Package: shiji\nVersion: %s\nArchitecture: amd64\n", version)
	if err != nil || string(fields) != want {
		return errors.New("安装包与目标版本不符")
	}
	cmd := exec.Command("/usr/bin/pkexec", "--disable-internal-agent", "/usr/bin/apt-get",
		"--assume-yes", "--no-remove", "--only-upgrade", "install", path)
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 126 {
			return errors.New("已取消系统授权，可重新更新")
		}
		return errors.New("安装失败，请重试或从发布页手动安装")
	}
	if !matchesVersion(systemPath, version) {
		return errors.New("未检测到目标版本，请检查系统安装状态")
	}
	return nil
}

func matchesVersion(path, version string) bool {
	output, err := exec.Command(path, "--version").Output()
	return err == nil && strings.TrimSpace(string(output)) == "时记 "+version
}

// Extract only the program to a sibling file so rename is atomic even if /tmp
// lives on another filesystem. The running process keeps its original inode.
func installPortable(data []byte, executable, version string, mode os.FileMode) error {
	invalid := errors.New("免安装包与目标版本不符")
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return invalid
	}
	defer gz.Close()
	archive := tar.NewReader(gz)
	header, err := archive.Next()
	if err != nil || header.Name != "shiji/shiji" || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 64<<20 {
		return invalid
	}
	writeErr := errors.New("无法更新程序，请检查目录权限和磁盘空间")
	f, err := os.CreateTemp(filepath.Dir(executable), ".shiji-update-*")
	if err != nil {
		return writeErr
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, archive)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return writeErr
	}
	if !matchesVersion(f.Name(), version) {
		return invalid
	}
	if os.Rename(f.Name(), executable) != nil {
		return writeErr
	}
	return nil
}
