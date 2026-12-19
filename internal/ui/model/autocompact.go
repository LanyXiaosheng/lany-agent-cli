package model

import (
	"fmt"

	"github.com/charmbracelet/crush/internal/compaction"
	"github.com/charmbracelet/crush/internal/config"
)

// autoSummarizeOptions returns the live auto-compaction settings. A missing
// config leaves the defaults (enabled, built-in reserve) in effect.
func autoSummarizeOptions(cfg *config.Config) (disabled bool, threshold int) {
	if cfg == nil || cfg.Options == nil {
		return false, 0
	}
	return cfg.Options.DisableAutoSummarize, cfg.Options.GetAutoSummarizeThreshold()
}

// contextTriggerTokensFor computes the automatic compaction trigger for a
// model. Zero means compaction is disabled or the window is unknown.
func contextTriggerTokensFor(contextWindow, maxOutputTokens int64, cfg *config.Config) (trigger int64, disabled bool, threshold int) {
	disabled, threshold = autoSummarizeOptions(cfg)
	if contextWindow <= 0 || disabled {
		return 0, disabled, threshold
	}
	return compaction.TriggerTokens(contextWindow, maxOutputTokens, threshold), disabled, threshold
}

// contextTriggerTokens returns the token count at which automatic compaction
// starts for the current model. Zero means compaction is disabled or the
// context window is unknown.
func (m *UI) contextTriggerTokens() int64 {
	model, ok := m.currentModel()
	if !ok {
		return 0
	}
	trigger, _, _ := contextTriggerTokensFor(model.CatwalkCfg.ContextWindow, int64(model.CatwalkCfg.DefaultMaxTokens), m.com.Config())
	return trigger
}

// autoCompactSummary describes the current automatic compaction policy.
func (m *UI) autoCompactSummary() string {
	disabled, threshold := autoSummarizeOptions(m.com.Config())
	if disabled {
		return "关闭"
	}
	if threshold > 0 {
		return "开启 · 上下文达到 " + itoa(threshold) + "% 时触发"
	}
	return "开启 · 默认余量触发"
}

// itoa formats a small positive integer without pulling fmt into callers that
// only need a percentage.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// contextSwitchWarning describes why switching to a model is risky for the
// current session context, so the UI can warn and offer one-click compaction.
type contextSwitchWarning struct {
	ModelName string
	Used      int64
	Window    int64
	Trigger   int64
}

// contextSwitchWarningFor reports whether used tokens are close to or over the
// target model's context window. When auto-compaction is enabled the trigger
// is the warning threshold; otherwise 80% of the window is used.
func contextSwitchWarningFor(used int64, modelName string, window, maxOutput int64, cfg *config.Config) (contextSwitchWarning, bool) {
	if used <= 0 || window <= 0 {
		return contextSwitchWarning{}, false
	}
	trigger, _, _ := contextTriggerTokensFor(window, maxOutput, cfg)
	limit := trigger
	if limit <= 0 {
		limit = window * 80 / 100
	}
	if used < limit {
		return contextSwitchWarning{}, false
	}
	return contextSwitchWarning{
		ModelName: modelName,
		Used:      used,
		Window:    window,
		Trigger:   trigger,
	}, true
}

// formatTokenCount renders a token count in a compact human-readable form.
func formatTokenCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}
