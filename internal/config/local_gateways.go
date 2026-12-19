package config

import (
	"cmp"
	"context"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/discover"
	"github.com/charmbracelet/crush/internal/env"
)

const (
	defaultMagpieBaseURL   = "http://127.0.0.1:3425/v1"
	defaultCCSwitchBaseURL = "http://127.0.0.1:15721"
	localGatewayDialLimit  = 150 * time.Millisecond
)

// injectLocalGatewayProviders probes well-known local AI gateways (Magpie on
// 127.0.0.1:3425 and CC-Switch on 127.0.0.1:15721) and registers any reachable
// gateway that the user has not already configured (or explicitly disabled).
//
// Probing runs concurrently with a tight 150ms TCP timeout on loopback, so
// startup latency is imperceptible when neither gateway is running.
func injectLocalGatewayProviders(ctx context.Context, c *Config, known map[string]bool, e env.Env) {
	// The process env is checked as well as the passed env because tests
	// build their own env maps and would otherwise still probe the
	// developer's machine. IsClean reads the process env the same way.
	if IsClean() || e.Get("LANY_DISABLE_LOCAL_GATEWAYS") == "1" ||
		os.Getenv("LANY_DISABLE_LOCAL_GATEWAYS") == "1" {
		return
	}

	type gatewayCandidate struct {
		id         string
		aliases    []string
		name       string
		provType   catwalk.Type
		envBaseURL string
		defaultURL string
		apiKey     string
	}

	candidates := []gatewayCandidate{
		{
			id:         discover.ProviderTypeMagpie,
			name:       "Magpie (本地代理)",
			provType:   catwalk.Type(discover.ProviderTypeMagpie),
			envBaseURL: strings.TrimSpace(e.Get("MAGPIE_BASE_URL")),
			defaultURL: defaultMagpieBaseURL,
			apiKey:     cmp.Or(strings.TrimSpace(e.Get("MAGPIE_API_KEY")), "magpie"),
		},
		{
			id:         discover.ProviderTypeCCSwitch,
			aliases:    []string{discover.ProviderTypeCCSwitchAlias},
			name:       "CC-Switch (本地代理)",
			provType:   catwalk.Type(discover.ProviderTypeCCSwitch),
			envBaseURL: strings.TrimSpace(e.Get("CCSWITCH_BASE_URL")),
			defaultURL: defaultCCSwitchBaseURL,
			apiKey: cmp.Or(
				strings.TrimSpace(e.Get("CCSWITCH_API_KEY")),
				strings.TrimSpace(e.Get("ANTHROPIC_AUTH_TOKEN")),
				strings.TrimSpace(e.Get("ANTHROPIC_API_KEY")),
				"cc-switch",
			),
		},
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		injected []ProviderConfig
	)

	for _, cand := range candidates {
		if known[cand.id] {
			continue
		}
		if _, exists := c.Providers.Get(cand.id); exists {
			continue
		}
		aliasExists := false
		for _, alias := range cand.aliases {
			if _, exists := c.Providers.Get(alias); exists {
				aliasExists = true
				break
			}
		}
		if aliasExists {
			continue
		}

		wg.Go(func() {
			baseURL := cmp.Or(cand.envBaseURL, cand.defaultURL)
			// Only auto-inject if the user explicitly set the env var OR the
			// local gateway port is actively listening.
			if cand.envBaseURL == "" && !isTCPListening(ctx, baseURL, localGatewayDialLimit) {
				return
			}
			mu.Lock()
			injected = append(injected, ProviderConfig{
				ID:      cand.id,
				Name:    cand.name,
				BaseURL: baseURL,
				Type:    cand.provType,
				APIKey:  cand.apiKey,
			})
			mu.Unlock()
		})
	}
	wg.Wait()

	for _, pc := range injected {
		slog.Info("Auto-detected local AI gateway", "provider", pc.ID, "base_url", pc.BaseURL)
		c.Providers.Set(pc.ID, pc)
	}
}

func isTCPListening(ctx context.Context, rawURL string, timeout time.Duration) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		if u.Scheme == "https" {
			host = net.JoinHostPort(host, "443")
		} else {
			host = net.JoinHostPort(host, "80")
		}
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
