package main

import "testing"

func TestParseChord(t *testing.T) {
	cases := []struct {
		in   string
		want Chord
	}{
		{"CapsLock", Chord{Key: 0x14}},
		{"capslock", Chord{Key: 0x14}},
		{"A", Chord{Key: 0x41}},
		{"F5", Chord{Key: 0x74}},
		{"Ctrl+S", Chord{Mods: ModCtrl, Key: 0x53}},
		{"ctrl+shift+s", Chord{Mods: ModCtrl | ModShift, Key: 0x53}},
		{"Ctrl", Chord{Key: 0x11}},
		{"Shift+Ctrl", Chord{Mods: ModShift, Key: 0x11}},
		{"Ctrl+Shift", Chord{Mods: ModCtrl, Key: 0x10}},
		{"Win+Space", Chord{Mods: ModWin, Key: 0x20}},
		{"Ctrl+Alt+Delete", Chord{Mods: ModCtrl | ModAlt, Key: 0x2E}},
		{"RightCtrl", Chord{Key: 0xA3}},
		{"LeftAlt+F4", Chord{Mods: ModAlt, Key: 0x73}},
	}
	for _, c := range cases {
		got, err := ParseChord(c.in)
		if err != nil {
			t.Fatalf("ParseChord(%q) errored: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseChord(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestParseChordErrors(t *testing.T) {
	for _, in := range []string{"", "   ", "A+B", "NotAKey", "Ctrl+", "+Ctrl", "Ctrl+Alt"} {
		if in == "Ctrl+Alt" {
			// "Ctrl+Alt" is a legitimate chord: hold Ctrl, press Alt.
			if _, err := ParseChord(in); err != nil {
				t.Errorf("ParseChord(%q) should parse, got %v", in, err)
			}
			continue
		}
		if _, err := ParseChord(in); err == nil {
			t.Errorf("ParseChord(%q) should have failed", in)
		}
	}
}

func TestChordString(t *testing.T) {
	cases := []struct{ in, want string }{
		{"CapsLock", "CapsLock"},
		{"ctrl+shift+s", "Ctrl+Shift+S"},
		{"Ctrl", "Ctrl"},
		{"win+space", "Win+Space"},
		{"Ctrl+Shift", "Ctrl+Shift"},
		{"RightCtrl", "RightCtrl"},
		{"Alt+F4", "Alt+F4"},
	}
	for _, c := range cases {
		ch, err := ParseChord(c.in)
		if err != nil {
			t.Fatalf("ParseChord(%q): %v", c.in, err)
		}
		if got := ch.String(); got != c.want {
			t.Errorf("String(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	names := []string{"CapsLock", "Ctrl+Q", "Alt+Tab", "Win+Space", "F13", "Num5", "Ctrl+Alt+Shift+Win+A", "Semicolon", "Quote"}
	for _, n := range names {
		ch, err := ParseChord(n)
		if err != nil {
			t.Fatalf("ParseChord(%q): %v", n, err)
		}
		again, err := ParseChord(ch.String())
		if err != nil {
			t.Fatalf("re-parse %q: %v", ch.String(), err)
		}
		if again != ch {
			t.Errorf("%q round-tripped to %q (%+v vs %+v)", n, ch.String(), ch, again)
		}
	}
}

func TestAppKey(t *testing.T) {
	cases := map[string]string{
		"":                            "",
		"chrome.exe":                  "chrome.exe",
		"Chrome":                      "chrome.exe",
		"C:\\Program Files\\a\\b.exe": "b.exe",
		"notepad.EXE":                 "notepad.exe",
	}
	for in, want := range cases {
		if got := appKey(in); got != want {
			t.Errorf("appKey(%q) = %q, want %q", in, got, want)
		}
	}
}
