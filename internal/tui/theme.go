package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type theme struct {
	accent, bg, text, dim, ok, bad lipgloss.Color
}

func newTheme(accent string) theme {
	if accent == "" {
		accent = "#2DD4D4"
	}
	return theme{
		accent: lipgloss.Color(accent),
		bg:     lipgloss.Color("#0B1220"),
		text:   lipgloss.Color("#E6EDF3"),
		dim:    lipgloss.Color("#7D8A99"),
		ok:     lipgloss.Color("#3FB950"),
		bad:    lipgloss.Color("#F85149"),
	}
}

type styles struct {
	header, title, version, sidebar, step, stepOn, stepDone, body, h1, sub,
	row, rowOn, dim, locked, ok, bad, footer, key, box, button lipgloss.Style
}

func (t theme) styles() styles {
	return styles{
		header:   lipgloss.NewStyle().Background(t.accent).Foreground(lipgloss.Color("#04121A")).Bold(true).Padding(0, 1),
		title:    lipgloss.NewStyle().Bold(true),
		version:  lipgloss.NewStyle(),
		sidebar:  lipgloss.NewStyle().Padding(1, 2).BorderRight(true).BorderStyle(lipgloss.Border{Right: g.rule}).BorderForeground(t.dim),
		step:     lipgloss.NewStyle().Foreground(t.dim),
		stepOn:   lipgloss.NewStyle().Foreground(t.accent).Bold(true),
		stepDone: lipgloss.NewStyle().Foreground(t.text),
		body:     lipgloss.NewStyle().Padding(1, 2),
		h1:       lipgloss.NewStyle().Foreground(t.accent).Bold(true),
		sub:      lipgloss.NewStyle().Foreground(t.dim),
		row:      lipgloss.NewStyle(),
		rowOn:    lipgloss.NewStyle().Foreground(lipgloss.Color("#04121A")).Background(t.accent),
		dim:      lipgloss.NewStyle().Foreground(t.dim),
		locked:   lipgloss.NewStyle().Foreground(t.dim).Italic(true),
		ok:       lipgloss.NewStyle().Foreground(t.ok).Bold(true),
		bad:      lipgloss.NewStyle().Foreground(t.bad).Bold(true),
		footer:   lipgloss.NewStyle().Foreground(t.dim).Padding(0, 1),
		key:      lipgloss.NewStyle().Foreground(t.accent).Bold(true),
		box:      lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.dim).Padding(0, 1),
		button:   lipgloss.NewStyle().Foreground(lipgloss.Color("#04121A")).Background(t.accent).Bold(true).Padding(0, 2),
	}
}

// glyphs are the drawing characters. A terminal whose locale is not UTF-8 would
// show the Unicode ones as garbage, so it gets plain ASCII.
type glyphs struct {
	done, cur, todo, open, shut, full, empty, dash, bullet, ellipsis, rule string
}

var unicodeGlyphs = glyphs{"✓", "▶", "○", "▾", "▸", "█", "░", "—", "›", "…", "│"}
var asciiGlyphs = glyphs{"+", ">", "o", "v", ">", "#", "-", "-", ">", "...", "|"}

var g = unicodeGlyphs

// UseASCII switches to plain ASCII drawing characters when the locale is not UTF-8.
func chooseGlyphs(env func(string) string) {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := env(k); v != "" {
			l := strings.ToLower(v)
			if strings.Contains(l, "utf-8") || strings.Contains(l, "utf8") {
				g = unicodeGlyphs
			} else {
				g = asciiGlyphs
			}
			return
		}
	}
	g = asciiGlyphs
}
