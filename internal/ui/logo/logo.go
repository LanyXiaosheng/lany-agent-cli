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
	wordmarkRow1 = "██   ▄▀▄  █▄ █  ▀▄▀"
	wordmarkRow2 = "██▄  █▀█  █ ▀█   █ "
	brandShort   = "Lany.Xs"
	brandAuthor  = "LanyXiaosheng"
	appSubtitle  = "lany-agent-cli"
)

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
	row1Mark := styles.ApplyForegroundGrad(base, wordmarkRow1, o.TitleColorA, o.TitleColorB)
	row2Mark := styles.ApplyForegroundGrad(base, wordmarkRow2, o.TitleColorA, o.TitleColorB)
	markWidth := lipgloss.Width(wordmarkRow1)

	if compact {
		meta := fgBold(o.TitleColorB, brandShort) + fg(o.FieldColor, " · ") + fg(o.VersionColor, ver)
		ruleWidth := max(markWidth, lipgloss.Width(meta))
		if o.Width > 0 {
			ruleWidth = min(ruleWidth, o.Width)
		}
		rule := fg(o.FieldColor, strings.Repeat("─", max(1, ruleWidth)))
		out := strings.Join([]string{row1Mark, row2Mark, meta, rule}, "\n")
		if o.Width > 0 {
			return truncateLines(out, o.Width)
		}
		return out
	}

	// Wide modern hero layout:
	//   ██   ▄▀▄  █▄ █  ▀▄▀  │  Lany.Xs · LanyXiaosheng
	//   ██▄  █▀█  █ ▀█   █   │  lany-agent-cli · v1.0.0
	//   ─────────────────────┴─────────────────────────────────────
	sep := fg(o.FieldColor, "  │  ")
	rightTop := fgBold(o.TitleColorB, brandShort) +
		fg(o.FieldColor, " · ") +
		fg(o.CharmColor, brandAuthor)
	rightBot := fg(o.VersionColor, appSubtitle) +
		fg(o.FieldColor, " · ") +
		fg(o.VersionColor, ver)

	line1 := " " + row1Mark + sep + rightTop
	line2 := " " + row2Mark + sep + rightBot

	// Left rail aligns the "┴" directly beneath "│".
	leftRuleLen := 1 + markWidth + 2
	totalWidth := o.Width
	if totalWidth <= 0 {
		totalWidth = max(lipgloss.Width(line1), lipgloss.Width(line2)) + 4
	}
	rightRuleLen := max(8, totalWidth-leftRuleLen-1)
	line3 := fg(o.FieldColor, " "+strings.Repeat("─", leftRuleLen-1)+"┴"+strings.Repeat("─", rightRuleLen))

	out := strings.Join([]string{line1, line2, line3}, "\n")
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
