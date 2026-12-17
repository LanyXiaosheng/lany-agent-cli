package discover

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/httpx"
)

// httpClient is shared across all discovery and enrichment calls. It
// bypasses system proxies for loopback hosts and has a reasonable timeout so
// individual requests cannot block forever even if the caller forgets to set
// a context deadline.
var httpClient = httpx.LoopbackSafeHTTPClient(10 * time.Second)

// stripV1Suffix removes a trailing /v1 from a base URL. Enricher
// endpoints (e.g. Ollama's /api/show, LM Studio's /api/v1/models) are
// served at the server root, not under the OpenAI-compatible /v1
// prefix. Since provider configs typically include /v1 in the base URL
// for chat completions, enrichers must strip it before constructing
// their own request paths.
func stripV1Suffix(baseURL string) string {
	return strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1")
}

// doRequest builds and executes an authenticated HTTP request using the
// shared client. It resolves variable references in the base URL, API
// key, and extra headers via the provided Resolver. The path is joined
// to the base URL with proper slash handling.
func doRequest(ctx context.Context, method, baseURL, path, apiKey string, extraHeaders map[string]string, resolver Resolver, body any) (*http.Response, error) {
	resolvedBase, _ := resolver.ResolveValue(baseURL)
	resolvedKey, _ := resolver.ResolveValue(apiKey)

	// An empty path means the base URL is already the whole endpoint.
	// Appending nothing, rather than a bare slash, keeps a caller that names
	// a full URL (a catalog a plugin declares, say) from drifting by one.
	url := strings.TrimRight(resolvedBase, "/")
	if path != "" {
		url += "/" + strings.TrimLeft(path, "/")
	}

	var reqBody *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	var req *http.Request
	var err error
	if reqBody != nil {
		req, err = http.NewRequestWithContext(ctx, method, url, reqBody)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, url, nil)
	}
	if err != nil {
		return nil, err
	}

	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if resolvedKey != "" {
		req.Header.Set("Authorization", "Bearer "+resolvedKey)
	}
	for k, v := range extraHeaders {
		resolved, err := resolver.ResolveValue(v)
		if err != nil || resolved == "" {
			continue
		}
		req.Header.Set(k, resolved)
	}

	return httpClient.Do(req)
}

// Config holds the provider configuration needed for model discovery.
type Config struct {
	ID           string
	BaseURL      string
	APIKey       string
	ExtraHeaders map[string]string
	// Existing models from config — IDs present in this list are skipped
	// during discovery (user-specified models win).
	ExistingModels []catwalk.Model
}

// Resolver resolves variable references (e.g. $ENV_VAR) in config values.
type Resolver interface {
	ResolveValue(val string) (string, error)
}

type discoveredModelEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Object      string `json:"object"`
	Created     int64  `json:"created"`
	OwnedBy     string `json:"owned_by"`
}

type modelsResponse struct {
	Data   []discoveredModelEntry `json:"data"`
	Models []discoveredModelEntry `json:"models"`
}

// DiscoverModels fetches available models from the provider's /models endpoint.
// It uses the provided context for cancellation and timeout; callers should set
// a deadline (e.g. context.WithTimeout) to avoid blocking indefinitely.
// Models whose IDs already appear in cfg.ExistingModels are skipped —
// user-specified models take precedence.
//
// For gateways configured at their root URL (e.g. http://127.0.0.1:3425 or
// http://127.0.0.1:15721) or speaking Anthropic's /v1/models protocol, it
// transparently falls back to /v1/models and Anthropic auth headers.
func DiscoverModels(ctx context.Context, cfg Config, resolver Resolver) ([]catwalk.Model, error) {
	resolvedBase, _ := resolver.ResolveValue(cfg.BaseURL)
	trimmedBase := strings.TrimRight(resolvedBase, "/")

	paths := []string{"/models"}
	if !strings.HasSuffix(trimmedBase, "/v1") {
		paths = append(paths, "/v1/models")
	}

	var (
		resp    *http.Response
		lastErr error
		lastSt  string
	)
	for _, p := range paths {
		r, err := doRequest(ctx, http.MethodGet, cfg.BaseURL, p, cfg.APIKey, cfg.ExtraHeaders, resolver, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if r.StatusCode == http.StatusOK {
			resp = r
			break
		}
		// Retry with Anthropic headers if the endpoint rejects Bearer auth.
		if (r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden) && cfg.APIKey != "" {
			r.Body.Close()
			anthHeaders := make(map[string]string, len(cfg.ExtraHeaders)+2)
			for k, v := range cfg.ExtraHeaders {
				anthHeaders[k] = v
			}
			anthHeaders["x-api-key"] = cfg.APIKey
			if _, ok := anthHeaders["anthropic-version"]; !ok {
				anthHeaders["anthropic-version"] = "2023-06-01"
			}
			r2, err2 := doRequest(ctx, http.MethodGet, cfg.BaseURL, p, cfg.APIKey, anthHeaders, resolver, nil)
			if err2 == nil {
				if r2.StatusCode == http.StatusOK {
					resp = r2
					break
				}
				lastSt = r2.Status
				r2.Body.Close()
				continue
			}
			lastErr = err2
			continue
		}
		lastSt = r.Status
		r.Body.Close()
	}

	if resp == nil {
		if lastErr != nil {
			return nil, fmt.Errorf("discover models for provider %s: %w", cfg.ID, lastErr)
		}
		return nil, fmt.Errorf("discover models for provider %s: %s", cfg.ID, lastSt)
	}
	defer resp.Body.Close()

	var modelsResp modelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return nil, fmt.Errorf("discover models for provider %s: %w", cfg.ID, err)
	}

	entries := modelsResp.Data
	if len(entries) == 0 {
		entries = modelsResp.Models
	}

	// Build set of existing model IDs to skip.
	existing := make(map[string]struct{}, len(cfg.ExistingModels))
	for _, m := range cfg.ExistingModels {
		existing[m.ID] = struct{}{}
	}

	// Start with user-specified models.
	result := make([]catwalk.Model, len(cfg.ExistingModels))
	copy(result, cfg.ExistingModels)

	// Append discovered models not already in the list.
	for _, e := range entries {
		id := strings.TrimPrefix(cmp.Or(e.ID, e.Name), "models/")
		if id == "" {
			continue
		}
		if _, ok := existing[id]; ok {
			continue
		}
		existing[id] = struct{}{}
		result = append(result, catwalk.Model{
			ID:   id,
			Name: cmp.Or(e.DisplayName, id),
		})
	}

	return result, nil
}
