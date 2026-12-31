// Package update checks official GitHub releases and installs verified Linux packages.
package update

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	Repository   = "EJCrystal/shiji"
	systemPath   = "/usr/bin/shiji"
	debName      = "shiji-linux-amd64.deb"
	portableName = "shiji-linux-amd64.tar.gz"
)

type Result struct {
	Busy       bool   `json:"busy"`
	Message    string `json:"message"`
	Tag        string `json:"tag,omitempty"`
	CanInstall bool   `json:"canInstall"`
	Restart    bool   `json:"restart"`
	file       asset
}

func Check(current, executable string) Result {
	var name string
	if runtime.GOARCH == "amd64" && executable != "" {
		name = portableName
		if executable == systemPath {
			name = debName
		}
	}
	return latestRelease("https://api.github.com/repos/"+Repository+"/releases/latest", current, name)
}

func latestRelease(endpoint, current, assetName string) Result {
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return Result{Message: "无法连接 GitHub，请检查网络后重试"}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Result{Message: "GitHub 请求受限，请稍后重试"}
	default:
		return Result{Message: "无法获取版本信息，请稍后重试"}
	}
	var release struct {
		Assets     []asset
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	invalid := Result{Message: "版本信息无效，请稍后重试"}
	if err != nil || json.Unmarshal(data, &release) != nil || release.Draft || release.Prerelease {
		return invalid
	}
	version, tagged := strings.CutPrefix(release.Tag, "v")
	latest := versionParts(version)
	if !tagged || latest == nil {
		return invalid
	}
	// Local packages append build metadata (e.g. 1.0.0+local5).
	base, _, _ := strings.Cut(current, "+")
	installed := versionParts(base)
	if installed == nil || slices.Compare(installed, latest) > 0 {
		return Result{Message: "最新正式版为 " + release.Tag}
	}
	if slices.Equal(installed, latest) {
		return Result{Message: "已是最新版本"}
	}
	result := Result{Tag: release.Tag, Message: "发现新版本 " + release.Tag}
	for _, file := range release.Assets {
		if file.Name == assetName && file.valid() {
			result.file = file
			result.CanInstall = true
			break
		}
	}
	return result
}

// Only accept the three numeric components used by the release workflow.
func versionParts(version string) []uint64 {
	parts := strings.SplitN(version, ".", 4)
	if len(parts) != 3 {
		return nil
	}
	numbers := make([]uint64, len(parts))
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		numbers[i] = n
	}
	return numbers
}
