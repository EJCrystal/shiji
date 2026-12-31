package app

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"shiji/internal/ai"
	"shiji/ui"
)

func TestAISettingsMessages(t *testing.T) {
	u, tasks, _ := headlessApp(t)
	const configure = `{"action":"saveAI","config":{"enabled":true,"baseURL":"http://127.0.0.1/v1","model":"demo","apiKey":"test-key"}}`
	u.Message(ui.Widget, configure)
	if u.ai.settings.Enabled {
		t.Fatal("widget changed AI settings")
	}
	u.Message(ui.Main, configure)
	path := filepath.Join(filepath.Dir(tasks), "shiji", "ai.json")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("expected private AI configuration file", err)
	}
	var restarted aiParser
	restarted.load()
	want := map[string]any{"enabled": true, "baseURL": "http://127.0.0.1/v1", "model": "demo", "hasKey": true}
	if restarted.settings != u.ai.settings || restarted.settings.APIKey != "test-key" || !maps.Equal(restarted.public(), want) {
		t.Fatal("expected the key to persist privately and only its presence to reach the UI")
	}

	u.Message(ui.Main, `{"action":"saveAI","config":{"enabled":false,"baseURL":"http://127.0.0.1/v1","model":"other","apiKey":""}}`)
	u.Message(ui.Main, `{"action":"parseAI","id":"off","text":"喝水"}`)
	if u.ai.settings.Enabled || u.ai.settings.APIKey != "test-key" || u.ai.pending != nil {
		t.Fatal("disabling AI should retain the key and prevent parsing requests")
	}
	u.Message(ui.Main, `{"action":"saveAI","config":{"enabled":true,"baseURL":"http://127.0.0.1/v2","model":"demo"}}`)
	if !u.ai.settings.Enabled || u.ai.settings.APIKey != "" {
		t.Fatal("the original key followed a changed endpoint")
	}
	u.Message(ui.Main, configure)
	u.Message(ui.Main, `{"action":"saveAI","config":{"enabled":true,"baseURL":"http://127.0.0.1/v1","model":"demo","clearKey":true}}`)
	var cleared aiParser
	cleared.load()
	if !cleared.settings.Enabled || cleared.settings.APIKey != "" {
		t.Fatal("explicit key removal did not persist")
	}
}

func TestAISettingsFailedWrite(t *testing.T) {
	u, _, _ := headlessApp(t)
	s := aiSettings{Enabled: true, Config: ai.Config{BaseURL: "http://127.0.0.1/v1", Model: "demo"}}
	if err := u.ai.save(s, false); err != nil {
		t.Fatal(err)
	}
	// A file in place of the configuration directory also fails when run as root.
	path, err := aiSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", path)
	if err := u.ai.save(aiSettings{}, false); err == nil || u.ai.settings != s {
		t.Fatal("a failed save must leave the active configuration intact")
	}
}

func TestAIOnlyCurrentDraft(t *testing.T) {
	u, _, _ := headlessApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"title\":\"喝水\",\"due\":null,\"seconds\":60,\"repeat\":\"none\"}"}}]}`)
	}))
	defer server.Close()
	defer u.ai.cancel()
	u.ai.settings = aiSettings{Enabled: true, Config: ai.Config{BaseURL: server.URL, Model: "demo"}}

	// A superseded reply can already be queued by the time the UI sends the next draft.
	old := make(chan aiReply, 1)
	old <- aiReply{ID: "old"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.ai.pending, u.ai.stop = old, cancel
	u.Message(ui.Main, `{"action":"parseAI","id":"new","text":"一分钟后喝水"}`)
	select {
	case reply := <-u.ai.pending:
		if ctx.Err() == nil || reply.ID != "new" || reply.Result == nil || reply.Result.Seconds != 60 {
			t.Fatal("expected only the new draft to be delivered", reply)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("AI reply timed out")
	}
	u.Message(ui.Main, `{"action":"cancelAI"}`)
	if u.ai.pending != nil {
		t.Fatal("cancelled draft is still pending")
	}
}
