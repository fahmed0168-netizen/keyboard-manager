package main

import (
	"strings"
	"sync"
)

// Injector presses and releases keys in the operating system.
type Injector interface {
	KeyDown(vk uint16)
	KeyUp(vk uint16)
}

type activeRemap struct {
	to          Chord
	pressedMods uint8 // target modifiers this remap pressed itself
}

// Engine decides what to do with each key event. It holds no OS state so it can
// be tested directly: the caller feeds it events and an injector records what
// the engine decides to press.
type Engine struct {
	mu      sync.Mutex
	index   map[Chord][]compiledRule
	inj     Injector
	enabled bool
	mods    uint8
	active  map[uint16]activeRemap
}

func NewEngine(inj Injector) *Engine {
	return &Engine{
		index:  map[Chord][]compiledRule{},
		inj:    inj,
		active: map[uint16]activeRemap{},
	}
}

func (e *Engine) SetRules(index map[Chord][]compiledRule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseAllLocked()
	e.index = index
}

func (e *Engine) SetEnabled(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.enabled == on {
		return
	}
	e.enabled = on
	if !on {
		e.releaseAllLocked()
		e.mods = 0
	}
}

func (e *Engine) Enabled() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.enabled
}

// ReleaseAll lets go of every key this engine is holding down. Used on quit and
// whenever remapping is switched off, so a key can never stay stuck.
// Reset forgets every held key and modifier, for when something else takes
// over the keyboard (the editor capturing a shortcut, for example).
func (e *Engine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseAllLocked()
	e.mods = 0
}

func (e *Engine) ReleaseAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseAllLocked()
	e.mods = 0
}

func (e *Engine) releaseAllLocked() {
	for vk, st := range e.active {
		e.inj.KeyUp(st.to.Key)
		releaseMods(e.inj, st.pressedMods)
		delete(e.active, vk)
	}
}

// SafetyCheck releases remaps whose source key is no longer physically held,
// which covers a missed key-up (for example after a window switch).
func (e *Engine) SafetyCheck(isDown func(vk uint16) bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for vk, st := range e.active {
		if !isDown(vk) {
			e.inj.KeyUp(st.to.Key)
			releaseMods(e.inj, st.pressedMods)
			delete(e.active, vk)
		}
	}
	// A modifier's key-up can be lost (locking the screen, switching user).
	// Forget any modifier that is no longer physically down, otherwise every
	// later shortcut would look like it was pressed with that modifier held.
	for _, m := range []uint8{ModCtrl, ModAlt, ModShift, ModWin} {
		if e.mods&m != 0 && !isDown(modVK(m)) {
			e.mods &^= m
		}
	}
}

// Handle processes one key event and reports whether it must be swallowed.
// injected is true for events this program synthesised itself.
func (e *Engine) Handle(vk uint16, down, injected bool, app string) (suppress bool) {
	if injected {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	bit := modBitOf(vk)

	if !e.enabled {
		if len(e.active) > 0 {
			e.releaseAllLocked()
		}
		e.setMod(vk, down)
		return false
	}

	mods := e.mods
	if bit != 0 {
		mods &^= bit
	}

	if st, held := e.active[vk]; held {
		if down {
			// Auto-repeat: repeat the target key when it is a plain key.
			if st.to.Mods == 0 {
				e.inj.KeyDown(st.to.Key)
			}
			return true
		}
		e.inj.KeyUp(st.to.Key)
		releaseMods(e.inj, st.pressedMods)
		delete(e.active, vk)
		return true
	}

	if down {
		if rule, ok := e.lookup(Chord{Mods: mods, Key: normKey(vk)}, app); ok {
			e.fire(vk, rule)
			return true
		}
		if nk := normKey(vk); nk != vk {
			if rule, ok := e.lookup(Chord{Mods: mods, Key: vk}, app); ok {
				e.fire(vk, rule)
				return true
			}
		}
	}

	e.setMod(vk, down)
	return false
}

func (e *Engine) fire(sourceVK uint16, rule compiledRule) {
	var pressed uint8
	for _, m := range []uint8{ModCtrl, ModAlt, ModShift, ModWin} {
		if rule.To.Mods&m != 0 && e.mods&m == 0 {
			e.inj.KeyDown(modVK(m))
			pressed |= m
		}
	}
	e.inj.KeyDown(rule.To.Key)
	e.active[sourceVK] = activeRemap{to: rule.To, pressedMods: pressed}
}

func (e *Engine) setMod(vk uint16, down bool) {
	if bit := modBitOf(vk); bit != 0 {
		if down {
			e.mods |= bit
		} else {
			e.mods &^= bit
		}
	}
}

// lookup prefers a rule scoped to the app in front, then a global rule.
func (e *Engine) lookup(c Chord, app string) (compiledRule, bool) {
	list := e.index[c]
	if len(list) == 0 {
		return compiledRule{}, false
	}
	if app != "" {
		for _, r := range list {
			if r.App != "" && strings.EqualFold(r.App, app) {
				return r, true
			}
		}
	}
	for _, r := range list {
		if r.App == "" {
			return r, true
		}
	}
	return compiledRule{}, false
}

func releaseMods(inj Injector, mods uint8) {
	for _, m := range []uint8{ModWin, ModShift, ModAlt, ModCtrl} {
		if mods&m != 0 {
			inj.KeyUp(modVK(m))
		}
	}
}
