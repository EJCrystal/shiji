package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shiji/internal/ai"
	"shiji/internal/atomicfile"
	"shiji/ui"
)

type aiSettings struct {
	ai.Config
	Enabled bool `json:"enabled"`
}

type aiReply struct {
	ID     string     `json:"id"`
	Result *ai.Result `json:"result,omitempty"`
	Error  string     `json:"error,omitempty"`
}

type aiParser struct {
	settings    aiSettings
	loadWarning string
	pending     <-chan aiReply
	stop        context.CancelFunc
}

// Keep the provider key out of task backups and the settings broadcast to all windows.
func aiSettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "shiji", "ai.json"), nil
}

func (p *aiParser) load() {
	path, err := aiSettingsPath()
	if err != nil {
		p.loadWarning = "无法定位 AI 设置，已使用本地规则"
		return
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var settings aiSettings
	if err != nil || json.Unmarshal(data, &settings) != nil || (settings.Enabled && settings.Validate() != nil) {
		p.loadWarning = "AI 设置读取失败，已使用本地规则，请重新配置"
		return
	}
	p.settings = settings
}

func (p *aiParser) public() map[string]any {
	s := p.settings
	return map[string]any{"enabled": s.Enabled, "baseURL": s.BaseURL, "model": s.Model, "hasKey": s.APIKey != ""}
}

func (p *aiParser) save(s aiSettings, clearKey bool) error {
	s.BaseURL = strings.TrimSpace(s.BaseURL)
	s.Model = strings.TrimSpace(s.Model)
	s.APIKey = strings.TrimSpace(s.APIKey)
	if clearKey {
		s.APIKey = ""
	} else if s.APIKey == "" && s.BaseURL == p.settings.BaseURL {
		s.APIKey = p.settings.APIKey
	}
	if s.Enabled || s.Config != (ai.Config{}) {
		if err := s.Validate(); err != nil {
			return err
		}
	}
	path, err := aiSettingsPath()
	if err != nil {
		return errors.New("无法定位 AI 设置目录")
	}
	data, err := json.Marshal(s)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0700) != nil || atomicfile.Write(path, data) != nil {
		return errors.New("无法保存 AI 设置，请检查配置目录的写入权限")
	}
	p.cancel()
	p.settings = s
	p.loadWarning = ""
	return nil
}

func (p *aiParser) cancel() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
		p.pending = nil
	}
}

func (p *aiParser) parse(id, text string, now time.Time) {
	p.cancel()
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	// Each draft owns one buffered reply. A superseded worker can always exit,
	// even when the GTK thread is already waiting on a different channel.
	out := make(chan aiReply, 1)
	p.pending, p.stop = out, stop
	s := p.settings
	go func() {
		defer stop()
		reply := aiReply{ID: id}
		result, err := s.Parse(ctx, text, now)
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			reply.Error = "AI 解析超时"
		case err != nil:
			reply.Error = err.Error()
		case result.Due != nil || result.Days != 0 || result.Seconds != 0:
			reply.Result = &result
		}
		out <- reply
	}()
}

func (u *app) handleAI(m message) {
	switch m.Action {
	case "saveAI":
		if err := u.ai.save(m.Config.aiSettings, m.Config.ClearKey); err != nil {
			u.send(ui.Main, map[string]string{"aiConfigError": err.Error()})
			return
		}
		u.send(ui.Main, map[string]any{"aiConfig": u.ai.public()})
	case "parseAI":
		if u.ai.settings.Enabled {
			u.ai.parse(m.ID, m.Text, u.now())
		} else {
			u.send(ui.Main, map[string]any{"aiReply": aiReply{ID: m.ID}})
		}
	case "cancelAI":
		u.ai.cancel()
	}
}
