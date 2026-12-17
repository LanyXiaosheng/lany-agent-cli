// Package exitbanner renders what Crush prints after the TUI exits.
package exitbanner

import (
	"math/rand/v2"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/logo"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/version"
	"github.com/charmbracelet/x/ansi"
)

// FallbackWidth is used when stdout is not a terminal, so the banner still
// wraps to something sane when output is piped or captured.
const FallbackWidth = 80

// Render returns the exit banner using the active theme, or an empty string when
// there is nothing to print. A nil or untitled session means the resume hint is
// omitted, which for the compact banner leaves nothing at all.
func Render(t *styles.Styles, banner config.ExitBanner, sess *session.Session, width int) string {
	if width <= 0 {
		width = FallbackWidth
	}
	hasSession := sess != nil && sess.ID != ""

	switch banner {
	case config.ExitBannerNone:
		return ""

	case config.ExitBannerCompact:
		if !hasSession {
			return ""
		}
		return sessionResumeLines(t, sess, width)

	default:
		// Unrecognized values render the full banner rather than nothing.
		style := lipgloss.NewStyle().Padding(1, 3)
		contentWidth := width - style.GetHorizontalFrameSize()

		sections := []string{logoSection(t, contentWidth)}
		if hasSession {
			sections = append(sections, sessionResumeLines(t, sess, contentWidth))
		}
		return style.Render(strings.Join(sections, "\n\n"))
	}
}

// logoSection returns the ASCII art logo followed by the parting message.
func logoSection(t *styles.Styles, contentWidth int) string {
	crushLogo := logo.Render(t.Logo.GradCanvas, version.Version, true, logo.Opts{
		FieldColor:   t.Logo.FieldColor,
		TitleColorA:  t.Logo.TitleColorA,
		TitleColorB:  t.Logo.TitleColorB,
		CharmColor:   t.Logo.CharmColor,
		VersionColor: t.Logo.VersionColor,
		Hyper:        false,
	})
	// Wrap the greeting and the message together: wrapping only the message
	// leaves the greeting's own width unaccounted for and overflows the frame.
	return crushLogo + "\n" +
		t.ExitBanner.Text.Width(contentWidth).Render("感谢使用 lany-agent-cli！"+randomExitMessage())
}

// sessionResumeLines returns the "会话  <title>\n继续  lany -s <hash>"
// pair used by the exit banner.
func sessionResumeLines(t *styles.Styles, sess *session.Session, contentWidth int) string {
	title := strings.ReplaceAll(sess.Title, "\n", " ")

	labelWidth := lipgloss.Width("会话  ")
	titleWidth := contentWidth - labelWidth
	if titleWidth > 0 {
		title = ansi.Truncate(title, titleWidth, "…")
	}

	hash := session.HashID(sess.ID)[:7]
	sessionLine := t.ExitBanner.Label.Render("会话  ") + t.ExitBanner.Text.Render(title)
	continueLine := t.ExitBanner.Label.Render("继续  ") + t.ExitBanner.Text.Render("lany-agent-cli -s "+hash)
	return sessionLine + "\n" + continueLine
}

// randomExitMessage returns a random exit message.
func randomExitMessage() string {
	messages := []string{
		"下次见。",
		"今天的代码写得很漂亮。",
		"记得适当休息，喝口水。",
		"思路很清晰，回头见。",
		"干得漂亮！",
		"随时待命，等你回来。",
		"注意护眼，劳逸结合。",
		"愿你的编译永远一次通过。",
		"祝今天一切顺心。",
		"灵感不断，代码无 Bug。",
	}
	return messages[rand.IntN(len(messages))]
}
