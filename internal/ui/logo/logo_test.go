package logo

import (
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestWordmarkRowsHaveUniformWidth(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		wide  bool
		width int
	}{
		{"wide", true, 31},
		{"compact", false, 28},
	} {
		rows := Wordmark(tc.wide)
		require.Len(t, rows, 4, tc.name)
		for i, row := range rows {
			require.Equal(t, tc.width, ansi.StringWidth(row), "%s row %d", tc.name, i)
		}
	}
}

func TestRenderCompactUsesFourRowWordmark(t *testing.T) {
	t.Parallel()

	sty := styles.CharmtonePantera()
	out := Render(sty.Logo.GradCanvas, "v1.0.2", true, Opts{
		TitleColorA:  sty.Logo.TitleColorA,
		TitleColorB:  sty.Logo.TitleColorB,
		FieldColor:   sty.Logo.FieldColor,
		VersionColor: sty.Logo.VersionColor,
		Width:        31,
	})
	lines := strings.Split(out, "\n")
	require.Len(t, lines, 6, "4 wordmark rows + meta + rule")
	for i, line := range lines {
		require.LessOrEqual(t, ansi.StringWidth(line), 28, "compact logo line %d must fit the 28-cell sidebar content", i)
	}
	require.Equal(t, strings.TrimRight(Wordmark(false)[0], " "), strings.TrimRight(ansi.Strip(lines[0]), " "))
}
