package tui

import (
	"github.com/charmbracelet/lipgloss"
)

type Theme string

const (
	ThemeDark       Theme = "dark"
	ThemeTokyoNight Theme = "tokyo-night"
	ThemeDracula    Theme = "dracula"
	ThemeNord       Theme = "nord"
	ThemeGruvbox    Theme = "gruvbox"
	ThemeMonokai    Theme = "monokai"
	ThemeOneDark    Theme = "one-dark"
	ThemeEmber      Theme = "ember"
	ThemeLight      Theme = "light"
)

type ThemeColors struct {
	Bg        string
	Surface   string
	Raised    string
	Fg        string
	Highlight string
	Selected  string
	Accent    string
	Mono      string
	Stack     string
	Success   string
	Error     string
	Warning   string
	Subtle    string
	Border    string
	Cyan      string
	Orange    string
	Indigo    string
	Rose      string
	Emerald   string
	Amber     string
}

func TokyoNightColors() ThemeColors {
	return ThemeColors{
		Bg:        "#1a1b26",
		Surface:   "#24283b",
		Raised:    "#292e42",
		Fg:        "#a9b1d6",
		Highlight: "#7aa2f7",
		Selected:  "#364a82",
		Accent:    "#bb9af7",
		Mono:      "#d7d7d7",
		Stack:     "#f5c542",
		Success:   "#9ece6a",
		Error:     "#f7768e",
		Warning:   "#e0af68",
		Subtle:    "#565f89",
		Border:    "#414868",
		Cyan:      "#7dcfff",
		Orange:    "#ff9e64",
		Indigo:    "#6366f1",
		Rose:      "#fb7185",
		Emerald:   "#34d399",
		Amber:     "#fbbf24",
	}
}

func DarkColors() ThemeColors {
	return TokyoNightColors()
}

func DraculaColors() ThemeColors {
	return ThemeColors{
		Bg:        "#282a36",
		Surface:   "#343746",
		Raised:    "#44475a",
		Fg:        "#f8f8f2",
		Highlight: "#bd93f9",
		Selected:  "#44475a",
		Accent:    "#ff79c6",
		Mono:      "#f8f8f2",
		Stack:     "#f1fa8c",
		Success:   "#50fa7b",
		Error:     "#ff5555",
		Warning:   "#f1fa8c",
		Subtle:    "#6272a4",
		Border:    "#44475a",
		Cyan:      "#8be9fd",
		Orange:    "#ffb86c",
		Indigo:    "#6272a4",
		Rose:      "#ff79c6",
		Emerald:   "#50fa7b",
		Amber:     "#f1fa8c",
	}
}

func NordColors() ThemeColors {
	return ThemeColors{
		Bg:        "#2e3440",
		Surface:   "#3b4252",
		Raised:    "#434c5e",
		Fg:        "#d8dee9",
		Highlight: "#88c0d0",
		Selected:  "#434c5e",
		Accent:    "#b48ead",
		Mono:      "#e5e9f0",
		Stack:     "#ebcb8b",
		Success:   "#a3be8c",
		Error:     "#bf616a",
		Warning:   "#ebcb8b",
		Subtle:    "#4c566a",
		Border:    "#434c5e",
		Cyan:      "#8fbcbb",
		Orange:    "#d08770",
		Indigo:    "#5e81ac",
		Rose:      "#b48ead",
		Emerald:   "#8fbcbb",
		Amber:     "#ebcb8b",
	}
}

func GruvboxColors() ThemeColors {
	return ThemeColors{
		Bg:        "#282828",
		Surface:   "#3c3836",
		Raised:    "#504945",
		Fg:        "#ebdbb2",
		Highlight: "#fe8019",
		Selected:  "#504945",
		Accent:    "#b8bb26",
		Mono:      "#ebdbb2",
		Stack:     "#fabd2f",
		Success:   "#b8bb26",
		Error:     "#fb4934",
		Warning:   "#fabd2f",
		Subtle:    "#928374",
		Border:    "#504945",
		Cyan:      "#8ec07c",
		Orange:    "#fe8019",
		Indigo:    "#83a598",
		Rose:      "#d3869b",
		Emerald:   "#b8bb26",
		Amber:     "#fabd2f",
	}
}

func MonokaiColors() ThemeColors {
	return ThemeColors{
		Bg:        "#272822",
		Surface:   "#383a30",
		Raised:    "#49483e",
		Fg:        "#f8f8f2",
		Highlight: "#a6e22e",
		Selected:  "#49483e",
		Accent:    "#f92672",
		Mono:      "#f8f8f2",
		Stack:     "#e6db74",
		Success:   "#a6e22e",
		Error:     "#f92672",
		Warning:   "#e6db74",
		Subtle:    "#75715e",
		Border:    "#49483e",
		Cyan:      "#66d9ef",
		Orange:    "#fd971f",
		Indigo:    "#ae81ff",
		Rose:      "#f92672",
		Emerald:   "#a6e22e",
		Amber:     "#e6db74",
	}
}

func OneDarkColors() ThemeColors {
	return ThemeColors{
		Bg:        "#282c34",
		Surface:   "#323842",
		Raised:    "#3e4452",
		Fg:        "#abb2bf",
		Highlight: "#61afef",
		Selected:  "#3e4452",
		Accent:    "#c678dd",
		Mono:      "#abb2bf",
		Stack:     "#e2c08d",
		Success:   "#98c379",
		Error:     "#e06c75",
		Warning:   "#d19a66",
		Subtle:    "#5c6370",
		Border:    "#3e4452",
		Cyan:      "#56b6c2",
		Orange:    "#d19a66",
		Indigo:    "#61afef",
		Rose:      "#c678dd",
		Emerald:   "#98c379",
		Amber:     "#e2c08d",
	}
}

func EmberColors() ThemeColors {
	return ThemeColors{
		Bg: "#1c1718", Surface: "#251e20", Raised: "#32272a", Fg: "#f2e9e3",
		Highlight: "#ffb86b", Selected: "#4a3630", Accent: "#f3a6d7", Mono: "#fff8f0",
		Stack: "#f6c177", Success: "#9ccf8a", Error: "#ec6a7a", Warning: "#f6c177",
		Subtle: "#c2aaa5", Border: "#654c4a", Cyan: "#79d8d0", Orange: "#ff9d66",
		Indigo: "#c4b5fd", Rose: "#f3a6d7", Emerald: "#9ccf8a", Amber: "#f6c177",
	}
}

func LightColors() ThemeColors {
	return ThemeColors{
		Bg: "#f5f7fb", Surface: "#edf1f7", Raised: "#ffffff", Fg: "#1d2735",
		Highlight: "#147cb8", Selected: "#dbeeff", Accent: "#7546b9", Mono: "#111827",
		Stack: "#a86000", Success: "#237a47", Error: "#c93d4d", Warning: "#a86000",
		Subtle: "#5c6c82", Border: "#c5d0df", Cyan: "#147cb8", Orange: "#b45309",
		Indigo: "#4f46e5", Rose: "#be3f7e", Emerald: "#237a47", Amber: "#a86000",
	}
}

func NewTheme(t Theme) ThemeColors {
	switch t {
	case ThemeTokyoNight:
		return TokyoNightColors()
	case ThemeDracula:
		return DraculaColors()
	case ThemeNord:
		return NordColors()
	case ThemeGruvbox:
		return GruvboxColors()
	case ThemeMonokai:
		return MonokaiColors()
	case ThemeOneDark:
		return OneDarkColors()
	case ThemeEmber:
		return EmberColors()
	case ThemeLight:
		return LightColors()
	default:
		return TokyoNightColors()
	}
}

func buildThemeStyles(t ThemeColors) styles {
	return styles{
		Header: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Mono)).
			Bold(true).
			Padding(0, 2),

		Subtitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Subtle)).
			PaddingLeft(1),

		Footer: lipgloss.NewStyle().
			Background(lipgloss.Color(t.Surface)).
			Foreground(lipgloss.Color(t.Subtle)).
			Padding(0, 1),

		ActiveTab: lipgloss.NewStyle().
			Background(lipgloss.Color(t.Raised)).
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true).
			Padding(0, 1).
			MarginRight(1),

		InactiveTab: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Subtle)).
			Padding(0, 1).
			MarginRight(1),

		BorderPanel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Border)).
			Padding(0, 0),

		FocusedPanel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Cyan)).
			Padding(0, 0),

		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Border)).
			Background(lipgloss.Color(t.Raised)).
			Padding(1, 2),

		Cursor: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true),

		ToastSuccess: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Success)).
			Background(lipgloss.Color(t.Raised)).
			Foreground(lipgloss.Color(t.Success)).
			Bold(true).
			Padding(0, 1),

		ToastWarning: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Warning)).
			Background(lipgloss.Color(t.Raised)).
			Foreground(lipgloss.Color(t.Warning)).
			Bold(true).
			Padding(0, 1),

		ToastError: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Error)).
			Background(lipgloss.Color(t.Raised)).
			Foreground(lipgloss.Color(t.Error)).
			Bold(true).
			Padding(0, 1),

		ToastInfo: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Cyan)).
			Background(lipgloss.Color(t.Raised)).
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true).
			Padding(0, 1),

		Title: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true),

		Highlight: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Cyan)),

		ListItem: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Fg)),

		SelectedListItem: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true),

		MultiSelectedMarker: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Success)).
			Bold(true),

		CPCategory: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Accent)).
			Bold(true),

		CPItem: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Fg)),

		CPSelected: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Cyan)).
			Bold(true),

		CPKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Accent)),

		InputLabel: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Accent)).
			Bold(true),

		InputFocused: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(t.Cyan)).
			Background(lipgloss.Color(t.Raised)).
			Padding(0, 1).
			Width(44).
			MarginLeft(2),

		InputUnfocused: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(t.Border)).
			Background(lipgloss.Color(t.Surface)).
			Padding(0, 1).
			Width(44).
			MarginLeft(2),

		Modal: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(t.Cyan)).
			Background(lipgloss.Color(t.Raised)).
			Padding(1, 2),

		SuccessBadge: lipgloss.NewStyle().
			Background(lipgloss.Color(t.Success)).
			Foreground(lipgloss.Color(t.Bg)).
			Bold(true).
			Padding(0, 1),

		WarningBadge: lipgloss.NewStyle().
			Background(lipgloss.Color(t.Warning)).
			Foreground(lipgloss.Color(t.Bg)).
			Bold(true).
			Padding(0, 1),

		ErrorBadge: lipgloss.NewStyle().
			Background(lipgloss.Color(t.Error)).
			Foreground(lipgloss.Color(t.Bg)).
			Bold(true).
			Padding(0, 1),

		InfoText: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Subtle)),

		BrandMono: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Mono)).
			Bold(true),

		BrandStack: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Stack)).
			Bold(true),

		FooterKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Accent)).
			Bold(true),

		FooterAction: lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.Fg)),
	}
}

func (m *Model) buildStyles(t ThemeColors) styles {
	return buildThemeStyles(t)
}

func availableThemes() []Theme {
	return []Theme{
		ThemeDark,
		ThemeDracula,
		ThemeNord,
		ThemeGruvbox,
		ThemeMonokai,
		ThemeOneDark,
		ThemeEmber,
		ThemeLight,
	}
}

func themeLabel(t Theme) string {
	switch t {
	case ThemeDracula:
		return "Dracula"
	case ThemeNord:
		return "Nord"
	case ThemeGruvbox:
		return "Gruvbox"
	case ThemeMonokai:
		return "Monokai"
	case ThemeOneDark:
		return "One Dark"
	case ThemeEmber:
		return "Ember"
	case ThemeLight:
		return "Light"
	default:
		return "Tokyo Night"
	}
}

func normalizeTheme(t Theme) Theme {
	if t == ThemeTokyoNight {
		return ThemeDark
	}
	for _, candidate := range availableThemes() {
		if t == candidate {
			return candidate
		}
	}
	return ThemeDark
}

func (m *Model) ApplyTheme(t Theme) {
	t = normalizeTheme(t)
	if m.config != nil {
		m.config.Theme = string(t)
	}
	m.styles = m.buildStyles(NewTheme(t))
	m.commandPaletteInput.PromptStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.themeColors().Accent)).
		Bold(true)
}

func (m Model) themeColors() ThemeColors {
	return NewTheme(m.currentTheme())
}

func (m Model) currentTheme() Theme {
	if m.config != nil {
		return normalizeTheme(Theme(m.config.Theme))
	}
	return ThemeDark
}

func (m *Model) cycleTheme() Theme {
	current := m.currentTheme()
	themes := availableThemes()
	for i, theme := range themes {
		if theme == current {
			next := themes[(i+1)%len(themes)]
			m.ApplyTheme(next)
			return next
		}
	}
	m.ApplyTheme(ThemeDark)
	return ThemeDark
}
