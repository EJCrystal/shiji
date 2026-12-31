package update

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReleaseDownload(t *testing.T) {
	const payload = "package contents"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			fmt.Fprintf(w, `{"tag_name":"v1.2.0","assets":[
				{"name":%q,"size":%d,"digest":%q},
				{"name":%q,"size":%d,"digest":""}
			]}`, debName, len(payload), digest, portableName, len(payload))
		case "/valid":
			io.WriteString(w, payload)
		case "/modified":
			io.WriteString(w, "X"+payload[1:])
		case "/oversized":
			io.WriteString(w, payload+"X")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	if latestRelease(server.URL+"/release", "1.1.0", portableName).CanInstall {
		t.Fatal("offered installation without a checksum")
	}
	deb := latestRelease(server.URL+"/release", "1.1.0", debName)
	if !deb.CanInstall || deb.file.Name != debName {
		t.Fatal("missing deb update")
	}
	if data, err := deb.file.download(server.URL + "/valid"); err != nil || string(data) != payload {
		t.Fatalf("verified package rejected: %v", err)
	}
	for _, path := range []string{"/modified", "/oversized", "/missing"} {
		if data, err := deb.file.download(server.URL + path); err == nil || data != nil {
			t.Errorf("accepted invalid download %s", path)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	for _, tc := range []struct {
		current string
		body    string
		want    Result
	}{
		{"1.9.8+local5", `{"tag_name":"v1.10.0"}`, Result{Tag: "v1.10.0", Message: "发现新版本 v1.10.0"}},
		{"1.2.0", `{"tag_name":"v1.2.1"}`, Result{Tag: "v1.2.1", Message: "发现新版本 v1.2.1"}},
		{"1.2.0", `{"tag_name":"v1.2.0"}`, Result{Message: "已是最新版本"}},
		{"2.0.0", `{"tag_name":"v1.9.9"}`, Result{Message: "最新正式版为 v1.9.9"}},
		{"dev", `{"tag_name":"v1.2.0"}`, Result{Message: "最新正式版为 v1.2.0"}},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, tc.body)
		}))
		got := latestRelease(server.URL, tc.current, debName)
		server.Close()
		if got != tc.want {
			t.Errorf("%s vs %s: got %+v, want %+v", tc.current, tc.body, got, tc.want)
		}
	}
}

func TestRejectInvalidRelease(t *testing.T) {
	for _, body := range []string{
		`{"tag_name":"v2.0.0","draft":true}`,
		`{"tag_name":"v2.0.0","prerelease":true}`,
		`{"tag_name":"v2.0.0-rc1"}`,
		`{"tag_name":"v2.0.0/extra"}`,
		`{"tag_name":"v2.0"}`,
		`{"tag_name":"v2.0.0"}` + "broken",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, body)
		}))
		got := latestRelease(server.URL, "1.0.0", debName)
		server.Close()
		if got.Tag != "" || got.Message != "版本信息无效，请稍后重试" {
			t.Errorf("unexpected result for %s: %+v", body, got)
		}
	}
}
