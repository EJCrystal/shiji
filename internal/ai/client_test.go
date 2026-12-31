package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseExpiry(t *testing.T) {
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	const proxy = "proxy.example:8080:sample:example-pass"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != "POST" || req.URL.Path != "/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("unexpected Chat Completions request")
		}
		var body struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if json.NewDecoder(req.Body).Decode(&body) != nil || body.Model != "test-model" || len(body.Messages) != 2 {
			t.Error("bad request body")
			return
		}
		system, user := body.Messages[0], body.Messages[1]
		if system.Role != "system" || !strings.Contains(system.Content, now.Format(time.RFC3339)) ||
			user.Role != "user" || user.Content != "[PRIVATE_1] 还剩14天到期，提前5h提醒我" {
			t.Error("missing local time or unmasked draft")
		}
		const result = `{"title":"[PRIVATE_1] 到期前5小时","due":null,"days":13,"seconds":-18000,"repeat":"none"}`
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, result)
	}))
	defer server.Close()
	c := Config{BaseURL: server.URL, Model: "test-model", APIKey: "test-key"}
	got, err := c.Parse(context.Background(), proxy+" 还剩14天到期，提前5h提醒我", now)
	want := Result{Title: proxy + " 到期前5小时", Repeat: "none", Days: 13, Seconds: -18000}
	if err != nil || got != want {
		t.Fatal(got, err)
	}
}

func TestDraftMasking(t *testing.T) {
	const times = " 明天 10:30:15 续费，2027-01-13T09:30:00 到期"
	for _, proxy := range []string{"proxy.example:8080:sample", "proxy.example:8080:sample:", "127.0.0.1:8080:sample:pass"} {
		if got := sensitive.ReplaceAllString(proxy+times, "[PRIVATE_1]"); got != "[PRIVATE_1]"+times {
			t.Error("expected only the proxy to be masked")
		}
	}
}

func TestDecodeSchedule(t *testing.T) {
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	content := `{"title":"例会","due":"2027-01-01T09:30:00","repeat":"weekly"}`
	got, err := decode("```json\n"+content+"\n```", now, nil)
	want := time.Date(2027, 1, 1, 9, 30, 0, 0, now.Location())
	if err != nil || got.Due == nil || *got.Due != want.UnixMilli() || got.Repeat != "weekly" {
		t.Fatal(got, err)
	}
	got, err = decode(`{"title":"周报","due":"2027-01-01T09:30:00","repeat":"weekly","skipHolidays":true}`, now, nil)
	if err != nil || !got.SkipHolidays || got.Repeat != "weekly" {
		t.Fatal(got, err)
	}
	got, err = decode(`{"title":"休息","seconds":2700,"repeat":"interval","intervalMinutes":45}`, now, nil)
	if err != nil || got.Seconds != 2700 || got.IntervalMinutes != 45 || got.Repeat != "interval" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{
		`{}`, `{"title":"[PRIVATE_1]","repeat":"none"}`,
		`{"title":"x","due":"2027-02-29T09:00:00","repeat":"none"}`,
		`{"title":"x","due":"2026-01-01T00:00:00","repeat":"none"}`,
		`{"title":"x","due":"2027-01-01T09:00:00","days":1,"repeat":"none"}`,
		`{"title":"x","days":1,"seconds":-90000,"repeat":"none"}`,
		`{"title":"x","days":10000000,"repeat":"none"}`,
		`{"title":"x","days":10,"repeat":"monthly"}`,
		`{"title":"x","repeat":"hourly"}`,
		`{"title":"x","seconds":60,"repeat":"interval","intervalMinutes":0}`,
	} {
		if _, err := decode(bad, now, nil); err == nil {
			t.Error("accepted malformed schedule", bad)
		}
	}
	if _, err := decode(content, now, map[string]string{"[PRIVATE_1]": "example"}); err == nil {
		t.Error("accepted a title missing the masked text")
	}
}

func TestLocalEndpointAndFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials")
		}
		switch req.URL.Path {
		case "/custom/chat/completions":
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, `{"title":"改写","due":null,"repeat":"none"}`)
		case "/redirect/chat/completions":
			http.Redirect(w, req, "/custom/chat/completions", http.StatusTemporaryRedirect)
		case "/cancel/chat/completions":
			cancel()
		default:
			t.Error("unexpected request", req.URL.Path)
		}
	}))
	defer server.Close()
	c := Config{BaseURL: server.URL + "/custom/chat/completions/", Model: "local"}
	got, err := c.Parse(ctx, "普通待办", time.Now())
	if err != nil || got.Title != "普通待办" || got.Due != nil {
		t.Fatal(got, err)
	}
	c.BaseURL = server.URL + "/redirect"
	if _, err := c.Parse(ctx, "普通待办", time.Now()); err == nil {
		t.Error("followed a redirect")
	}
	c.BaseURL = server.URL + "/cancel"
	if _, err := c.Parse(ctx, "普通待办", time.Now()); !errors.Is(err, context.Canceled) {
		t.Error("unexpected cancellation result", err)
	}
}
