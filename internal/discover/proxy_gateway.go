package discover

import (
	"context"
	"strings"
	"sync"

	"charm.land/catwalk/v3/pkg/catwalk"
	"charm.land/catwalk/v3/pkg/embedded"
)

const (
	// ProviderTypeMagpie is the custom provider type for Magpie local AI gateway
	// (https://github.com/yetone/magpie, default http://127.0.0.1:3425).
	ProviderTypeMagpie = "magpie"
	// ProviderTypeCCSwitch is the custom provider type for CC-Switch local proxy
	// (default http://127.0.0.1:15721).
	ProviderTypeCCSwitch = "ccswitch"
	// ProviderTypeCCSwitchAlias is the hyphenated alias for CC-Switch.
	ProviderTypeCCSwitchAlias = "cc-switch"
)

func init() {
	e := &proxyGatewayEnricher{}
	RegisterEnricher(ProviderTypeMagpie, e)
	RegisterEnricher(ProviderTypeCCSwitch, e)
	RegisterEnricher(ProviderTypeCCSwitchAlias, e)
}

// IsProxyGatewayType reports whether providerType is a local multi-model
// routing gateway (Magpie or CC-Switch).
func IsProxyGatewayType(providerType string) bool {
	switch strings.ToLower(strings.TrimSpace(providerType)) {
	case ProviderTypeMagpie, ProviderTypeCCSwitch, ProviderTypeCCSwitchAlias:
		return true
	default:
		return false
	}
}

// proxyGatewayEnricher populates context windows, max output tokens, vision,
// reasoning capabilities, and pricing for models discovered from local AI
// gateways like Magpie and CC-Switch. It matches discovered IDs against
// Catwalk's embedded catalog first (handling provider prefixes such as
// "anthropic/" or "openai/") and falls back to accurate family heuristics so
// proxied models always have full capabilities in Lany.
type proxyGatewayEnricher struct{}

var embeddedModelIndex = sync.OnceValue(func() map[string]catwalk.Model {
	idx := make(map[string]catwalk.Model, 256)
	for _, p := range embedded.GetAll() {
		for _, m := range p.Models {
			key := strings.ToLower(m.ID)
			if _, exists := idx[key]; !exists {
				idx[key] = m
			}
			// Also index without provider prefix (e.g. "anthropic/claude-sonnet-4-5" -> "claude-sonnet-4-5").
			if _, bare, ok := strings.Cut(key, "/"); ok && bare != "" {
				if _, exists := idx[bare]; !exists {
					idx[bare] = m
				}
			}
		}
	}
	return idx
})

func (e *proxyGatewayEnricher) EnrichModels(_ context.Context, _ Config, _ Resolver, models []catwalk.Model) ([]catwalk.Model, error) {
	catalog := embeddedModelIndex()
	for i := range models {
		enrichProxiedModel(&models[i], catalog)
	}
	return models, nil
}

func enrichProxiedModel(m *catwalk.Model, catalog map[string]catwalk.Model) {
	if ref, ok := lookupCatalogModel(m.ID, catalog); ok {
		if m.Name == "" || m.Name == m.ID {
			if ref.Name != "" {
				m.Name = ref.Name
			}
		}
		if m.ContextWindow == 0 {
			m.ContextWindow = ref.ContextWindow
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = ref.DefaultMaxTokens
		}
		if !m.Capabilities.Vision {
			m.Capabilities.Vision = ref.Capabilities.Vision
		}
		if !m.CanReason() && ref.CanReason() {
			m.Reasoning = ref.Reasoning
		}
		if m.Pricing.Input == 0 && m.Pricing.Output == 0 {
			m.Pricing = ref.Pricing
		}
	}

	applyModelFamilyHeuristics(m)
}

func lookupCatalogModel(id string, catalog map[string]catwalk.Model) (catwalk.Model, bool) {
	lower := strings.ToLower(strings.TrimSpace(id))
	if m, ok := catalog[lower]; ok {
		return m, true
	}
	// Strip provider/group prefix (e.g. "anthropic/claude-opus-4-6", "magpie/gpt-5").
	if _, bare, ok := strings.Cut(lower, "/"); ok && bare != "" {
		if m, ok := catalog[bare]; ok {
			return m, true
		}
		lower = bare
	}
	// Try matching with dots/hyphens normalized (e.g. claude-4.5-sonnet vs claude-4-5-sonnet).
	alt := strings.ReplaceAll(lower, ".", "-")
	if m, ok := catalog[alt]; ok {
		return m, true
	}
	return catwalk.Model{}, false
}

func applyModelFamilyHeuristics(m *catwalk.Model) {
	lower := strings.ToLower(m.ID)
	if _, bare, ok := strings.Cut(lower, "/"); ok && bare != "" {
		lower = bare
	}

	switch {
	case strings.Contains(lower, "claude"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 200_000
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 16_384
		}
		m.Capabilities.Vision = true
		if !m.CanReason() && (strings.Contains(lower, "3-7") || strings.Contains(lower, "3.7") ||
			strings.Contains(lower, "4") || strings.Contains(lower, "sonnet") || strings.Contains(lower, "opus")) {
			m.Reasoning = catwalk.Reasoning{Thinking: catwalk.ThinkingToggleable}
		}

	case strings.Contains(lower, "gemini"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 1_000_000
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 16_384
		}
		m.Capabilities.Vision = true
		if !m.CanReason() && (strings.Contains(lower, "2.5") || strings.Contains(lower, "3") || strings.Contains(lower, "thinking") || strings.Contains(lower, "pro")) {
			m.Reasoning = catwalk.Reasoning{
				Thinking:           catwalk.ThinkingToggleable,
				EffortLevels:       catwalk.NewEffortLevels("low", "medium", "high"),
				DefaultEffortLevel: "medium",
			}
		}

	case strings.Contains(lower, "gpt-5") || strings.Contains(lower, "codex"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 400_000
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 32_768
		}
		m.Capabilities.Vision = true
		if !m.CanReason() {
			m.Reasoning = catwalk.Reasoning{
				Thinking:           catwalk.ThinkingToggleable,
				EffortLevels:       catwalk.NewEffortLevels("low", "medium", "high"),
				DefaultEffortLevel: "medium",
			}
		}

	case strings.HasPrefix(lower, "o1") || strings.HasPrefix(lower, "o3") || strings.HasPrefix(lower, "o4"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 200_000
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 32_768
		}
		m.Capabilities.Vision = true
		if !m.CanReason() {
			m.Reasoning = catwalk.Reasoning{
				Thinking:           catwalk.ThinkingToggleable,
				EffortLevels:       catwalk.NewEffortLevels("low", "medium", "high"),
				DefaultEffortLevel: "medium",
			}
		}

	case strings.Contains(lower, "gpt-4"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 128_000
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 16_384
		}
		m.Capabilities.Vision = true

	case strings.Contains(lower, "kimi") || strings.Contains(lower, "glm") ||
		strings.Contains(lower, "deepseek") || strings.Contains(lower, "qwen") ||
		strings.Contains(lower, "minimax"):
		if m.ContextWindow == 0 {
			m.ContextWindow = 128_000
			if strings.Contains(lower, "kimi-k2") || strings.Contains(lower, "glm-4.7") || strings.Contains(lower, "glm-5") || strings.Contains(lower, "minimax-m2") {
				m.ContextWindow = 200_000
			}
		}
		if m.DefaultMaxTokens == 0 {
			m.DefaultMaxTokens = 16_384
		}
		if !m.CanReason() && (strings.Contains(lower, "r1") || strings.Contains(lower, "reasoner") ||
			strings.Contains(lower, "thinking") || strings.Contains(lower, "k2") || strings.Contains(lower, "glm-4.7") || strings.Contains(lower, "glm-5")) {
			m.Reasoning = catwalk.Reasoning{Thinking: catwalk.ThinkingToggleable}
		}
	}

	// Final safety net: never leave a proxied model with zero context/output limits.
	if m.ContextWindow == 0 {
		m.ContextWindow = 128_000
	}
	if m.DefaultMaxTokens == 0 {
		m.DefaultMaxTokens = 8_192
	}
}

// DefaultCCSwitchFallbackModels returns a sensible starter catalog for
// CC-Switch when the active upstream relay does not implement /v1/models.
func DefaultCCSwitchFallbackModels() []catwalk.Model {
	models := []catwalk.Model{
		{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6", Type: catwalk.TypeMessages},
		{ID: "claude-opus-4-6", Name: "Claude Opus 4.6", Type: catwalk.TypeMessages},
		{ID: "claude-haiku-4-5-20251001", Name: "Claude Haiku 4.5", Type: catwalk.TypeMessages},
		{ID: "claude-sonnet-4-5-20250929", Name: "Claude Sonnet 4.5", Type: catwalk.TypeMessages},
		{ID: "gpt-5.3-codex", Name: "GPT-5.3 Codex", Type: catwalk.TypeResponses},
		{ID: "gpt-5.2", Name: "GPT-5.2", Type: catwalk.TypeCompletions},
		{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro", Type: catwalk.TypeCompletions},
	}
	catalog := embeddedModelIndex()
	for i := range models {
		enrichProxiedModel(&models[i], catalog)
	}
	return models
}
