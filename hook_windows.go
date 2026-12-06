//go:build windows

package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	whKeyboardLL = 13

	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105

	llkhfInjected = 0x10

	// Tag put on every event this program synthesises, so the hook can tell
	// its own keys from the user's.
	injectedTag = 0x4B4D4B4D
)

var (
	hookHandle   uintptr
	hookCallback uintptr
	engine       *Engine

	curApp    atomic.Value // string: exe name of the foreground window
	remapOff  int32        // 1 while the edit dialog has the keyboard
	captureOn int32        // 0 off, else the field being captured

	captureMu     sync.Mutex
	captureSeq    int32
	captureText   string
	captureHwnd   uintptr
	captureMods   uint8
	capturePend   uint8
	capturePendVK uint16

	appMu   sync.Mutex
	appPid  uint32
	appName string
)

// startHook installs the low-level keyboard hook on a dedicated OS thread and
// keeps pumping its message queue, which the hook requires.
func startHook() error {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		hookCallback = syscall.NewCallback(hookProc)
		h, _, err := procSetWindowsHookExW.Call(whKeyboardLL, hookCallback, 0, 0)
		if h == 0 {
			ready <- err
			return
		}
		hookHandle = h
		ready <- nil
		var msg MSG
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-ready
}

func stopHook() {
	if hookHandle != 0 {
		procUnhookWindowsHookEx.Call(hookHandle)
		hookHandle = 0
	}
}

func hookProc(nCode int32, wParam, lParam uintptr) (ret uintptr) {
	// A panic inside a system callback would take the whole process down.
	defer func() {
		if r := recover(); r != nil {
			ret = nextHook(nCode, wParam, lParam)
		}
	}()
	if nCode < 0 {
		return nextHook(nCode, wParam, lParam)
	}
	kb := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
	if kb.flags&llkhfInjected != 0 || kb.dwExtraInfo == injectedTag {
		return nextHook(nCode, wParam, lParam)
	}
	down := wParam == wmKeyDown || wParam == wmSysKeyDown
	vk := uint16(kb.vkCode)

	if atomic.LoadInt32(&captureOn) != 0 {
		captureEvent(vk, down)
		return 1
	}
	if atomic.LoadInt32(&remapOff) != 0 {
		return nextHook(nCode, wParam, lParam)
	}
	app := ""
	if down {
		app, _ = curApp.Load().(string)
	}
	if engine != nil && engine.Handle(vk, down, false, app) {
		return 1
	}
	return nextHook(nCode, wParam, lParam)
}

// --- key capture for the editor -------------------------------------------

func startCapture(field int, dlg, edit uintptr) {
	engine.Reset()
	captureMu.Lock()
	seq := atomic.AddInt32(&captureSeq, 1)
	captureText = ""
	captureHwnd = dlg
	captureMods, capturePend, capturePendVK = 0, 0, 0
	captureMu.Unlock()
	atomic.StoreInt32(&captureOn, int32(field))
	setText(edit, "Press keys now... (Esc cancels)")
	time.AfterFunc(15*time.Second, func() {
		if atomic.LoadInt32(&captureOn) != 0 && atomic.LoadInt32(&captureSeq) == seq {
			cancelCapture()
		}
	})
}

// captureEvent runs on the hook thread. It decides under the lock and sends
// the result outside it, so it can never block on its own delivery.
func captureEvent(vk uint16, down bool) {
	captureMu.Lock()
	ch, done := captureStepLocked(vk, down)
	captureMu.Unlock()
	if done {
		deliverChord(ch)
	}
}

func captureStepLocked(vk uint16, down bool) (Chord, bool) {
	bit := modBitOf(vk)
	if down {
		if vk == vkEscape {
			captureMods, capturePend, capturePendVK = 0, 0, 0
			return Chord{}, false
		}
		if bit != 0 {
			captureMods |= bit
			capturePend = bit
			capturePendVK = vk
			return Chord{}, false
		}
		ch := Chord{Mods: captureMods, Key: normKey(vk)}
		captureMods, capturePend, capturePendVK = 0, 0, 0
		return ch, true
	}
	if bit == 0 {
		return Chord{}, false
	}
	if capturePend == bit && captureMods == bit {
		// Pressed and released on its own: that modifier is the shortcut.
		ch := Chord{Key: capturePendVK}
		captureMods, capturePend, capturePendVK = 0, 0, 0
		return ch, true
	}
	captureMods &^= bit
	if capturePend == bit {
		capturePend = 0
	}
	return Chord{}, false
}

func deliverChord(ch Chord) {
	captureMu.Lock()
	captureText = ch.String()
	hwnd := captureHwnd
	captureMu.Unlock()
	atomic.StoreInt32(&captureOn, 0)
	postMessage(hwnd, wmCaptured, 0, 0)
}

func cancelCapture() {
	captureMu.Lock()
	captureText = ""
	hwnd := captureHwnd
	captureMods, capturePend, capturePendVK = 0, 0, 0
	captureMu.Unlock()
	atomic.StoreInt32(&captureOn, 0)
	postMessage(hwnd, wmCaptured, 1, 0)
}

func takeCapturedText() string {
	captureMu.Lock()
	defer captureMu.Unlock()
	s := captureText
	captureText = ""
	return s
}

// --- injecting keys -------------------------------------------------------

type winInjector struct{}

func (winInjector) KeyDown(vk uint16) { sendKey(vk, false) }
func (winInjector) KeyUp(vk uint16)   { sendKey(vk, true) }

func sendKey(vk uint16, up bool) {
	var in INPUT
	in.typ = 1 // INPUT_KEYBOARD
	in.ki.wVk = vk
	in.ki.wScan = uint16(mapVirtualKey(vk))
	in.ki.dwExtraInfo = injectedTag
	if up {
		in.ki.dwFlags |= 0x0002 // KEYEVENTF_KEYUP
	}
	if isExtendedKey(vk) {
		in.ki.dwFlags |= 0x0001 // KEYEVENTF_EXTENDEDKEY
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func mapVirtualKey(vk uint16) uintptr {
	r, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0 /* MAPVK_VK_TO_VSC */)
	return r
}

func isExtendedKey(vk uint16) bool {
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E, 0x90, 0x5B, 0x5C, 0x5D, 0x6F:
		return true
	}
	return false
}

// --- foreground app tracking ---------------------------------------------

func startAppWatcher() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				reportCrash(r)
			}
		}()
		for {
			updateForegroundApp()
			engine.SafetyCheck(func(vk uint16) bool {
				r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
				return int32(r)&0x8000 != 0
			})
			time.Sleep(200 * time.Millisecond)
		}
	}()
}

func updateForegroundApp() {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return
	}
	appMu.Lock()
	if pid != appPid {
		appPid = pid
		appName = processExeName(pid)
	}
	name := appName
	appMu.Unlock()
	curApp.Store(name)
}

func foregroundApp() string {
	s, _ := curApp.Load().(string)
	return s
}

var (
	exeMu    sync.Mutex
	exeCache = map[uint32]string{} // pid -> exe name
)

func processExeName(pid uint32) string {
	exeMu.Lock()
	cached, ok := exeCache[pid]
	exeMu.Unlock()
	if ok {
		return cached
	}
	const processQueryLimitedInformation = 0x1000
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	res, _, _ := procQueryFullProcessImg.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if res == 0 {
		return ""
	}
	full := syscall.UTF16ToString(buf[:size])
	name := full
	for i := len(full) - 1; i >= 0; i-- {
		if full[i] == '\\' || full[i] == '/' {
			name = full[i+1:]
			break
		}
	}
	name = appKey(name)
	exeMu.Lock()
	if len(exeCache) > 4000 {
		exeCache = map[uint32]string{}
	}
	exeCache[pid] = name
	exeMu.Unlock()
	return name
}
