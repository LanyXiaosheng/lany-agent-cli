package commands

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/agent/tools/mcp"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/home"
	"github.com/charmbracelet/crush/internal/skills"
	"gopkg.in/yaml.v3"
)

var (
	namedArgPattern      = regexp.MustCompile(`\$([A-Z][A-Z0-9_]*)`)
	positionalArgPattern = regexp.MustCompile(`\$([1-9])\b`)
	commandArgPattern    = regexp.MustCompile(`\$([A-Z][A-Z0-9_]*|[1-9])\b`)
)

const (
	userCommandPrefix    = "user:"
	projectCommandPrefix = "project:"
)

// Argument represents a command argument with its metadata.
type Argument struct {
	ID          string
	Title       string
	Description string
	Required    bool
}

// MCPPrompt represents a custom command loaded from an MCP server.
type MCPPrompt struct {
	ID          string
	Title       string
	Description string
	PromptID    string
	ClientID    string
	Arguments   []Argument
}

// CustomCommand represents a user-defined custom command loaded from markdown files.
type CustomCommand struct {
	ID           string
	Name         string
	Content      string
	Description  string
	ArgumentHint string
	AllowedTools skills.StringList
	Arguments    []Argument
	// Skill is set when this command represents a user-invocable skill.
	Skill *skills.Skill
}

// commandFrontmatter is the Claude Code-compatible metadata block accepted at
// the top of a custom command Markdown file.
type commandFrontmatter struct {
	Description  string            `yaml:"description"`
	ArgumentHint string            `yaml:"argument-hint"`
	AllowedTools skills.StringList `yaml:"allowed-tools"`
}

// SlashName returns the name typed after "/" to run this command. Skills use
// their skill name; file-based commands use their ID without the source
// prefix (nested directories keep their colon-separated path).
func (c CustomCommand) SlashName() string {
	if c.Skill != nil {
		return c.Skill.Name
	}
	name := c.ID
	name = strings.TrimPrefix(name, userCommandPrefix)
	name = strings.TrimPrefix(name, projectCommandPrefix)
	if name == "" {
		return c.Name
	}
	return name
}

// Render substitutes arguments into the command body. $ARGUMENTS receives the
// full argument string, $1..$9 and named $PLACEHOLDER tokens consume
// whitespace-separated arguments in order. When the body has no placeholder
// and arguments were supplied, they are appended after a blank line.
func (c CustomCommand) Render(args string) string {
	content := c.Content
	full := strings.TrimSpace(args)
	tokens := strings.Fields(full)
	hadPlaceholder := false
	namedIdx := make(map[string]int)
	nextNamed := 0

	content = commandArgPattern.ReplaceAllStringFunc(content, func(match string) string {
		name := match[1:]
		hadPlaceholder = true
		if name == "ARGUMENTS" {
			return full
		}
		if len(name) == 1 && name[0] >= '1' && name[0] <= '9' {
			idx := int(name[0] - '1')
			if idx < len(tokens) {
				return tokens[idx]
			}
			return ""
		}
		idx, ok := namedIdx[name]
		if !ok {
			idx = nextNamed
			namedIdx[name] = idx
			nextNamed++
		}
		if idx < len(tokens) {
			return tokens[idx]
		}
		return ""
	})

	if !hadPlaceholder && full != "" {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n\n"
		}
		content += full
	}
	return content
}

type commandSource struct {
	path   string
	prefix string
}

// LoadCustomCommands loads custom commands from multiple sources including
// XDG config directory, home directory, and project directory. workingDir
// is used to find project-local Claude-compatible commands.
func LoadCustomCommands(cfg *config.Config, workingDir string) ([]CustomCommand, error) {
	return loadAll(buildCommandSources(cfg, workingDir))
}

// FromSkillCatalog converts user-invocable catalog entries into custom
// command entries for the command palette. The display name is the slash
// form ("/name") so selecting one in the palette inserts the same text a
// user would type inline.
func FromSkillCatalog(entries []skills.CatalogEntry) []CustomCommand {
	commands := make([]CustomCommand, 0, len(entries))
	for _, entry := range entries {
		if !entry.UserInvocable {
			continue
		}
		name := "/" + entry.Name
		if entry.Label != "" {
			name = "/" + entry.Name
		}
		id := entry.Label
		if id == "" {
			id = userCommandPrefix + entry.Name
		}
		commands = append(commands, CustomCommand{
			ID:   id,
			Name: name,
			Skill: &skills.Skill{
				Name:          entry.Name,
				Description:   entry.Description,
				SkillFilePath: entry.ID,
				UserInvocable: true,
			},
		})
	}
	return commands
}

// LoadMCPPrompts loads custom commands from available MCP servers.
func LoadMCPPrompts() ([]MCPPrompt, error) {
	var commands []MCPPrompt
	for mcpName, prompts := range mcp.Prompts() {
		for _, prompt := range prompts {
			key := mcpName + ":" + prompt.Name
			var args []Argument
			for _, arg := range prompt.Arguments {
				title := arg.Title
				if title == "" {
					title = arg.Name
				}
				args = append(args, Argument{
					ID:          arg.Name,
					Title:       title,
					Description: arg.Description,
					Required:    arg.Required,
				})
			}
			commands = append(commands, MCPPrompt{
				ID:          key,
				Title:       prompt.Title,
				Description: prompt.Description,
				PromptID:    prompt.Name,
				ClientID:    mcpName,
				Arguments:   args,
			})
		}
	}
	return commands, nil
}

// buildCommandSources returns candidate command directories in priority
// order: newer lany paths win over legacy crush paths, which win over
// Claude Code's ~/.claude/commands and <project>/.claude/commands.
func buildCommandSources(cfg *config.Config, workingDir string) []commandSource {
	if config.IsClean() {
		return nil
	}
	sources := []commandSource{
		{
			path:   filepath.Join(home.Config(), "lany", "commands"),
			prefix: userCommandPrefix,
		},
		{
			path:   filepath.Join(home.Dir(), ".lany", "commands"),
			prefix: userCommandPrefix,
		},
		{
			path:   filepath.Join(home.Config(), "crush", "commands"),
			prefix: userCommandPrefix,
		},
		{
			path:   filepath.Join(home.Dir(), ".crush", "commands"),
			prefix: userCommandPrefix,
		},
		{
			path:   filepath.Join(home.Dir(), ".claude", "commands"),
			prefix: userCommandPrefix,
		},
		{
			path:   filepath.Join(cfg.Options.DataDirectory, "commands"),
			prefix: projectCommandPrefix,
		},
	}
	if workingDir != "" {
		sources = append(sources, commandSource{
			path:   filepath.Join(workingDir, ".claude", "commands"),
			prefix: projectCommandPrefix,
		})
	}
	return sources
}

// loadAll loads every source, keeping the first command seen for each ID so
// an earlier (higher-priority) source shadows later ones with the same name.
func loadAll(sources []commandSource) ([]CustomCommand, error) {
	var commands []CustomCommand
	seen := make(map[string]struct{})

	for _, source := range sources {
		cmds, err := loadFromSource(source)
		if err != nil {
			continue
		}
		for _, cmd := range cmds {
			if _, dup := seen[cmd.ID]; dup {
				continue
			}
			seen[cmd.ID] = struct{}{}
			commands = append(commands, cmd)
		}
	}

	return commands, nil
}

func loadFromSource(source commandSource) ([]CustomCommand, error) {
	if _, err := os.Stat(source.path); os.IsNotExist(err) {
		return nil, nil
	}

	var commands []CustomCommand

	err := filepath.WalkDir(source.path, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isMarkdownFile(d.Name()) {
			return err
		}

		cmd, err := loadCommand(path, source.path, source.prefix)
		if err != nil {
			return nil // Skip invalid files
		}

		commands = append(commands, cmd)
		return nil
	})

	return commands, err
}

func loadCommand(path, baseDir, prefix string) (CustomCommand, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return CustomCommand{}, err
	}

	id := buildCommandID(path, baseDir, prefix)
	raw := strings.TrimPrefix(string(content), "\ufeff")
	cmd := CustomCommand{
		ID:      id,
		Name:    id,
		Content: raw,
	}

	if frontmatter, body, ok := splitCommandFrontmatter(raw); ok {
		var meta commandFrontmatter
		if err := yaml.Unmarshal([]byte(frontmatter), &meta); err != nil {
			return CustomCommand{}, err
		}
		cmd.Content = strings.TrimLeft(body, "\r\n")
		cmd.Description = strings.TrimSpace(meta.Description)
		cmd.ArgumentHint = strings.TrimSpace(meta.ArgumentHint)
		cmd.AllowedTools = meta.AllowedTools
	}
	cmd.Arguments = extractArgNames(cmd.Content)
	return cmd, nil
}

// splitCommandFrontmatter separates an optional YAML frontmatter block
// delimited by "---" lines from the Markdown body. A file without a closing
// delimiter is treated as plain command content.
func splitCommandFrontmatter(content string) (frontmatter, body string, ok bool) {
	firstEnd := strings.IndexByte(content, '\n')
	if firstEnd < 0 || strings.TrimSpace(content[:firstEnd]) != "---" {
		return "", content, false
	}
	rest := content[firstEnd+1:]
	offset := 0
	for offset <= len(rest) {
		lineEnd := strings.IndexByte(rest[offset:], '\n')
		var line string
		next := len(rest)
		if lineEnd < 0 {
			line = rest[offset:]
		} else {
			line = rest[offset : offset+lineEnd]
			next = offset + lineEnd + 1
		}
		if strings.TrimSpace(line) == "---" {
			return rest[:offset], rest[next:], true
		}
		if lineEnd < 0 {
			break
		}
		offset = next
	}
	return "", content, false
}

func extractArgNames(content string) []Argument {
	seen := make(map[string]bool)
	var args []Argument
	add := func(arg, title string) {
		if arg == "" || seen[arg] {
			return
		}
		seen[arg] = true
		// for normal custom commands, all args are required
		args = append(args, Argument{ID: arg, Title: title, Required: true})
	}
	for _, match := range namedArgPattern.FindAllStringSubmatch(content, -1) {
		add(match[1], match[1])
	}
	for _, match := range positionalArgPattern.FindAllStringSubmatch(content, -1) {
		add(match[1], "$"+match[1])
	}
	return args
}

func buildCommandID(path, baseDir, prefix string) string {
	relPath, _ := filepath.Rel(baseDir, path)
	parts := strings.Split(relPath, string(filepath.Separator))

	// Remove .md extension from last part
	if len(parts) > 0 {
		lastIdx := len(parts) - 1
		parts[lastIdx] = strings.TrimSuffix(parts[lastIdx], filepath.Ext(parts[lastIdx]))
	}

	return prefix + strings.Join(parts, ":")
}

func isMarkdownFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".md")
}

func GetMCPPrompt(cfg *config.ConfigStore, clientID, promptID string, args map[string]string) (string, error) {
	// Create a context with timeout since tea.Cmd doesn't support context passing.
	// The MCP client has its own timeout, but this provides an additional safeguard.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := mcp.GetPromptMessages(ctx, cfg, clientID, promptID, args)
	if err != nil {
		return "", err
	}
	return strings.Join(result, " "), nil
}
