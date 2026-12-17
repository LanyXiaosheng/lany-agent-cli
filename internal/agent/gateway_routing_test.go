package agent

import (
	"testing"

	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/stretchr/testify/require"
)

func TestResolveWireType_MagpieAndCCSwitch(t *testing.T) {
	magpieCfg := config.ProviderConfig{
		ID:      "magpie",
		Type:    "magpie",
		BaseURL: "http://127.0.0.1:3425/v1",
	}
	require.Equal(t, catwalk.TypeCompletions, resolveWireType(magpieCfg, catwalk.Model{ID: "claude-opus-4-6"}))
	require.Equal(t, catwalk.TypeCompletions, resolveWireType(magpieCfg, catwalk.Model{ID: "gpt-5.2"}))
	require.Equal(t, catwalk.TypeMessages, resolveWireType(magpieCfg, catwalk.Model{ID: "claude-opus-4-6", Type: catwalk.TypeMessages}))

	ccRootCfg := config.ProviderConfig{
		ID:      "ccswitch",
		Type:    "ccswitch",
		BaseURL: "http://127.0.0.1:15721",
	}
	require.Equal(t, catwalk.TypeMessages, resolveWireType(ccRootCfg, catwalk.Model{ID: "claude-sonnet-4-6"}))
	require.Equal(t, catwalk.TypeMessages, resolveWireType(ccRootCfg, catwalk.Model{ID: "anthropic/claude-opus-4-6"}))
	require.Equal(t, catwalk.TypeResponses, resolveWireType(ccRootCfg, catwalk.Model{ID: "gpt-5.3-codex"}))
	require.Equal(t, catwalk.TypeCompletions, resolveWireType(ccRootCfg, catwalk.Model{ID: "gemini-2.5-pro"}))
	require.Equal(t, catwalk.TypeCompletions, resolveWireType(ccRootCfg, catwalk.Model{ID: "kimi-k2.5"}))

	ccV1Cfg := config.ProviderConfig{
		ID:      "cc-switch",
		Type:    "cc-switch",
		BaseURL: "http://127.0.0.1:15721/v1",
	}
	require.Equal(t, catwalk.TypeCompletions, resolveWireType(ccV1Cfg, catwalk.Model{ID: "claude-sonnet-4-6"}))
}

func TestEnsureV1BaseURL(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:3425/v1", ensureV1BaseURL("http://127.0.0.1:3425"))
	require.Equal(t, "http://127.0.0.1:3425/v1", ensureV1BaseURL("http://127.0.0.1:3425/"))
	require.Equal(t, "http://127.0.0.1:3425/v1", ensureV1BaseURL("http://127.0.0.1:3425/v1"))
	require.Equal(t, "http://127.0.0.1:15721/openai/v1", ensureV1BaseURL("http://127.0.0.1:15721/openai/v1"))
}
