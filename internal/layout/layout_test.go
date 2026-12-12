package layout

import "testing"

func TestXDGDefaults(t *testing.T) {
	got, err := Resolve(Inputs{Kind: XDG, App: "myapp", UserHome: "/home/u"})
	if err != nil {
		t.Fatal(err)
	}
	want := Layout{
		Kind:   XDG,
		Prefix: "/home/u/.local",
		Bin:    "/home/u/.local/bin",
		Lib:    "/home/u/.local/share/myapp/lib",
		Data:   "/home/u/.local/share/myapp",
		Config: "/home/u/.config/myapp",
		State:  "/home/u/.local/state/myapp",
		Cache:  "/home/u/.cache/myapp",
		Opt:    "/home/u/.local/opt/myapp",
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestXDGEnvOverrides(t *testing.T) {
	got, err := Resolve(Inputs{
		Kind:     XDG,
		App:      "app",
		UserHome: "/home/u",
		Env: map[string]string{
			"XDG_BIN_HOME":    "/home/u/scripts",
			"XDG_DATA_HOME":   "/data",
			"XDG_CONFIG_HOME": "/cfg",
			"XDG_STATE_HOME":  "/state",
			"XDG_CACHE_HOME":  "/cache",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bin != "/home/u/scripts" || got.Data != "/data/app" || got.Config != "/cfg/app" ||
		got.State != "/state/app" || got.Cache != "/cache/app" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestHomeBin(t *testing.T) {
	got, err := Resolve(Inputs{
		Kind:     HomeBin,
		App:      "myapp",
		UserHome: "/home/u",
		AppHome:  "/home/u/.myapp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != HomeBin || got.Bin != "/home/u/bin" ||
		got.Lib != "/home/u/.myapp/lib" || got.Data != "/home/u/.myapp" ||
		got.Config != "/home/u/.myapp" || got.State != "/home/u/.myapp" ||
		got.Cache != "/home/u/.cache/myapp" || got.Prefix != "/home/u" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestOpt(t *testing.T) {
	got, err := Resolve(Inputs{Kind: Opt, App: "game", UserHome: "/home/u"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != Opt || got.Opt != "/home/u/.local/opt/game" || got.Bin != "/home/u/.local/bin" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestFHS(t *testing.T) {
	got, err := Resolve(Inputs{Kind: FHS, App: "app"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bin != "/usr/local/bin" || got.Data != "/usr/local/share/app" ||
		got.Config != "/usr/local/etc/app" || got.Lib != "/usr/local/lib/app" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestNative(t *testing.T) {
	got, err := Resolve(Inputs{Kind: Native, App: "app"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bin != "/usr/bin" || got.Data != "/usr/share/app" ||
		got.Config != "/etc/app" || got.Lib != "/usr/lib/app" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestStaged(t *testing.T) {
	got, err := Resolve(Inputs{Kind: Staged, App: "app", Root: "/tmp/root"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bin != "/tmp/root/bin" || got.Data != "/tmp/root/share/app" ||
		got.State != "/tmp/root/var/lib/app" || got.Prefix != "/tmp/root" {
		t.Fatalf("unexpected layout: %+v", got)
	}
}

func TestCustom(t *testing.T) {
	got, err := Resolve(Inputs{
		Kind:     Custom,
		App:      "app",
		UserHome: "/home/u",
		Overrides: Layout{
			Bin:  "/custom/bin",
			Data: "/custom/share/app",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != Custom || got.Bin != "/custom/bin" || got.Data != "/custom/share/app" {
		t.Fatalf("unexpected layout: %+v", got)
	}
	if got.Lib != "/home/u/.local/share/app/lib" {
		t.Fatalf("custom defaults were not applied: %+v", got)
	}
}

func TestOverridesAndPlaceholders(t *testing.T) {
	got, err := Resolve(Inputs{
		Kind:     XDG,
		App:      "app",
		UserHome: "/home/u",
		Overrides: Layout{
			Bin:  "{prefix}/bin",
			Data: "$HOME/data/{app}",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bin != "/home/u/.local/bin" {
		t.Fatalf("Bin = %q", got.Bin)
	}
	if got.Data != "/home/u/data/app" {
		t.Fatalf("Data = %q", got.Data)
	}
}

func TestRejectsUnsafe(t *testing.T) {
	tests := []Inputs{
		{Kind: XDG, App: "", UserHome: "/home/u"},
		{Kind: XDG, App: "../x", UserHome: "/home/u"},
		{Kind: XDG, App: "app", UserHome: "relative"},
		{Kind: XDG, App: "app", UserHome: "/home/u", Overrides: Layout{Bin: "relative"}},
		{Kind: XDG, App: "app", UserHome: "/home/u", Overrides: Layout{Bin: "/bad:path"}},
		{Kind: XDG, App: "app", UserHome: "/home/u", Overrides: Layout{Bin: "/a/../b"}},
		{Kind: Custom, App: "app", UserHome: "/home/u"},
		{Kind: Staged, App: "app"},
		{Kind: "unknown", App: "app", UserHome: "/home/u"},
	}
	for _, in := range tests {
		if _, err := Resolve(in); err == nil {
			t.Errorf("Resolve(%+v) succeeded, want error", in)
		}
	}
}
