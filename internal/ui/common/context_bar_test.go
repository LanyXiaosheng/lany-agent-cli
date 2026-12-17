package common

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/stretchr/testify/require"
)

func TestFormatContextBar(t *testing.T) {
	sty := styles.LanyAurora()

	require.Empty(t, formatContextBar(&sty, 100, 0, 20))
	require.Empty(t, formatContextBar(&sty, 100, 1000, 0))

	bar := formatContextBar(&sty, 250, 1000, 20)
	require.Equal(t, 20, lipgloss.Width(bar))

	fullBar := formatContextBar(&sty, 1500, 1000, 16)
	require.Equal(t, 16, lipgloss.Width(fullBar))
}
