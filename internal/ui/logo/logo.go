// Package logo renders the Lany.Xs / lany-agent-cli wordmark in a clean,
// modern geometric style.
package logo

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/x/ansi"
)

// letterform represents a letterform. Kept for package compatibility.
type letterform func(bool) string

// Opts are the options for rendering the Lany title art.
type Opts struct {
	FieldColor   color.Color // hairline divider color
	TitleColorA  color.Color // left gradient ramp point
	TitleColorB  color.Color // right gradient ramp point
	CharmColor   color.Color // brand accent color
	VersionColor color.Color // version text color
	Width        int         // width of the rendered logo, used for truncation
	Hyper        bool        // unused legacy flag kept for call-site compatibility
	Unstable     bool        // unused legacy flag kept for call-site compatibility
}

const (
	brandShort  = "Lany.Xs"
	brandAuthor = "LanyXiaosheng"
	appSubtitle = "lany-agent-cli"
)

// wordmarkWide is the 4-row LANY block wordmark with two-column letter gaps.
// Every stroke is two columns wide vertically and one row tall horizontally,
// which keeps the apparent thickness even in a terminal cell grid.
var wordmarkWide = []string{
	"██       ▄██▄   ██▄  ██  ██  ██",
	"██      ██  ██  ███▄ ██   ████ ",
	"██      ██████  ██ ▀███    ██  ",
	"██████  ██  ██  ██   ██    ██  ",
}

// wordmarkCompact keeps the same letterforms with one-column gaps so the
// 28-cell mark fits the 28-cell sidebar content area.
var wordmarkCompact = []string{
	"██      ▄██▄  ██▄  ██ ██  ██",
	"██     ██  ██ ███▄ ██  ████ ",
	"██     ██████ ██ ▀███   ██  ",
	"██████ ██  ██ ██   ██   ██  ",
}

// Wordmark returns the LANY block wordmark rows, wide for the landing hero
// and compact for the sidebar and narrow landing layout.
func Wordmark(wide bool) []string {
	if wide {
		return wordmarkWide
	}
	return wordmarkCompact
}

// Render renders the Lany.Xs hero banner (wide mode) or sidebar badge (compact
// mode). Height stays compact (3–4 rows) with zero random letter distortion.
func Render(base lipgloss.Style, version string, compact bool, o Opts) string {
	fg := func(c color.Color, s string) string {
		return lipgloss.NewStyle().Foreground(c).Render(s)
	}
	fgBold := func(c color.Color, s string) string {
		return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
	}

	ver := cleanVersion(version)

	if compact {
		rows := Wordmark(false)
		markRows := make([]string, 0, len(rows)+2)
		for _, row := range rows {
			markRows = append(markRows, styles.ApplyForegroundGrad(base, row, o.TitleColorA, o.TitleColorB))
		}
		meta := fgBold(o.TitleColorB, brandShort) + fg(o.FieldColor, " · ") + fg(o.VersionColor, ver)
		ruleWidth := max(lipgloss.Width(rows[0]), lipgloss.Width(meta))
		if o.Width > 0 {
			ruleWidth = min(ruleWidth, o.Width)
		}
		rule := fg(o.FieldColor, strings.Repeat("─", max(1, ruleWidth)))
		out := strings.Join(append(markRows, meta, rule), "\n")
		if o.Width > 0 {
			return truncateLines(out, o.Width)
		}
		return out
	}

	// Wide hero layout: the four wordmark rows sit beside the identity
	// lines, matching the landing deck's letterforms.
	sep := fg(o.FieldColor, "  │  ")
	rightTop := fgBold(o.TitleColorB, brandShort) +
		fg(o.FieldColor, " · ") +
		fg(o.CharmColor, brandAuthor)
	rightBot := fg(o.VersionColor, appSubtitle) +
		fg(o.FieldColor, " · ") +
		fg(o.VersionColor, ver)

	rows := Wordmark(true)
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		mark := styles.ApplyForegroundGrad(base, row, o.TitleColorA, o.TitleColorB)
		line := " " + mark
		switch i {
		case 0:
			line += sep + rightTop
		case 1:
			line += sep + rightBot
		}
		lines = append(lines, line)
	}

	out := strings.Join(lines, "\n")
	if o.Width > 0 {
		return truncateLines(out, o.Width)
	}
	return out
}

// SmallRender renders a crisp 1-line header for narrow windows or short sidebars.
func SmallRender(t *styles.Styles, width int, _ Opts) string {
	icon := t.Logo.SmallCharm.Render("✦")
	name := styles.ApplyBoldForegroundGrad(t.Logo.GradCanvas, brandShort, t.Logo.SmallGradFromColor, t.Logo.SmallGradToColor)
	title := fmt.Sprintf("%s %s", icon, name)
	remainingWidth := width - lipgloss.Width(title) - 1
	if remainingWidth > 0 {
		rule := strings.Repeat("─", remainingWidth)
		title = fmt.Sprintf("%s %s", title, t.Logo.SmallDiagonals.Render(rule))
	}
	return title
}

func cleanVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "devel" || v == "(devel)" || strings.HasPrefix(v, "v0.0.0-") {
		return "v1.0.0"
	}
	return v
}

func truncateLines(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "")
	}
	return strings.Join(lines, "\n")
}
