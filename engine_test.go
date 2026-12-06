package main

import (
	"fmt"
	"strings"
	"testing"
)

type recInjector struct {
	log []string
}

func (r *recInjector) KeyDown(vk uint16) { r.log = append(r.log, fmt.Sprintf("down:%02X", vk)) }
func (r *recInjector) KeyUp(vk uint16)   { r.log = append(r.log, fmt.Sprintf("up:%02X", vk)) }

func (r *recInjector) take() []string {
	out := r.log
	r.log = nil
	return out
}

func newTestEngine(t *testing.T, rules ...Rule) (*Engine, *recInjector) {
	t.Helper()
	inj := &recInjector{}
	e := NewEngine(inj)
	idx, warns := Compile(rules)
	if len(warns) > 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	e.SetRules(idx)
	e.SetEnabled(true)
	return e, inj
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("injected %v, want %v", got, want)
	}
}

func TestKeyToKey(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Escape", Enabled: true})

	if !e.Handle(0x14, true, false, "notepad.exe") {
		t.Fatal("CapsLock down should be swallowed")
	}
	expect(t, inj.take(), "down:1B")

	if !e.Handle(0x14, false, false, "notepad.exe") {
		t.Fatal("CapsLock up should be swallowed")
	}
	expect(t, inj.take(), "up:1B")
}

func TestKeyToShortcut(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Ctrl+Shift+S", Enabled: true})

	e.Handle(0x14, true, false, "x.exe")
	expect(t, inj.take(), "down:11", "down:10", "down:53")
	e.Handle(0x14, false, false, "x.exe")
	expect(t, inj.take(), "up:53", "up:10", "up:11")
}

func TestShortcutToShortcut(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "Ctrl+Q", To: "Ctrl+W", Enabled: true})

	if e.Handle(0xA2, true, false, "x.exe") {
		t.Fatal("Ctrl down should pass through")
	}
	expect(t, inj.take())

	if !e.Handle(0x51, true, false, "x.exe") {
		t.Fatal("Ctrl+Q should be swallowed")
	}
	// Ctrl is already physically down, so only W is pressed.
	expect(t, inj.take(), "down:57")

	e.Handle(0x51, false, false, "x.exe")
	expect(t, inj.take(), "up:57")

	if e.Handle(0xA2, false, false, "x.exe") {
		t.Fatal("Ctrl up should pass through")
	}
	expect(t, inj.take())
}

func TestUnmatchedKeysPassThrough(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Escape", Enabled: true})
	if e.Handle(0x41, true, false, "x.exe") {
		t.Fatal("plain A should pass through")
	}
	if e.Handle(0x41, false, false, "x.exe") {
		t.Fatal("plain A up should pass through")
	}
	expect(t, inj.take())
}

func TestInjectedEventsIgnored(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Escape", Enabled: true})
	if e.Handle(0x14, true, true, "x.exe") {
		t.Fatal("injected event must not be swallowed")
	}
	expect(t, inj.take())
}

func TestAutoRepeat(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "A", Enabled: true})
	e.Handle(0x14, true, false, "x.exe")
	e.Handle(0x14, true, false, "x.exe")
	e.Handle(0x14, true, false, "x.exe")
	expect(t, inj.take(), "down:41", "down:41", "down:41")
	e.Handle(0x14, false, false, "x.exe")
	expect(t, inj.take(), "up:41")
}

func TestAutoRepeatWithModifiersDoesNotSpam(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Ctrl+S", Enabled: true})
	e.Handle(0x14, true, false, "x.exe")
	expect(t, inj.take(), "down:11", "down:53")
	e.Handle(0x14, true, false, "x.exe")
	expect(t, inj.take())
	e.Handle(0x14, false, false, "x.exe")
	expect(t, inj.take(), "up:53", "up:11")
}

func TestPerAppRule(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "Ctrl+D", To: "Escape", App: "chrome.exe", Enabled: true})

	e.Handle(0xA2, true, false, "notepad.exe")
	if e.Handle(0x44, true, false, "notepad.exe") {
		t.Fatal("rule scoped to chrome should not fire in notepad")
	}
	e.Handle(0x44, false, false, "notepad.exe")
	e.Handle(0xA2, false, false, "notepad.exe")
	expect(t, inj.take())

	e.Handle(0xA2, true, false, "chrome.exe")
	if !e.Handle(0x44, true, false, "chrome.exe") {
		t.Fatal("rule scoped to chrome should fire in chrome")
	}
	expect(t, inj.take(), "down:1B")
}

func TestAppRuleBeatsGlobalRule(t *testing.T) {
	e, inj := newTestEngine(t,
		Rule{ID: "g", From: "CapsLock", To: "A", Enabled: true},
		Rule{ID: "a", From: "CapsLock", To: "B", App: "chrome.exe", Enabled: true},
	)
	e.Handle(0x14, true, false, "chrome.exe")
	expect(t, inj.take(), "down:42")
	e.Handle(0x14, false, false, "chrome.exe")
	inj.take()

	e.Handle(0x14, true, false, "notepad.exe")
	expect(t, inj.take(), "down:41")
}

func TestDisabledEnginePassesEverything(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Escape", Enabled: true})
	e.SetEnabled(false)
	if e.Handle(0x14, true, false, "x.exe") {
		t.Fatal("disabled engine must not swallow")
	}
	expect(t, inj.take())
}

func TestDisableReleasesHeldKeys(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Ctrl+S", Enabled: true})
	e.Handle(0x14, true, false, "x.exe")
	inj.take()
	e.SetEnabled(false)
	expect(t, inj.take(), "up:53", "up:11")
}

func TestReleaseAll(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Shift+A", Enabled: true})
	e.Handle(0x14, true, false, "x.exe")
	inj.take()
	e.ReleaseAll()
	expect(t, inj.take(), "up:41", "up:10")
}

func TestSafetyCheckReleasesLostKey(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "A", Enabled: true})
	e.Handle(0x14, true, false, "x.exe")
	inj.take()
	e.SafetyCheck(func(vk uint16) bool { return false })
	expect(t, inj.take(), "up:41")

	// A key that is still held must not be released.
	e.Handle(0x14, true, false, "x.exe")
	inj.take()
	e.SafetyCheck(func(vk uint16) bool { return vk == 0x14 })
	expect(t, inj.take())
}

func TestModifierRemap(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "Ctrl", To: "Alt", Enabled: true})
	// Either physical Ctrl key matches a rule written "Ctrl".
	if !e.Handle(0xA2, true, false, "x.exe") {
		t.Fatal("LeftCtrl should be swallowed")
	}
	expect(t, inj.take(), "down:12")
	e.Handle(0xA2, false, false, "x.exe")
	expect(t, inj.take(), "up:12")

	if !e.Handle(0xA3, true, false, "x.exe") {
		t.Fatal("RightCtrl should be swallowed")
	}
	expect(t, inj.take(), "down:12")
}

func TestExplicitRightModifierRule(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "RightCtrl", To: "A", Enabled: true})
	if e.Handle(0xA2, true, false, "x.exe") {
		t.Fatal("LeftCtrl must not match a RightCtrl rule")
	}
	expect(t, inj.take())
	if !e.Handle(0xA3, true, false, "x.exe") {
		t.Fatal("RightCtrl should match")
	}
	expect(t, inj.take(), "down:41")
}

func TestDisabledRuleSkipped(t *testing.T) {
	e, inj := newTestEngine(t, Rule{ID: "1", From: "CapsLock", To: "Escape", Enabled: false})
	if e.Handle(0x14, true, false, "x.exe") {
		t.Fatal("disabled rule must not fire")
	}
	expect(t, inj.take())
}

func TestSelfMapRejected(t *testing.T) {
	_, warns := Compile([]Rule{{ID: "1", From: "CapsLock", To: "CapsLock", Enabled: true}})
	if len(warns) != 1 {
		t.Fatalf("want 1 warning, got %v", warns)
	}
}

func TestTwoKeysInSequence(t *testing.T) {
	// Two separate mappings held at once must not interfere.
	e, inj := newTestEngine(t,
		Rule{ID: "1", From: "CapsLock", To: "A", Enabled: true},
		Rule{ID: "2", From: "Tab", To: "B", Enabled: true},
	)
	e.Handle(0x14, true, false, "x.exe")
	e.Handle(0x09, true, false, "x.exe")
	expect(t, inj.take(), "down:41", "down:42")
	e.Handle(0x14, false, false, "x.exe")
	expect(t, inj.take(), "up:41")
	e.Handle(0x09, false, false, "x.exe")
	expect(t, inj.take(), "up:42")
}
