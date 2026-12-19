package discover

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/httpx"
	"github.com/stretchr/testify/require"
)

type noopResolver struct{}

func (noopResolver) ResolveValue(val string) (string, error) { return val, nil }

func TestProxyBypassLoopback(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7897")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7897")

	for _, raw := range []string{
		"http://127.0.0.1:3425/v1/models",
		"http://127.0.0.1:15721/v1/messages",
		"http://localhost:3425/v1/chat/completions",
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, raw, nil)
		require.NoError(t, err)
		p, err := httpx.ProxyBypassLoopback(req)
		require.NoError(t, err)
		require.Nil(t, p, "expected direct connection without proxy for %s", raw)
	}
}

func TestDiscoverModels_MagpieRootFallbackToV1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": "claude-opus-4-6"},
				{"id": "openai/gpt-5.3-codex"},
				{"id": "gemini-2.5-pro"},
				{"id": "kimi-k2.5"},
				{"id": "glm-4.7"},
			},
		})
	}))
	defer srv.Close()

	cfg := Config{ID: "magpie", BaseURL: srv.URL, APIKey: "magpie"}
	models, err := DiscoverModels(context.Background(), cfg, noopResolver{})
	require.NoError(t, err)
	require.Len(t, models, 5)

	enricher := GetEnricher(ProviderTypeMagpie)
	require.NotNil(t, enricher)
	enriched, err := enricher.EnrichModels(context.Background(), cfg, noopResolver{}, models)
	require.NoError(t, err)

	byID := make(map[string]catwalk.Model, len(enriched))
	for _, m := range enriched {
		byID[m.ID] = m
	}

	require.GreaterOrEqual(t, byID["claude-opus-4-6"].ContextWindow, int64(200_000))
	require.True(t, byID["claude-opus-4-6"].Capabilities.Vision)
	require.True(t, byID["claude-opus-4-6"].CanReason())

	require.GreaterOrEqual(t, byID["openai/gpt-5.3-codex"].ContextWindow, int64(200_000))
	require.True(t, byID["openai/gpt-5.3-codex"].CanReason())

	require.GreaterOrEqual(t, byID["gemini-2.5-pro"].ContextWindow, int64(1_000_000))
	require.GreaterOrEqual(t, byID["kimi-k2.5"].ContextWindow, int64(128_000))
	require.GreaterOrEqual(t, byID["glm-4.7"].ContextWindow, int64(128_000))
}

func TestDiscoverModels_CCSwitchAnthropicAuthHeaderFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-api-key") != "cc-key" || r.Header.Get("anthropic-version") == "" {
			http.Error(w, "missing anthropic headers", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": "claude-sonnet-4-6", "display_name": "Claude Sonnet 4.6"},
			},
		})
	}))
	defer srv.Close()

	cfg := Config{ID: "ccswitch", BaseURL: srv.URL, APIKey: "cc-key"}
	models, err := DiscoverModels(context.Background(), cfg, noopResolver{})
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Equal(t, "claude-sonnet-4-6", models[0].ID)
	require.Equal(t, "Claude Sonnet 4.6", models[0].Name)
}
