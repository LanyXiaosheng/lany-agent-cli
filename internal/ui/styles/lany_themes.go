package styles

import "charm.land/lipgloss/v2"

// DefaultThemeName is the built-in default theme for Lany.
const DefaultThemeName = "lany-aurora"

// LanyAurora returns Lany's signature dark theme: deep obsidian night with
// luminous aurora blue-violet gradients and crisp high-contrast typography.
func LanyAurora() Styles {
	return lanyAuroraOverrides(quickStyle(lanyAuroraOpts()))
}

func lanyAuroraOpts() quickStyleOpts {
	return quickStyleOpts{
		primary:   lipgloss.Color("#38BDF8"), // aurora sky cyan-blue
		secondary: lipgloss.Color("#C084FC"), // aurora luminous violet
		accent:    lipgloss.Color("#34D399"), // emerald mint
		keyword:   lipgloss.Color("#F472B6"), // sakura rose

		fgBase:       lipgloss.Color("#E6EDF3"), // crisp snow ink
		fgSubtle:     lipgloss.Color("#9FB0C3"), // cool silver
		fgMoreSubtle: lipgloss.Color("#6E7F94"), // muted slate
		fgMostSubtle: lipgloss.Color("#4B5A6E"), // deep slate

		onPrimary: lipgloss.Color("#0B1018"), // obsidian ink on bright primary

		bgBase:         lipgloss.Color("#0D1117"), // deep obsidian night
		bgLeastVisible: lipgloss.Color("#141A23"), // card surface
		bgLessVisible:  lipgloss.Color("#1C2432"), // elevated surface
		bgMostVisible:  lipgloss.Color("#2A3548"), // active / hover surface

		separator: lipgloss.Color("#242E3F"),

		destructive:       lipgloss.Color("#FB7185"),
		destructiveSubtle: lipgloss.Color("#FDA4AF"),
		error:             lipgloss.Color("#F43F5E"),
		warningSubtle:     lipgloss.Color("#FDE047"),
		warning:           lipgloss.Color("#FBBF24"),
		attention:         lipgloss.Color("#FB923C"),
		busy:              lipgloss.Color("#F59E0B"),
		info:              lipgloss.Color("#38BDF8"),
		infoMoreSubtle:    lipgloss.Color("#60A5FA"),
		infoMostSubtle:    lipgloss.Color("#818CF8"),
		success:           lipgloss.Color("#34D399"),
		successMoreSubtle: lipgloss.Color("#10B981"),
		successMostSubtle: lipgloss.Color("#059669"),
		yolo:              lipgloss.Color("#F59E0B"),
		plan:              lipgloss.Color("#A78BFA"),
		planMoreSubtle:    lipgloss.Color("#C084FC"),

		diffInsertFg: lipgloss.Color("#4ADE80"),
		diffDeleteFg: lipgloss.Color("#F87171"),

		button:         lipgloss.Color("#7AA2F7"),
		buttonSubtle:   lipgloss.Color("#1C2432"),
		buttonInactive: lipgloss.Color("#2A3548"),
		buttonHovered:  lipgloss.Color("#38BDF8"),

		ansiBlack:   lipgloss.Color("#141A23"),
		ansiRed:     lipgloss.Color("#FB7185"),
		ansiGreen:   lipgloss.Color("#34D399"),
		ansiYellow:  lipgloss.Color("#FBBF24"),
		ansiBlue:    lipgloss.Color("#60A5FA"),
		ansiMagenta: lipgloss.Color("#C084FC"),
		ansiCyan:    lipgloss.Color("#38BDF8"),
		ansiWhite:   lipgloss.Color("#CBD5E1"),

		ansiBrightBlack:   lipgloss.Color("#475569"),
		ansiBrightRed:     lipgloss.Color("#FDA4AF"),
		ansiBrightGreen:   lipgloss.Color("#6EE7B7"),
		ansiBrightYellow:  lipgloss.Color("#FDE047"),
		ansiBrightBlue:    lipgloss.Color("#93C5FD"),
		ansiBrightMagenta: lipgloss.Color("#D8B4FE"),
		ansiBrightCyan:    lipgloss.Color("#7DD3FC"),
		ansiBrightWhite:   lipgloss.Color("#F8FAFC"),
	}
}

func lanyAuroraOverrides(s Styles) Styles {
	// Soften diagonal blueprint lines so the violet->cyan LANY wordmark pops.
	s.Logo.FieldColor = lipgloss.Color("#3B5278")
	s.Logo.SmallDiagonals = s.Logo.SmallDiagonals.Foreground(lipgloss.Color("#3B5278"))
	s.Logo.VersionColor = lipgloss.Color("#7DD3FC")

	// High-contrast sidebar hierarchy matching preview-main.svg.
	s.Sidebar.SessionTitle = s.Sidebar.SessionTitle.Foreground(lipgloss.Color("#F8FAFC")).Bold(true)
	s.Sidebar.WorkingDir = s.Sidebar.WorkingDir.Foreground(lipgloss.Color("#94A3B8"))

	// Model card hierarchy: violet model name, cyan reasoning, bold white %, emerald cost.
	s.ModelInfo.Icon = s.ModelInfo.Icon.Foreground(lipgloss.Color("#C084FC"))
	s.ModelInfo.Name = s.ModelInfo.Name.Foreground(lipgloss.Color("#C084FC")).Bold(true)
	s.ModelInfo.Provider = s.ModelInfo.Provider.Foreground(lipgloss.Color("#CBD5E1"))
	s.ModelInfo.ProviderFallback = s.ModelInfo.ProviderFallback.Foreground(lipgloss.Color("#CBD5E1"))
	s.ModelInfo.Reasoning = s.ModelInfo.Reasoning.Foreground(lipgloss.Color("#38BDF8"))
	s.ModelInfo.TokenPercentage = s.ModelInfo.TokenPercentage.Foreground(lipgloss.Color("#F8FAFC")).Bold(true)
	s.ModelInfo.TokenCount = s.ModelInfo.TokenCount.Foreground(lipgloss.Color("#94A3B8"))
	s.ModelInfo.Cost = s.ModelInfo.Cost.Foreground(lipgloss.Color("#34D399"))

	// Section headings & list items: crisp readable contrast on dark obsidian.
	s.Section.Title = s.Section.Title.Foreground(lipgloss.Color("#CBD5E1")).Bold(true)
	s.Section.Line = s.Section.Line.Foreground(lipgloss.Color("#242E3F"))
	s.Resource.Heading = s.Resource.Heading.Foreground(lipgloss.Color("#CBD5E1")).Bold(true)
	s.Resource.Name = s.Resource.Name.Foreground(lipgloss.Color("#E6EDF3"))
	s.Resource.DefaultTitleFg = lipgloss.Color("#E6EDF3")
	s.Resource.DefaultDescFg = lipgloss.Color("#94A3B8")
	s.Resource.CapabilityCount = s.Resource.CapabilityCount.Foreground(lipgloss.Color("#94A3B8"))
	s.Resource.AdditionalText = s.Resource.AdditionalText.Foreground(lipgloss.Color("#64748B"))
	s.Files.SectionTitle = s.Files.SectionTitle.Foreground(lipgloss.Color("#CBD5E1")).Bold(true)
	s.Files.Path = s.Files.Path.Foreground(lipgloss.Color("#E6EDF3"))
	s.Files.EmptyMessage = s.Files.EmptyMessage.Foreground(lipgloss.Color("#64748B"))

	// Tool headers & unified calm message gutters.
	s.Tool.NameNormal = s.Tool.NameNormal.Foreground(lipgloss.Color("#38BDF8")).Bold(true)
	s.Tool.ParamMain = s.Tool.ParamMain.Foreground(lipgloss.Color("#CBD5E1"))
	s.Tool.Description = s.Tool.Description.Foreground(lipgloss.Color("#E6EDF3"))
	s.Tool.Body = s.Tool.Body.BorderForeground(lipgloss.Color("#334459"))

	// Because user messages render inside their own rounded aurora card, use a
	// clean 2-cell left gutter when blurred so every card aligns on one left grid.
	// Use a refined thin indigo-blue focus accent ("▎") instead of loud neon green.
	thinFocusBorder := lipgloss.Border{Left: "▎"}
	s.Messages.UserBlurred = s.Messages.NoContent.PaddingLeft(2)
	s.Messages.UserFocused = s.Messages.NoContent.PaddingLeft(1).BorderLeft(true).
		BorderStyle(thinFocusBorder).BorderForeground(lipgloss.Color("#38BDF8"))
	s.Messages.AssistantFocused = s.Messages.NoContent.PaddingLeft(1).BorderLeft(true).
		BorderStyle(thinFocusBorder).BorderForeground(lipgloss.Color("#818CF8"))
	s.Messages.ToolCallFocused = s.Messages.NoContent.PaddingLeft(1).BorderLeft(true).
		BorderStyle(thinFocusBorder).BorderForeground(lipgloss.Color("#818CF8"))

	// Legible thinking strip & assistant completion footer (distinctly secondary, never invisible).
	s.Messages.ThinkingFooterTitle = lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	s.Messages.ThinkingFooterDuration = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	s.Messages.ThinkingTruncationHint = lipgloss.NewStyle().Foreground(lipgloss.Color("#7B8FA6"))
	s.Messages.AssistantInfoIcon = lipgloss.NewStyle().Foreground(lipgloss.Color("#C084FC"))
	s.Messages.AssistantInfoModel = lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	s.Messages.AssistantInfoProvider = lipgloss.NewStyle().Foreground(lipgloss.Color("#6E8299"))
	s.Messages.AssistantInfoDuration = lipgloss.NewStyle().Foreground(lipgloss.Color("#6E8299"))

	// Harmonious editorial Markdown typography for the main content area:
	// crisp soft-snow body prose, bright white bold emphasis, structured H1–H6
	// hierarchy with zero raw "## / ###" hash marks, aurora sky-cyan inline
	// code pills, clean tables, and distinct blockquote accent bars.
	s.Markdown.Document.Color = hex(lipgloss.Color("#DCE6F2"))
	s.Markdown.Strong.Color = hex(lipgloss.Color("#F8FAFC"))
	s.Markdown.Emph.Color = hex(lipgloss.Color("#CBD5E1"))
	s.Markdown.Heading.Color = hex(lipgloss.Color("#7DD3FC"))
	s.Markdown.H1.Prefix = "▎ "
	s.Markdown.H1.Suffix = " "
	s.Markdown.H1.Color = hex(lipgloss.Color("#F8FAFC"))
	s.Markdown.H1.BackgroundColor = hex(lipgloss.Color("#1E2C42"))
	s.Markdown.H1.Bold = new(true)
	s.Markdown.H2.Prefix = "▸ "
	s.Markdown.H2.Color = hex(lipgloss.Color("#38BDF8"))
	s.Markdown.H2.Bold = new(true)
	s.Markdown.H3.Prefix = "› "
	s.Markdown.H3.Color = hex(lipgloss.Color("#C084FC"))
	s.Markdown.H3.Bold = new(true)
	s.Markdown.H4.Prefix = "· "
	s.Markdown.H4.Color = hex(lipgloss.Color("#34D399"))
	s.Markdown.H4.Bold = new(true)
	s.Markdown.H5.Prefix = "  "
	s.Markdown.H5.Color = hex(lipgloss.Color("#93C5FD"))
	s.Markdown.H5.Bold = new(true)
	s.Markdown.H6.Prefix = "  "
	s.Markdown.H6.Color = hex(lipgloss.Color("#94A3B8"))
	s.Markdown.H6.Bold = new(false)
	s.Markdown.Code.Color = hex(lipgloss.Color("#7DD3FC"))
	s.Markdown.Code.BackgroundColor = hex(lipgloss.Color("#1D283A"))
	s.Markdown.CodeBlock.Color = hex(lipgloss.Color("#DCE6F2"))
	s.Markdown.BlockQuote.Color = hex(lipgloss.Color("#94A3B8"))
	s.Markdown.BlockQuote.IndentToken = new("▎ ")
	s.Markdown.HorizontalRule.Color = hex(lipgloss.Color("#35455C"))
	s.Markdown.HorizontalRule.Format = "\n────────────────────────────\n"
	s.Markdown.Link.Color = hex(lipgloss.Color("#38BDF8"))
	s.Markdown.LinkText.Color = hex(lipgloss.Color("#7DD3FC"))
	s.Markdown.Table.Color = hex(lipgloss.Color("#CBD5E1"))
	s.Markdown.Table.CenterSeparator = new("┼")
	s.Markdown.Table.ColumnSeparator = new("│")
	s.Markdown.Table.RowSeparator = new("─")

	// Strip raw markdown hash marks in QuietMarkdown (thinking) and PlanMarkdown too.
	s.QuietMarkdown.H1.Prefix = "▎ "
	s.QuietMarkdown.H2.Prefix = "▸ "
	s.QuietMarkdown.H3.Prefix = "› "
	s.QuietMarkdown.H4.Prefix = "· "
	s.QuietMarkdown.H5.Prefix = "  "
	s.QuietMarkdown.H6.Prefix = "  "
	s.QuietMarkdown.BlockQuote.IndentToken = new("▎ ")
	s.PlanMarkdown.H1.Prefix = "▎ "
	s.PlanMarkdown.H1.Color = hex(lipgloss.Color("#F8FAFC"))
	s.PlanMarkdown.H1.BackgroundColor = hex(lipgloss.Color("#1E2C42"))
	s.PlanMarkdown.H2.Prefix = "▸ "
	s.PlanMarkdown.H2.Color = hex(lipgloss.Color("#38BDF8"))
	s.PlanMarkdown.H3.Prefix = "› "
	s.PlanMarkdown.H3.Color = hex(lipgloss.Color("#C084FC"))
	s.PlanMarkdown.H4.Prefix = "· "
	s.PlanMarkdown.H4.Color = hex(lipgloss.Color("#34D399"))
	s.PlanMarkdown.Code.Color = hex(lipgloss.Color("#7DD3FC"))
	s.PlanMarkdown.Code.BackgroundColor = hex(lipgloss.Color("#1D283A"))
	s.PlanMarkdown.CodeBlock.Color = hex(lipgloss.Color("#DCE6F2"))

	// Crisp, legible bottom status bar help shortcuts matching preview-main.svg.
	s.Help.ShortKey = lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1"))
	s.Help.ShortDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D90A6"))
	s.Help.ShortSeparator = lipgloss.NewStyle().Foreground(lipgloss.Color("#334155"))
	s.Help.FullKey = lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1"))
	s.Help.FullDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D90A6"))
	s.Help.FullSeparator = lipgloss.NewStyle().Foreground(lipgloss.Color("#334155"))

	// Crisp code highlighting tuned for deep obsidian backgrounds.
	if chroma := s.Markdown.CodeBlock.Chroma; chroma != nil {
		chroma.Keyword.Color = hex(lipgloss.Color("#C084FC"))
		chroma.KeywordReserved.Color = hex(lipgloss.Color("#C084FC"))
		chroma.KeywordNamespace.Color = hex(lipgloss.Color("#F472B6"))
		chroma.KeywordType.Color = hex(lipgloss.Color("#38BDF8"))
		chroma.NameFunction.Color = hex(lipgloss.Color("#7AA2F7"))
		chroma.NameClass.Color = hex(lipgloss.Color("#FDE047"))
		chroma.LiteralString.Color = hex(lipgloss.Color("#6EE7B7"))
		chroma.LiteralNumber.Color = hex(lipgloss.Color("#FB923C"))
		chroma.Operator.Color = hex(lipgloss.Color("#7DD3FC"))
		chroma.Comment.Color = hex(lipgloss.Color("#64748B"))
	}

	return s
}

// lanyInkOpts defines the "Lany Ink" (水墨青瓷) dark theme: warm charcoal ink
// paired with celadon jade and gilded amber accents.
func lanyInkOpts() quickStyleOpts {
	return quickStyleOpts{
		primary:   lipgloss.Color("#5EEAD4"), // celadon jade
		secondary: lipgloss.Color("#F5B971"), // gilded amber
		accent:    lipgloss.Color("#6EE7B7"), // bamboo green
		keyword:   lipgloss.Color("#FCA5A5"), // soft cinnabar

		fgBase:       lipgloss.Color("#ECEFF1"), // rice paper white
		fgSubtle:     lipgloss.Color("#A7B4BE"),
		fgMoreSubtle: lipgloss.Color("#73828E"),
		fgMostSubtle: lipgloss.Color("#505D68"),

		onPrimary: lipgloss.Color("#0E1416"),

		bgBase:         lipgloss.Color("#111417"), // charcoal ink
		bgLeastVisible: lipgloss.Color("#181D22"),
		bgLessVisible:  lipgloss.Color("#21282F"),
		bgMostVisible:  lipgloss.Color("#2E3741"),

		separator: lipgloss.Color("#252D36"),

		destructive:       lipgloss.Color("#F87171"),
		destructiveSubtle: lipgloss.Color("#FCA5A5"),
		error:             lipgloss.Color("#EF4444"),
		warningSubtle:     lipgloss.Color("#FDE68A"),
		warning:           lipgloss.Color("#F5B971"),
		attention:         lipgloss.Color("#FB923C"),
		busy:              lipgloss.Color("#F59E0B"),
		info:              lipgloss.Color("#67E8F9"),
		infoMoreSubtle:    lipgloss.Color("#5EEAD4"),
		infoMostSubtle:    lipgloss.Color("#2DD4BF"),
		success:           lipgloss.Color("#6EE7B7"),
		successMoreSubtle: lipgloss.Color("#34D399"),
		successMostSubtle: lipgloss.Color("#10B981"),
		yolo:              lipgloss.Color("#F5B971"),
		plan:              lipgloss.Color("#5EEAD4"),
		planMoreSubtle:    lipgloss.Color("#99F6E4"),

		diffInsertFg: lipgloss.Color("#6EE7B7"),
		diffDeleteFg: lipgloss.Color("#FCA5A5"),

		button:         lipgloss.Color("#5EEAD4"),
		buttonSubtle:   lipgloss.Color("#21282F"),
		buttonInactive: lipgloss.Color("#2E3741"),
		buttonHovered:  lipgloss.Color("#99F6E4"),

		ansiBlack:   lipgloss.Color("#181D22"),
		ansiRed:     lipgloss.Color("#F87171"),
		ansiGreen:   lipgloss.Color("#6EE7B7"),
		ansiYellow:  lipgloss.Color("#F5B971"),
		ansiBlue:    lipgloss.Color("#7DD3FC"),
		ansiMagenta: lipgloss.Color("#D8B4FE"),
		ansiCyan:    lipgloss.Color("#5EEAD4"),
		ansiWhite:   lipgloss.Color("#CBD5E1"),

		ansiBrightBlack:   lipgloss.Color("#505D68"),
		ansiBrightRed:     lipgloss.Color("#FCA5A5"),
		ansiBrightGreen:   lipgloss.Color("#A7F3D0"),
		ansiBrightYellow:  lipgloss.Color("#FDE68A"),
		ansiBrightBlue:    lipgloss.Color("#BAE6FD"),
		ansiBrightMagenta: lipgloss.Color("#E9D5FF"),
		ansiBrightCyan:    lipgloss.Color("#99F6E4"),
		ansiBrightWhite:   lipgloss.Color("#F8FAFC"),
	}
}

func lanyInkOverrides(s Styles) Styles {
	s.Logo.FieldColor = lipgloss.Color("#355C5E")
	s.Logo.SmallDiagonals = s.Logo.SmallDiagonals.Foreground(lipgloss.Color("#355C5E"))
	s.Markdown.H1.Prefix = "▎ "
	s.Markdown.H2.Prefix = "▸ "
	s.Markdown.H2.Color = hex(lipgloss.Color("#5EEAD4"))
	s.Markdown.H2.Bold = new(true)
	s.Markdown.H3.Prefix = "› "
	s.Markdown.H3.Color = hex(lipgloss.Color("#F5B971"))
	s.Markdown.H3.Bold = new(true)
	s.Markdown.H4.Prefix = "· "
	s.Markdown.H4.Color = hex(lipgloss.Color("#6EE7B7"))
	s.Markdown.H4.Bold = new(true)
	s.Markdown.H5.Prefix = "  "
	s.Markdown.H6.Prefix = "  "
	s.Markdown.CodeBlock.Color = hex(lipgloss.Color("#ECEFF1"))
	s.Markdown.BlockQuote.IndentToken = new("▎ ")
	s.Markdown.Table.CenterSeparator = new("┼")
	s.Markdown.Table.ColumnSeparator = new("│")
	s.Markdown.Table.RowSeparator = new("─")
	s.QuietMarkdown.H2.Prefix = "▸ "
	s.QuietMarkdown.H3.Prefix = "› "
	s.QuietMarkdown.H4.Prefix = "· "
	return s
}

// lanyDaylightOpts defines the "Lany Daylight" (晴空纸白) light theme for
// bright daylight workspaces with crisp indigo and sky-blue accents.
func lanyDaylightOpts() quickStyleOpts {
	return quickStyleOpts{
		primary:   lipgloss.Color("#4F46E5"), // royal indigo
		secondary: lipgloss.Color("#0284C7"), // clear sky blue
		accent:    lipgloss.Color("#059669"), // pine emerald
		keyword:   lipgloss.Color("#7C3AED"), // violet

		fgBase:       lipgloss.Color("#0F172A"), // deep slate ink
		fgSubtle:     lipgloss.Color("#334155"),
		fgMoreSubtle: lipgloss.Color("#64748B"),
		fgMostSubtle: lipgloss.Color("#94A3B8"),

		onPrimary: lipgloss.Color("#FFFFFF"),

		bgBase:         lipgloss.Color("#F8FAFC"), // soft cloud white
		bgLeastVisible: lipgloss.Color("#F1F5F9"),
		bgLessVisible:  lipgloss.Color("#E2E8F0"),
		bgMostVisible:  lipgloss.Color("#CBD5E1"),

		separator: lipgloss.Color("#CBD5E1"),

		destructive:       lipgloss.Color("#DC2626"),
		destructiveSubtle: lipgloss.Color("#EF4444"),
		error:             lipgloss.Color("#E11D48"),
		warningSubtle:     lipgloss.Color("#D97706"),
		warning:           lipgloss.Color("#B45309"),
		attention:         lipgloss.Color("#EA580C"),
		busy:              lipgloss.Color("#D97706"),
		info:              lipgloss.Color("#0284C7"),
		infoMoreSubtle:    lipgloss.Color("#2563EB"),
		infoMostSubtle:    lipgloss.Color("#4F46E5"),
		success:           lipgloss.Color("#059669"),
		successMoreSubtle: lipgloss.Color("#10B981"),
		successMostSubtle: lipgloss.Color("#047857"),
		yolo:              lipgloss.Color("#D97706"),
		plan:              lipgloss.Color("#4F46E5"),
		planMoreSubtle:    lipgloss.Color("#6366F1"),

		diffInsertFg: lipgloss.Color("#15803D"),
		diffDeleteFg: lipgloss.Color("#B91C1C"),

		button:         lipgloss.Color("#4F46E5"),
		buttonSubtle:   lipgloss.Color("#E2E8F0"),
		buttonInactive: lipgloss.Color("#CBD5E1"),
		buttonHovered:  lipgloss.Color("#6366F1"),

		ansiBlack:   lipgloss.Color("#0F172A"),
		ansiRed:     lipgloss.Color("#DC2626"),
		ansiGreen:   lipgloss.Color("#059669"),
		ansiYellow:  lipgloss.Color("#B45309"),
		ansiBlue:    lipgloss.Color("#2563EB"),
		ansiMagenta: lipgloss.Color("#7C3AED"),
		ansiCyan:    lipgloss.Color("#0284C7"),
		ansiWhite:   lipgloss.Color("#475569"),

		ansiBrightBlack:   lipgloss.Color("#64748B"),
		ansiBrightRed:     lipgloss.Color("#EF4444"),
		ansiBrightGreen:   lipgloss.Color("#10B981"),
		ansiBrightYellow:  lipgloss.Color("#D97706"),
		ansiBrightBlue:    lipgloss.Color("#3B82F6"),
		ansiBrightMagenta: lipgloss.Color("#8B5CF6"),
		ansiBrightCyan:    lipgloss.Color("#0EA5E9"),
		ansiBrightWhite:   lipgloss.Color("#1E293B"),
	}
}

func lanyDaylightOverrides(s Styles) Styles {
	s.Logo.FieldColor = lipgloss.Color("#94A3B8")
	s.Logo.SmallDiagonals = s.Logo.SmallDiagonals.Foreground(lipgloss.Color("#94A3B8"))
	s.Markdown.H1.Prefix = "▎ "
	s.Markdown.H2.Prefix = "▸ "
	s.Markdown.H2.Color = hex(lipgloss.Color("#4F46E5"))
	s.Markdown.H2.Bold = new(true)
	s.Markdown.H3.Prefix = "› "
	s.Markdown.H3.Color = hex(lipgloss.Color("#0284C7"))
	s.Markdown.H3.Bold = new(true)
	s.Markdown.H4.Prefix = "· "
	s.Markdown.H4.Color = hex(lipgloss.Color("#059669"))
	s.Markdown.H4.Bold = new(true)
	s.Markdown.H5.Prefix = "  "
	s.Markdown.H6.Prefix = "  "
	s.Markdown.CodeBlock.Color = hex(lipgloss.Color("#0F172A"))
	s.Markdown.BlockQuote.IndentToken = new("▎ ")
	s.Markdown.Table.CenterSeparator = new("┼")
	s.Markdown.Table.ColumnSeparator = new("│")
	s.Markdown.Table.RowSeparator = new("─")
	s.QuietMarkdown.H2.Prefix = "▸ "
	s.QuietMarkdown.H3.Prefix = "› "
	s.QuietMarkdown.H4.Prefix = "· "
	return s
}
