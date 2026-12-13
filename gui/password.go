package main

import (
	"strings"

	"github.com/pwiecz/go-fltk"
)

// askPassword is the wizard's own prompt for the administrator password, for a desktop that has no polkit agent to
// ask (a minimal window manager, a container, a remote session). It returns ok=false when the person cancels. It runs
// its own small window and waits for it, so call it from the main loop but not from inside a widget's callback.
func (a *app) askPassword(message string) (string, bool) {
	const w, h = 440, 190
	win := fltk.NewWindow(w, h, a.d.Name+" needs permission")
	win.SetXClass(strings.ReplaceAll(a.d.Name, " ", "") + "Password")
	win.SetColor(a.p.bg)
	msg := canvas(24, 18, w-48, 56, func(x, y, ww, hh int) {
		fill_(x, y, ww, hh, a.p.bg)
		text(message, x, y, ww, hh, fltk.HELVETICA, 14, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
	})
	_ = msg
	in := fltk.NewSecretInput(24, 84, w-48, 34)
	a.styleInput(&in.Input)
	var result string
	ok, done := false, false
	finish := func(accept bool) {
		result, ok, done = in.Value(), accept, true
		win.Hide()
	}
	in.SetCallbackCondition(fltk.WhenEnterKey)
	in.SetCallback(func() { finish(true) })
	newButton(a.p, w-24-112*2-10, h-24-38, 112, 38, "Cancel", false, func() { finish(false) })
	newButton(a.p, w-24-112, h-24-38, 112, 38, "Continue", true, func() { finish(true) })
	win.End()
	win.SetModal()
	win.SetCallback(func() { finish(false) })
	win.Show()
	in.TakeFocus()
	for !done {
		fltk.Wait(0.05)
	}
	return result, ok
}
