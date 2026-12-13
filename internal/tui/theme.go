package tui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Theme is a semantic palette. Views never name a colour directly.
type Theme struct {
	Name    string
	Bg      lipgloss.Color
	Surface lipgloss.Color
	Border  lipgloss.Color
	Text    lipgloss.Color
	Dim     lipgloss.Color
	Muted   lipgloss.Color
	Primary lipgloss.Color
	Accent  lipgloss.Color
	Success lipgloss.Color
	Warn    lipgloss.Color
	Err     lipgloss.Color
}

// Themes is the cycle order for the theme picker.
var Themes = []Theme{
	{
		Name: "mocha", Bg: "#1e1e2e", Surface: "#313244", Border: "#45475a",
		Text: "#cdd6f4", Dim: "#a6adc8", Muted: "#6c7086",
		Primary: "#cba6f7", Accent: "#89b4fa", Success: "#a6e3a1", Warn: "#f9e2af", Err: "#f38ba8",
	},
	{
		Name: "nord", Bg: "#2e3440", Surface: "#3b4252", Border: "#4c566a",
		Text: "#eceff4", Dim: "#a3abbd", Muted: "#616e88",
		Primary: "#b48ead", Accent: "#88c0d0", Success: "#a3be8c", Warn: "#ebcb8b", Err: "#bf616a",
	},
	{
		Name: "dracula", Bg: "#282a36", Surface: "#44475a", Border: "#6272a4",
		Text: "#f8f8f2", Dim: "#b0b4c8", Muted: "#6272a4",
		Primary: "#bd93f9", Accent: "#8be9fd", Success: "#50fa7b", Warn: "#f1fa8c", Err: "#ff5555",
	},
	{
		Name: "rosepine", Bg: "#191724", Surface: "#26233a", Border: "#403d52",
		Text: "#e0def4", Dim: "#908caa", Muted: "#6e6a86",
		Primary: "#c4a7e7", Accent: "#9ccfd8", Success: "#31748f", Warn: "#f6c177", Err: "#eb6f92",
	},
	{
		Name: "latte", Bg: "#eff1f5", Surface: "#e6e9ef", Border: "#bcc0cc",
		Text: "#4c4f69", Dim: "#6c6f85", Muted: "#9ca0b0",
		Primary: "#8839ef", Accent: "#1e66f5", Success: "#40a02b", Warn: "#df8e1d", Err: "#d20f39",
	},
	{
		// Phosphor green on black. No accent hue: the whole screen is the one
		// signal colour, so failures read by brightness instead of hue.
		Name: "hacker", Bg: "#050805", Surface: "#0b140b", Border: "#1d3a1d",
		Text: "#9dff9d", Dim: "#4c9a4c", Muted: "#2f6b2f",
		Primary: "#00ff66", Accent: "#66ffb2", Success: "#00ff66", Warn: "#d7ff3f", Err: "#ff4d4d",
	},
	{
		// Amber CRT, the other terminal.
		Name: "amber", Bg: "#0a0700", Surface: "#171000", Border: "#4a3300",
		Text: "#ffc061", Dim: "#b8873a", Muted: "#7a5210",
		Primary: "#ffb000", Accent: "#ffd280", Success: "#ffb000", Warn: "#ffe066", Err: "#ff6b3d",
	},
	{
		Name: "macchiato", Bg: "#24273a", Surface: "#363a4f", Border: "#494d64",
		Text: "#cad3f5", Dim: "#a5adcb", Muted: "#6e738d",
		Primary: "#c6a0f6", Accent: "#8aadf4", Success: "#a6da95", Warn: "#eed49f", Err: "#ed8796",
	},
	{
		Name: "tokyo", Bg: "#1a1b26", Surface: "#24283b", Border: "#414868",
		Text: "#c0caf5", Dim: "#9aa5ce", Muted: "#565f89",
		Primary: "#bb9af7", Accent: "#7aa2f7", Success: "#9ece6a", Warn: "#e0af68", Err: "#f7768e",
	},
	{
		Name: "kanagawa", Bg: "#1f1f28", Surface: "#2a2a37", Border: "#363646",
		Text: "#dcd7ba", Dim: "#c8c093", Muted: "#727169",
		Primary: "#7e9cd8", Accent: "#7fb4ca", Success: "#98bb6c", Warn: "#e6c384", Err: "#e82424",
	},
	{
		Name: "everforest", Bg: "#2b3339", Surface: "#323c41", Border: "#475258",
		Text: "#d3c6aa", Dim: "#9da9a0", Muted: "#7a8478",
		Primary: "#a7c080", Accent: "#7fbbb3", Success: "#a7c080", Warn: "#dbbc7f", Err: "#e67e80",
	},
	{
		Name: "solarized", Bg: "#002b36", Surface: "#073642", Border: "#586e75",
		Text: "#93a1a1", Dim: "#839496", Muted: "#657b83",
		Primary: "#268bd2", Accent: "#2aa198", Success: "#859900", Warn: "#b58900", Err: "#dc322f",
	},
	{
		Name: "onedark", Bg: "#282c34", Surface: "#333842", Border: "#4b5263",
		Text: "#abb2bf", Dim: "#9aa1ad", Muted: "#5c6370",
		Primary: "#c678dd", Accent: "#61afef", Success: "#98c379", Warn: "#e5c07b", Err: "#e06c75",
	},
	{
		Name: "synthwave", Bg: "#1a0033", Surface: "#2d1155", Border: "#5a2a8a",
		Text: "#ffd9f0", Dim: "#c9a0dc", Muted: "#8a5fa0",
		Primary: "#ff2e97", Accent: "#00e5ff", Success: "#39ff14", Warn: "#ffd319", Err: "#ff3864",
	},
	{
		// No hue at all: state is carried by weight and the labels themselves.
		Name: "mono", Bg: "#101010", Surface: "#1c1c1c", Border: "#3a3a3a",
		Text: "#e8e8e8", Dim: "#a8a8a8", Muted: "#6a6a6a",
		Primary: "#ffffff", Accent: "#d8d8d8", Success: "#e8e8e8", Warn: "#b0b0b0", Err: "#ffffff",
	},
}

func init() {
	if os.Getenv("NO_COLOR") != "" {
		lipgloss.SetColorProfile(termenv.Ascii)
		return
	}
	term := strings.ToLower(os.Getenv("TERM"))
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	switch {
	case ct == "truecolor" || ct == "24bit",
		os.Getenv("TERMUX_VERSION") != "",
		strings.Contains(term, "kitty"),
		strings.Contains(term, "ghostty"),
		strings.Contains(term, "foot"):
		lipgloss.SetColorProfile(termenv.TrueColor)
	}
}

// ThemeIndex resolves a name, falling back to the first theme.
func ThemeIndex(name string) int {
	name = strings.ToLower(strings.TrimSpace(name))
	for i, t := range Themes {
		if t.Name == name {
			return i
		}
	}
	return 0
}

// Styles is every style the views need, derived from one Theme.
type Styles struct {
	T Theme

	Text, Dim, Muted, Ok, Bad, Warn, Primary, Accent lipgloss.Style
	Title, Label, Hint                               lipgloss.Style

	Header, HeaderBrand, HeaderRight lipgloss.Style
	Nav, NavOn, NavOff               lipgloss.Style

	Border, BorderFocus lipgloss.Style
	Field               lipgloss.Style

	Chip, ChipOn, Btn, BtnOn, BtnDanger lipgloss.Style

	Head, Sel lipgloss.Style

	ModalBox, ModalTitle, ModalItem, ModalItemOn lipgloss.Style
}

// NewStyles builds the style table for a theme.
func NewStyles(t Theme) *Styles {
	s := &Styles{T: t}
	s.Text = lipgloss.NewStyle().Foreground(t.Text)
	s.Dim = lipgloss.NewStyle().Foreground(t.Dim)
	s.Muted = lipgloss.NewStyle().Foreground(t.Muted)
	s.Ok = lipgloss.NewStyle().Foreground(t.Success)
	s.Bad = lipgloss.NewStyle().Foreground(t.Err)
	s.Warn = lipgloss.NewStyle().Foreground(t.Warn)
	s.Primary = lipgloss.NewStyle().Foreground(t.Primary)
	s.Accent = lipgloss.NewStyle().Foreground(t.Accent)
	s.Title = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	s.Label = lipgloss.NewStyle().Foreground(t.Dim).Bold(true)
	s.Hint = lipgloss.NewStyle().Foreground(t.Muted)

	s.Header = lipgloss.NewStyle().Background(t.Surface)
	s.HeaderBrand = lipgloss.NewStyle().Background(t.Surface).Foreground(t.Primary).Bold(true)
	s.HeaderRight = lipgloss.NewStyle().Background(t.Surface).Foreground(t.Dim)
	s.Nav = lipgloss.NewStyle().Background(t.Surface)
	s.NavOn = lipgloss.NewStyle().Background(t.Primary).Foreground(t.Bg).Bold(true)
	s.NavOff = lipgloss.NewStyle().Background(t.Surface).Foreground(t.Dim)

	s.Border = lipgloss.NewStyle().Foreground(t.Border)
	s.BorderFocus = lipgloss.NewStyle().Foreground(t.Primary)
	s.Field = lipgloss.NewStyle().Foreground(t.Text)

	s.Chip = lipgloss.NewStyle().Foreground(t.Dim)
	s.ChipOn = lipgloss.NewStyle().Background(t.Primary).Foreground(t.Bg).Bold(true)
	s.Btn = lipgloss.NewStyle().Foreground(t.Accent)
	s.BtnOn = lipgloss.NewStyle().Background(t.Primary).Foreground(t.Bg).Bold(true)
	s.BtnDanger = lipgloss.NewStyle().Background(t.Err).Foreground(t.Bg).Bold(true)

	s.Head = lipgloss.NewStyle().Foreground(t.Muted).Bold(true)
	s.Sel = lipgloss.NewStyle().Background(t.Surface).Foreground(t.Text)

	s.ModalBox = lipgloss.NewStyle().Foreground(t.Primary)
	s.ModalTitle = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	s.ModalItem = lipgloss.NewStyle().Foreground(t.Text)
	s.ModalItemOn = lipgloss.NewStyle().Background(t.Primary).Foreground(t.Bg).Bold(true)
	return s
}

func themeFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "laudale", "theme")
}

// LoadThemeName returns the last theme picked, or "" if none was saved.
func LoadThemeName() string {
	p := themeFile()
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// SaveThemeName remembers the theme across runs. Failure is not fatal.
func SaveThemeName(name string) {
	p := themeFile()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p, []byte(name), 0o644)
}
