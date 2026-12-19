package dialog

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestHasThemeItem(t *testing.T) {
	t.Parallel()
	require.False(t, hasThemeItem(nil))
	require.False(t, hasThemeItem([]list.Item{
		&ThemeSectionHeader{Versioned: &list.Versioned{}},
		&themeSpacer{Versioned: &list.Versioned{}},
	}))
	require.True(t, hasThemeItem([]list.Item{
		&ThemeItem{pickerRow: newPickerRow(), name: "charmtone"},
	}))
}

// TestThemeRefreshStylesReachesFilteredOutRows verifies a theme preview
// recolors every row, so clearing the filter afterwards does not reveal
// rows still cached in the old theme's colors.
func TestThemeRefreshStylesReachesFilteredOutRows(t *testing.T) {
	t.Parallel()
	th := NewTheme(newPickerTestCommon())
	alpha := &ThemeItem{pickerRow: newPickerRow(), name: "alpha", label: "alpha", t: th.com.Styles}
	beta := &ThemeItem{pickerRow: newPickerRow(), name: "beta", label: "beta", t: th.com.Styles}
	th.list.SetItems(alpha, beta)
	alpha.Render(40)
	beta.Render(40)
	require.True(t, beta.cache.ok)

	th.list.SetFilter("alpha")
	th.RefreshStyles()
	require.False(t, alpha.cache.ok)
	require.False(t, beta.cache.ok, "a row hidden by the filter must drop its cached colors too")
}

// TestSectionHeadersKeepRightPadding verifies picker section headers end
// with the same one-column pad as item rows instead of touching the border.
func TestSectionHeadersKeepRightPadding(t *testing.T) {
	t.Parallel()
	com := newPickerTestCommon()
	theme := (&ThemeSectionHeader{Versioned: &list.Versioned{}, title: "System", t: com.Styles}).Render(40)
	group := (&ModelGroup{Title: "OpenAI", t: com.Styles}).Render(40)
	for _, s := range []string{theme, group} {
		plain := ansi.Strip(s)
		require.Equal(t, 39, ansi.StringWidth(plain), plain)
		require.False(t, strings.HasSuffix(plain, " "), plain)
	}
}

// TestThemeListNewThemeUsesEllipsis verifies the new theme entry uses a
// real ellipsis like other labels. The list scrolls once the built-ins
// outgrow the visible rows, so filter to the new-theme row rather than
// assuming it fits on the first screen.
func TestThemeListNewThemeUsesEllipsis(t *testing.T) {
	t.Parallel()
	th := NewTheme(newPickerTestCommon())
	th.list.SetFilter("新建")
	text := strings.Join(drawFits(t, th, 100, 30), "\n")
	require.Contains(t, text, "新建主题…")
}

// TestThemeListHasFollowTerminalEntry verifies the auto-follow row is
// present and selectable, since it is the only way to turn auto switching
// back on after picking a fixed theme.
func TestThemeListHasFollowTerminalEntry(t *testing.T) {
	t.Parallel()
	th := NewTheme(newPickerTestCommon())
	// The list opens scrolled to the current theme, so filter to the row
	// under test rather than assuming it is on the first screen.
	th.list.SetFilter("跟随")
	text := strings.Join(drawFits(t, th, 100, 30), "\n")
	require.Contains(t, text, "跟随终端明暗")
}

// TestFollowTerminalEntryProducesAction verifies selecting the auto-follow
// row emits the action that enables the setting, rather than trying to load
// a theme with the sentinel name.
func TestFollowTerminalEntryProducesAction(t *testing.T) {
	t.Parallel()
	th := NewTheme(newPickerTestCommon())
	th.list.SetFilter("跟随")
	th.list.SetSelected(0)
	if !th.isSelectableThemeItem(0) {
		th.selectNextTheme()
	}

	action := th.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEnter})
	set, ok := action.(ActionSetFollowTerminalTheme)
	require.True(t, ok, "got %T", action)
	require.True(t, set.Enabled)
}
