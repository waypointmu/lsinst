package main

import (
	"github.com/pwiecz/go-fltk"

	"github.com/waypointmu/lsinst/internal/uistate"
)

func text(s string, x, y, w, h int, font fltk.Font, size int, c fltk.Color, align fltk.Align) {
	fltk.SetDrawColor(c)
	fltk.SetDrawFont(font, size)
	fltk.Draw(s, x, y, w, h, align)
}

func fill(x, y, w, h int, c fltk.Color) { fltk.DrawRectfWithColor(x, y, w, h, c) }

func inside(w *fltk.Box) bool {
	x, y := fltk.EventX(), fltk.EventY()
	return x >= w.X() && x < w.X()+w.W() && y >= w.Y() && y < w.Y()+w.H()
}

// canvas is a box drawn by a function.
func canvas(x, y, w, h int, draw func(x, y, w, h int)) *fltk.Box {
	b := fltk.NewBox(fltk.NO_BOX, x, y, w, h)
	b.SetDrawHandler(func(func()) { draw(b.X(), b.Y(), b.W(), b.H()) })
	return b
}

// button is a flat button; the primary one is filled with the accent.
type button struct {
	*fltk.Box
	p       palette
	label   string
	primary bool
	hover   bool
	down    bool
	off     bool
	click   func()
}

func newButton(p palette, x, y, w, h int, label string, primary bool, click func()) *button {
	b := &button{Box: fltk.NewBox(fltk.NO_BOX, x, y, w, h), p: p, label: label, primary: primary, click: click}
	b.SetDrawHandler(func(func()) { b.draw() })
	b.SetEventHandler(func(ev fltk.Event) bool {
		if b.off {
			return false
		}
		switch ev {
		case fltk.ENTER:
			b.hover = true
			b.Redraw()
			return true
		case fltk.LEAVE:
			b.hover, b.down = false, false
			b.Redraw()
			return true
		case fltk.PUSH:
			b.down = true
			b.Redraw()
			return true
		case fltk.RELEASE:
			was := b.down
			b.down = false
			b.Redraw()
			if was && inside(b.Box) && b.click != nil {
				b.click()
			}
			return true
		}
		return false
	})
	return b
}

func (b *button) set(label string, enabled bool) {
	b.label, b.off = label, !enabled
	b.Redraw()
}

func (b *button) draw() {
	x, y, w, h := b.X(), b.Y(), b.W(), b.H()
	fill(x, y, w, h, b.p.bg)
	bg, fg, edge := b.p.panel, b.p.text, b.p.border
	if b.primary {
		bg, fg, edge = b.p.accent, b.p.accentInk, b.p.accent
		if b.hover {
			bg = b.p.tint(b.p.accent, -0.0)
		}
	} else if b.hover {
		bg, edge = b.p.panelHi, b.p.accent
	}
	if b.down {
		bg = b.p.tint(bg, 0.0)
	}
	if b.off {
		bg, fg, edge = b.p.bg, b.p.faint, b.p.border
	}
	fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, h, edge)
	if !b.primary || b.off {
		fltk.DrawBox(fltk.RFLAT_BOX, x+1, y+1, w-2, h-2, bg)
	} else if b.hover || b.down {
		fltk.DrawBox(fltk.RFLAT_BOX, x+1, y+1, w-2, h-2, lighten(b.p.accent, 0.12))
	}
	text(b.label, x, y, w, h, fltk.HELVETICA_BOLD, 14, fg, fltk.ALIGN_CENTER)
}

func lighten(c fltk.Color, amount float64) fltk.Color {
	r, g, b := float64(uint8(c>>24)), float64(uint8(c>>16)), float64(uint8(c>>8))
	mix := func(v float64) uint8 { return uint8(v + (255-v)*amount) }
	return fltk.ColorFromRgb(mix(r), mix(g), mix(b))
}

// check draws a checkbox, or a radio dot, with a label.
func drawCheck(p palette, x, y, size int, state int, radio bool, dim bool) {
	edge := p.dim
	if state > 0 {
		edge = p.accent
	}
	if dim {
		edge = p.faint
	}
	if radio {
		fltk.SetDrawColor(edge)
		fltk.DrawPie(x, y, size, size, 0, 360)
		fltk.SetDrawColor(p.bg)
		fltk.DrawPie(x+2, y+2, size-4, size-4, 0, 360)
		if state > 0 {
			fltk.SetDrawColor(p.accent)
			fltk.DrawPie(x+5, y+5, size-10, size-10, 0, 360)
		}
		return
	}
	fltk.DrawBox(fltk.RFLAT_BOX, x, y, size, size, edge)
	if state > 0 && !dim {
		fltk.DrawBox(fltk.RFLAT_BOX, x, y, size, size, p.accent)
	} else {
		fltk.DrawBox(fltk.RFLAT_BOX, x+2, y+2, size-4, size-4, p.bg)
	}
	ink := p.accentInk
	if dim {
		ink = p.faint
	}
	switch state {
	case 2:
		fltk.SetDrawColor(ink)
		fltk.SetLineStyle(fltk.SOLID, 2)
		fltk.DrawLine2(x+4, y+size/2, x+size/2-1, y+size-5, x+size-4, y+4)
		fltk.SetLineStyle(fltk.SOLID, 0)
	case 1:
		fill(x+5, y+size/2-1, size-10, 3, ink)
	}
}

// toggle is a checkbox or radio button with a label and optional detail line.
type toggle struct {
	*fltk.Box
	p      palette
	label  string
	detail string
	radio  bool
	on     bool
	hover  bool
	change func(bool)
}

func newToggle(p palette, x, y, w, h int, label, detail string, radio bool, on bool, change func(bool)) *toggle {
	t := &toggle{Box: fltk.NewBox(fltk.NO_BOX, x, y, w, h), p: p, label: label, detail: detail, radio: radio, on: on, change: change}
	t.SetDrawHandler(func(func()) { t.draw() })
	t.SetEventHandler(func(ev fltk.Event) bool {
		switch ev {
		case fltk.ENTER:
			t.hover = true
			t.Redraw()
			return true
		case fltk.LEAVE:
			t.hover = false
			t.Redraw()
			return true
		case fltk.PUSH:
			return true
		case fltk.RELEASE:
			if inside(t.Box) {
				if t.radio {
					if !t.on {
						t.on = true
						t.change(true)
					}
				} else {
					t.on = !t.on
					t.change(t.on)
				}
				t.Redraw()
			}
			return true
		}
		return false
	})
	return t
}

func (t *toggle) draw() {
	x, y, w, h := t.X(), t.Y(), t.W(), t.H()
	fill(x, y, w, h, t.p.bg)
	state := 0
	if t.on {
		state = 2
	}
	cy := y + 6
	if t.detail == "" {
		cy = y + (h-20)/2
	}
	drawCheck(t.p, x, cy, 20, state, t.radio, false)
	c := t.p.text
	if t.hover {
		c = lighten(c, 0.3)
	}
	text(t.label, x+32, y+4, w-32, 22, fltk.HELVETICA, 15, c, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	if t.detail != "" {
		text(t.detail, x+32, y+27, w-32, h-27, fltk.HELVETICA, 13, t.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
	}
}

func (t *toggle) set(on bool) { t.on = on; t.Redraw() }

// card is a selectable panel used for the "install for" choice.
type card struct {
	*fltk.Box
	p          palette
	title, sub string
	on, hover  bool
	pick       func()
}

func newCard(p palette, x, y, w, h int, title, sub string, on bool, pick func()) *card {
	c := &card{Box: fltk.NewBox(fltk.NO_BOX, x, y, w, h), p: p, title: title, sub: sub, on: on, pick: pick}
	c.SetDrawHandler(func(func()) { c.draw() })
	c.SetEventHandler(func(ev fltk.Event) bool {
		switch ev {
		case fltk.ENTER:
			c.hover = true
			c.Redraw()
			return true
		case fltk.LEAVE:
			c.hover = false
			c.Redraw()
			return true
		case fltk.PUSH:
			return true
		case fltk.RELEASE:
			if inside(c.Box) {
				c.pick()
			}
			return true
		}
		return false
	})
	return c
}

func (c *card) draw() {
	x, y, w, h := c.X(), c.Y(), c.W(), c.H()
	fill(x, y, w, h, c.p.bg)
	edge, bg := c.p.border, c.p.panel
	if c.on {
		edge, bg = c.p.accent, c.p.tint(c.p.panel, 0.10)
	} else if c.hover {
		edge = c.p.dim
	}
	fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, h, edge)
	fltk.DrawBox(fltk.RFLAT_BOX, x+2, y+2, w-4, h-4, bg)
	state := 0
	if c.on {
		state = 1
	}
	drawCheck(c.p, x+18, y+18, 22, state, true, false)
	text(c.title, x+54, y+14, w-70, 24, fltk.HELVETICA_BOLD, 16, c.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	text(c.sub, x+54, y+40, w-70, h-46, fltk.HELVETICA, 13, c.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
}

func (c *card) set(on bool) { c.on = on; c.Redraw() }

// bar is the overall progress bar.
type bar struct {
	*fltk.Box
	p     palette
	frac  float64
	label string
}

func newBar(p palette, x, y, w, h int) *bar {
	b := &bar{Box: fltk.NewBox(fltk.NO_BOX, x, y, w, h), p: p}
	b.SetDrawHandler(func(func()) {
		x, y, w, h := b.X(), b.Y(), b.W(), b.H()
		fill(x, y, w, h, b.p.bg)
		fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, h, b.p.panel)
		if f := int(float64(w) * b.frac); f > 6 {
			fltk.DrawBox(fltk.RFLAT_BOX, x, y, f, h, b.p.accent)
		}
		text(b.label, x, y, w, h, fltk.HELVETICA_BOLD, 12, b.p.text, fltk.ALIGN_CENTER)
	})
	return b
}

func (b *bar) set(frac float64, label string) {
	b.frac, b.label = frac, label
	b.Redraw()
}

// treeView is the component picker: a checkable tree with fold arrows, drawn by
// hand so it can match the rest of the wizard.
type treeView struct {
	*fltk.Box
	p        palette
	t        *uistate.Tree
	cursor   int
	top      int
	hover    int
	rowH     int
	onChange func()
}

func newTreeView(p palette, x, y, w, h int, t *uistate.Tree, onChange func()) *treeView {
	v := &treeView{Box: fltk.NewBox(fltk.NO_BOX, x, y, w, h), p: p, t: t, hover: -1, rowH: 34, onChange: onChange}
	v.SetDrawHandler(func(func()) { v.draw() })
	v.SetEventHandler(v.handle)
	return v
}

func (v *treeView) visible() int { return v.H() / v.rowH }

func (v *treeView) rowAt(y int) int {
	i := v.top + (y-v.Y())/v.rowH
	if i < 0 || i >= len(v.t.Rows) {
		return -1
	}
	return i
}

func (v *treeView) clamp() {
	if v.cursor >= len(v.t.Rows) {
		v.cursor = len(v.t.Rows) - 1
	}
	if v.cursor < 0 {
		v.cursor = 0
	}
	if v.cursor < v.top {
		v.top = v.cursor
	}
	if n := v.visible(); v.cursor >= v.top+n {
		v.top = v.cursor - n + 1
	}
	if max := len(v.t.Rows) - v.visible(); v.top > max {
		v.top = max
	}
	if v.top < 0 {
		v.top = 0
	}
}

func (v *treeView) handle(ev fltk.Event) bool {
	switch ev {
	case fltk.FOCUS, fltk.UNFOCUS:
		v.Redraw()
		return true
	case fltk.ENTER, fltk.LEAVE:
		v.hover = -1
		v.Redraw()
		return true
	case fltk.MOVE:
		if i := v.rowAt(fltk.EventY()); i != v.hover {
			v.hover = i
			v.Redraw()
		}
		return true
	case fltk.MOUSEWHEEL:
		v.top += fltk.EventDY()
		v.clamp()
		v.Redraw()
		return true
	case fltk.PUSH:
		v.TakeFocus()
		i := v.rowAt(fltk.EventY())
		if i < 0 {
			return true
		}
		v.cursor = i
		row := v.t.Rows[i]
		x := fltk.EventX() - v.X() - row.Indent*26
		switch {
		case row.Info.Group && x < 26:
			v.t.Fold(i, !v.t.Collapsed[row.Info.ID])
		default:
			v.t.Toggle(i)
		}
		v.clamp()
		v.Redraw()
		v.onChange()
		return true
	case fltk.RELEASE:
		return true
	case fltk.KEYDOWN:
		return v.key(fltk.EventKey())
	}
	return false
}

func (v *treeView) key(k int) bool {
	switch k {
	case keyUp:
		v.cursor--
	case keyDown:
		v.cursor++
	case keyHome:
		v.cursor = 0
	case keyEnd:
		v.cursor = len(v.t.Rows) - 1
	case keyPgUp:
		v.cursor -= v.visible()
	case keyPgDn:
		v.cursor += v.visible()
	case keySpace:
		v.t.Toggle(v.cursor)
	case keyLeft:
		v.t.Fold(v.cursor, true)
	case keyRight:
		v.t.Fold(v.cursor, false)
	default:
		return false
	}
	v.clamp()
	v.Redraw()
	v.onChange()
	return true
}

func (v *treeView) draw() {
	x, y, w, h := v.X(), v.Y(), v.W(), v.H()
	fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, h, v.p.border)
	fltk.DrawBox(fltk.RFLAT_BOX, x+1, y+1, w-2, h-2, v.p.panel)
	fltk.PushClip(x+1, y+1, w-2, h-2)
	defer fltk.PopClip()
	for i := v.top; i < len(v.t.Rows) && (i-v.top)*v.rowH < h; i++ {
		r := v.t.Rows[i]
		ry := y + (i-v.top)*v.rowH
		switch {
		case i == v.cursor && v.HasFocus():
			fill(x+1, ry, w-2, v.rowH, v.p.tint(v.p.panel, 0.22))
		case i == v.cursor:
			fill(x+1, ry, w-2, v.rowH, v.p.panelHi)
		case i == v.hover:
			fill(x+1, ry, w-2, v.rowH, v.p.panelHi)
		}
		ix := x + 12 + r.Indent*26
		if r.Info.Group {
			ax := ix
			fltk.SetDrawColor(v.p.dim)
			if v.t.Collapsed[r.Info.ID] {
				fltk.DrawPolygon(ax+4, ry+11, ax+4, ry+23, ax+11, ry+17)
			} else {
				fltk.DrawPolygon(ax+2, ry+14, ax+14, ry+14, ax+8, ry+21)
			}
			ix += 22
		} else if r.Indent > 0 || true {
			ix += 0
		}
		note := v.t.Note(r.Info)
		dim := r.Info.Unavailable != "" || (note != "" && !r.Info.Group)
		drawCheck(v.p, ix, ry+7, 20, v.t.State(r.Info), false, dim)
		c, font := v.p.text, fltk.HELVETICA
		if r.Info.Group {
			font = fltk.HELVETICA_BOLD
		}
		if dim {
			c = v.p.faint
			if r.Info.Unavailable == "" {
				c = v.p.dim
			}
		}
		text(r.Info.Title, ix+30, ry, w-ix-30, v.rowH, font, 15, c, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		if note != "" && !r.Info.Group {
			nw, _ := fltk.MeasureText(note, false)
			fltk.SetDrawFont(fltk.HELVETICA_ITALIC, 12)
			nw, _ = fltk.MeasureText(note, false)
			text(note, x+w-nw-18, ry, nw+8, v.rowH, fltk.HELVETICA_ITALIC, 12, v.p.faint, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		}
	}
	if n := len(v.t.Rows); n > v.visible() {
		track := h - 8
		th := track * v.visible() / n
		if th < 24 {
			th = 24
		}
		ty := y + 4 + (track-th)*v.top/(n-v.visible())
		fltk.DrawBox(fltk.RFLAT_BOX, x+w-8, ty, 4, th, v.p.border)
	}
}
