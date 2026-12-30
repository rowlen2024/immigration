package ai

import (
	"testing"

	"mygo-immigration/backend/internal/model"
)

func TestConnectionIdentity(t *testing.T) {
	base := model.AISettings{Enabled: true, Provider: "openai", Protocol: "responses", BaseURL: "https://example.org", Model: "model", TokenCipher: []byte{1}}
	for name, change := range map[string]func(*model.AISettings){
		"enabled":  func(m *model.AISettings) { m.Enabled = false },
		"provider": func(m *model.AISettings) { m.Provider = "sub2api" },
		"protocol": func(m *model.AISettings) { m.Protocol = "chat" },
		"base":     func(m *model.AISettings) { m.BaseURL += "/v1" },
		"model":    func(m *model.AISettings) { m.Model = "other" },
		"proxy":    func(m *model.AISettings) { m.UseProxy = true },
		"token":    func(m *model.AISettings) { m.TokenCipher = []byte{2} },
	} {
		changed := base
		change(&changed)
		if SameConnection(base, changed) {
			t.Errorf("连接身份遗漏 %s", name)
		}
	}
	limits := base
	limits.MaxConcurrent, limits.PerMinute, limits.PerDay, limits.TimeoutSeconds = 2, 10, 30, 90
	if !SameConnection(base, limits) || !SameConnection(model.AISettings{}, model.AISettings{TokenCipher: []byte{}}) {
		t.Fatal("额度、超时及空凭据的表示方式不应改变连接身份")
	}
}
