package main

import (
	"fmt"
	"strings"
)

// Modifier bits for Chord.Mods.
const (
	ModCtrl uint8 = 1 << iota
	ModAlt
	ModShift
	ModWin
)

// Virtual key codes we name explicitly.
const (
	vkShift   = 0x10
	vkControl = 0x11
	vkAlt     = 0x12
	vkLWin    = 0x5B
	vkEscape  = 0x1B
)

// Chord is one shortcut: any combination of modifiers plus exactly one key.
// A chord whose Key is itself a modifier means "press that modifier on its own".
type Chord struct {
	Mods uint8
	Key  uint16
}

type keyDef struct {
	name string
	vk   uint16
}

// Canonical names come first for each key code.
var keyDefs = []keyDef{
	{"Backspace", 0x08},
	{"Tab", 0x09},
	{"Enter", 0x0D},
	{"Return", 0x0D},
	{"Shift", vkShift},
	{"Ctrl", vkControl},
	{"Control", vkControl},
	{"Alt", vkAlt},
	{"Pause", 0x13},
	{"CapsLock", 0x14},
	{"Escape", vkEscape},
	{"Esc", vkEscape},
	{"Space", 0x20},
	{"PageUp", 0x21},
	{"PgUp", 0x21},
	{"PageDown", 0x22},
	{"PgDn", 0x22},
	{"End", 0x23},
	{"Home", 0x24},
	{"Left", 0x25},
	{"Up", 0x26},
	{"Right", 0x27},
	{"Down", 0x28},
	{"PrintScreen", 0x2C},
	{"Insert", 0x2D},
	{"Ins", 0x2D},
	{"Delete", 0x2E},
	{"Del", 0x2E},
	{"Win", vkLWin},
	{"Windows", vkLWin},
	{"LeftWin", vkLWin},
	{"RightWin", 0x5C},
	{"Apps", 0x5D},
	{"Menu", 0x5D},
	{"Num0", 0x60},
	{"Num1", 0x61},
	{"Num2", 0x62},
	{"Num3", 0x63},
	{"Num4", 0x64},
	{"Num5", 0x65},
	{"Num6", 0x66},
	{"Num7", 0x67},
	{"Num8", 0x68},
	{"Num9", 0x69},
	{"Multiply", 0x6A},
	{"Add", 0x6B},
	{"Separator", 0x6C},
	{"Subtract", 0x6D},
	{"Decimal", 0x6E},
	{"Divide", 0x6F},
	{"F1", 0x70},
	{"F2", 0x71},
	{"F3", 0x72},
	{"F4", 0x73},
	{"F5", 0x74},
	{"F6", 0x75},
	{"F7", 0x76},
	{"F8", 0x77},
	{"F9", 0x78},
	{"F10", 0x79},
	{"F11", 0x7A},
	{"F12", 0x7B},
	{"F13", 0x7C},
	{"F14", 0x7D},
	{"F15", 0x7E},
	{"F16", 0x7F},
	{"F17", 0x80},
	{"F18", 0x81},
	{"F19", 0x82},
	{"F20", 0x83},
	{"F21", 0x84},
	{"F22", 0x85},
	{"F23", 0x86},
	{"F24", 0x87},
	{"NumLock", 0x90},
	{"ScrollLock", 0x91},
	{"LeftShift", 0xA0},
	{"RightShift", 0xA1},
	{"LeftCtrl", 0xA2},
	{"RightCtrl", 0xA3},
	{"LeftAlt", 0xA4},
	{"RightAlt", 0xA5},
	{"Semicolon", 0xBA},
	{"Equals", 0xBB},
	{"Comma", 0xBC},
	{"Minus", 0xBD},
	{"Period", 0xBE},
	{"Slash", 0xBF},
	{"Backquote", 0xC0},
	{"Backtick", 0xC0},
	{"LeftBracket", 0xDB},
	{"Backslash", 0xDC},
	{"RightBracket", 0xDD},
	{"Quote", 0xDE},
	{"VolumeMute", 0xAD},
	{"VolumeDown", 0xAE},
	{"VolumeUp", 0xAF},
	{"MediaNext", 0xB0},
	{"MediaPrev", 0xB1},
	{"MediaStop", 0xB2},
	{"MediaPlayPause", 0xB3},
}

var (
	keyByName map[string]uint16
	nameByKey map[uint16]string
	modByName map[string]uint8
)

func init() {
	keyByName = make(map[string]uint16, 220)
	nameByKey = make(map[uint16]string, 220)
	for c := 'A'; c <= 'Z'; c++ {
		addKey(string(c), uint16(c))
	}
	for c := '0'; c <= '9'; c++ {
		addKey(string(c), uint16(c))
	}
	for _, d := range keyDefs {
		addKey(d.name, d.vk)
	}
	modByName = map[string]uint8{
		"ctrl": ModCtrl, "control": ModCtrl, "ctl": ModCtrl,
		"alt":   ModAlt,
		"shift": ModShift,
		"win":   ModWin, "windows": ModWin, "super": ModWin, "meta": ModWin, "cmd": ModWin,
	}
}

func addKey(name string, vk uint16) {
	l := strings.ToLower(name)
	if _, exists := keyByName[l]; !exists {
		keyByName[l] = vk
	}
	if _, exists := nameByKey[vk]; !exists {
		nameByKey[vk] = name
	}
}

// modVK is the virtual-key code sent when a chord's modifier has to be pressed.
func modVK(m uint8) uint16 {
	switch m {
	case ModCtrl:
		return vkControl
	case ModAlt:
		return vkAlt
	case ModShift:
		return vkShift
	case ModWin:
		return vkLWin
	}
	return 0
}

// modBitOf reports which modifier a key code represents, or 0.
func modBitOf(vk uint16) uint8 {
	switch vk {
	case vkControl, 0xA2, 0xA3:
		return ModCtrl
	case vkAlt, 0xA4, 0xA5:
		return ModAlt
	case vkShift, 0xA0, 0xA1:
		return ModShift
	case vkLWin, 0x5C:
		return ModWin
	}
	return 0
}

// normKey folds left/right modifier codes onto their generic code so that a
// rule written "Ctrl" matches either physical Ctrl key.
func normKey(vk uint16) uint16 {
	switch vk {
	case 0xA2, 0xA3:
		return vkControl
	case 0xA4, 0xA5:
		return vkAlt
	case 0xA0, 0xA1:
		return vkShift
	case 0x5C:
		return vkLWin
	}
	return vk
}

func (c Chord) String() string {
	var b strings.Builder
	if c.Mods&ModCtrl != 0 {
		b.WriteString("Ctrl+")
	}
	if c.Mods&ModAlt != 0 {
		b.WriteString("Alt+")
	}
	if c.Mods&ModShift != 0 {
		b.WriteString("Shift+")
	}
	if c.Mods&ModWin != 0 {
		b.WriteString("Win+")
	}
	if name, ok := nameByKey[c.Key]; ok {
		b.WriteString(name)
	} else {
		b.WriteString(fmt.Sprintf("VK%02X", c.Key))
	}
	return b.String()
}

type chordToken struct {
	isMod bool  // can act as a modifier
	mod   uint8 // the modifier bit it stands for
	vk    uint16
}

// ParseChord turns "Ctrl+Shift+S" (or "CapsLock", or "Ctrl") into a Chord.
func ParseChord(s string) (Chord, error) {
	orig := s
	s = strings.TrimSpace(s)
	if s == "" {
		return Chord{}, fmt.Errorf("shortcut is empty")
	}
	parts := strings.Split(s, "+")
	toks := make([]chordToken, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return Chord{}, fmt.Errorf("%q is not a valid shortcut", orig)
		}
		lp := strings.ToLower(p)
		if m, ok := modByName[lp]; ok {
			toks = append(toks, chordToken{isMod: true, mod: m, vk: modVK(m)})
			continue
		}
		vk, ok := keyByName[lp]
		if !ok {
			return Chord{}, fmt.Errorf("unknown key %q", p)
		}
		// A named modifier key such as LeftAlt can be held as a modifier too.
		toks = append(toks, chordToken{isMod: modBitOf(vk) != 0, mod: modBitOf(vk), vk: vk})
	}
	last := toks[len(toks)-1]
	var mods uint8
	for _, t := range toks[:len(toks)-1] {
		if !t.isMod {
			return Chord{}, fmt.Errorf("%q has more than one key", orig)
		}
		mods |= t.mod
	}
	// "Ctrl+Shift" means hold Ctrl and press Shift; "Ctrl" alone means the key.
	return Chord{Mods: mods, Key: last.vk}, nil
}

// FormatChord is ParseChord's inverse for display.
func FormatChord(c Chord) string { return c.String() }
