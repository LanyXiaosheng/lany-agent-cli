package tools

import (
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/stretchr/testify/require"
)

func TestReadOnlyToolsAreParallel(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	readOnly := map[string]bool{
		ViewToolName:          NewViewTool(nil, nil, nil, nil, dir).Info().Parallel,
		GrepToolName:          NewGrepTool(nil, dir, config.ToolGrep{}).Info().Parallel,
		GlobToolName:          NewGlobTool(nil, dir, config.ToolGlob{}).Info().Parallel,
		LSToolName:            NewLsTool(nil, dir, config.ToolLs{}).Info().Parallel,
		DiagnosticsToolName:   NewDiagnosticsTool(nil).Info().Parallel,
		ReferencesToolName:    NewReferencesTool(nil, dir).Info().Parallel,
		DefinitionToolName:    NewDefinitionTool(nil, dir).Info().Parallel,
		SymbolsToolName:       NewSymbolsTool(nil).Info().Parallel,
		CallHierarchyToolName: NewCallHierarchyTool(nil, dir).Info().Parallel,
	}
	for name, parallel := range readOnly {
		require.True(t, parallel, "%s must be safe to run in parallel", name)
	}

	stateful := map[string]bool{
		EditToolName:      NewEditTool(nil, nil, nil, nil, dir).Info().Parallel,
		WriteToolName:     NewWriteTool(nil, nil, nil, nil, dir).Info().Parallel,
		MultiEditToolName: NewMultiEditTool(nil, nil, nil, nil, dir).Info().Parallel,
	}
	for name, parallel := range stateful {
		require.False(t, parallel, "%s mutates files and must stay sequential", name)
	}
}
