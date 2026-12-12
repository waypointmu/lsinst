package main

import (
	"strconv"
	"strings"

	"github.com/pwiecz/go-fltk"
)

type palette struct {
	bg, sidebar, panel, panelHi, border fltk.Color
	text, dim, faint, accent, accentInk fltk.Color
	ok, bad, warn                       fltk.Color
	accentR, accentG, accentB           uint8
}

func rgb(hex string, def string) (uint8, uint8, uint8) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		h = strings.TrimPrefix(def, "#")
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		v, _ = strconv.ParseUint(strings.TrimPrefix(def, "#"), 16, 32)
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}

func col(hex string) fltk.Color {
	r, g, b := rgb(hex, "#000000")
	return fltk.ColorFromRgb(r, g, b)
}

// newPalette builds the dark theme around the product's accent colour.
func newPalette(accent, background string) palette {
	ar, ag, ab := rgb(accent, "#2DD4D4")
	bg := background
	if bg == "" {
		bg = "#0B1220"
	}
	p := palette{
		bg:      col(bg),
		sidebar: col("#080D18"),
		panel:   col("#111B2E"),
		panelHi: col("#18253D"),
		border:  col("#1F2D47"),
		text:    col("#E6EDF3"),
		dim:     col("#8A98AB"),
		faint:   col("#55647A"),
		accent:  fltk.ColorFromRgb(ar, ag, ab),
		ok:      col("#3FB950"),
		bad:     col("#F85149"),
		warn:    col("#F5A623"),
		accentR: ar, accentG: ag, accentB: ab,
	}
	// dark text on the accent, unless the accent itself is dark
	if lum(ar, ag, ab) < 110 {
		p.accentInk = col("#FFFFFF")
	} else {
		p.accentInk = col("#04121A")
	}
	return p
}

func lum(r, g, b uint8) float64 {
	return 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
}

// tint blends the accent into the background by amount (0..1).
func (p palette) tint(bg fltk.Color, amount float64) fltk.Color {
	br, bgc, bb := uint8(bg>>24), uint8(bg>>16), uint8(bg>>8)
	mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-amount) + float64(b)*amount) }
	return fltk.ColorFromRgb(mix(br, p.accentR), mix(bgc, p.accentG), mix(bb, p.accentB))
}

func (p palette) install() {
	r, g, b := uint8(p.bg>>24), uint8(p.bg>>16), uint8(p.bg>>8)
	fltk.SetScheme("gtk+")
	fltk.SetBackgroundColor(r, g, b)
	pr, pg, pb := uint8(p.panel>>24), uint8(p.panel>>16), uint8(p.panel>>8)
	fltk.SetBackground2Color(pr, pg, pb)
	tr, tg, tb := uint8(p.text>>24), uint8(p.text>>16), uint8(p.text>>8)
	fltk.SetForegroundColor(tr, tg, tb)
}

const (
	winW, winH = 940, 660
	sideW      = 250
	footerH    = 76
	headerH    = 104
	contentX   = sideW + 40
	contentW   = winW - sideW - 80
	contentY   = headerH + 4
	contentH   = winH - headerH - footerH - 12
)

const (
	keyUp, keyDown, keyLeft, keyRight = 0xff52, 0xff54, 0xff51, 0xff53
	keyEnter, keyKPEnter, keyEsc      = 0xff0d, 0xff8d, 0xff1b
	keyHome, keyEnd, keyPgUp, keyPgDn = 0xff50, 0xff57, 0xff55, 0xff56
	keySpace, keyTab, keyBack         = 0x20, 0xff09, 0xff08
)
