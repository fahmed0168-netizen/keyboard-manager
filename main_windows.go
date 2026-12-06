//go:build windows

package main

import (
	"runtime"
	"time"
	"unsafe"
)

func timeNowNano() int64 { return time.Now().UnixNano() }

func main() {
	runtime.LockOSThread()

	// Only one copy may run, otherwise two hooks would remap the same keys.
	m, _, _ := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16p("Local\\KeyboardManager-7b31c4"))))
	lastErr, _, _ := procGetLastError.Call()
	if m != 0 && lastErr == 183 { // ERROR_ALREADY_EXISTS
		if existing := findMainWindow(); existing != 0 {
			postMessage(existing, wmShowMain, 0, 0)
		} else {
			messageBox(0, "Keyboard Manager is already running.\n\nLook for its icon next to the clock.", "Keyboard Manager", mbOK|mbIconInfo)
		}
		return
	}

	cfgPath = configPath()
	loaded, err := LoadConfig(cfgPath)
	cfg = loaded
	if err != nil {
		messageBox(0, "Settings could not be loaded:\n\n"+err.Error()+"\n\nStarting with an empty rule list.", "Keyboard Manager", mbOK|mbIconWarning)
	}

	engine = NewEngine(winInjector{})
	applyConfig()

	initCommonControls()

	if err := startHook(); err != nil {
		messageBox(0, "The keyboard hook could not be started, so nothing will be remapped:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconError)
	}
	startAppWatcher()

	if !createMainWindow() {
		engine.ReleaseAll()
		stopHook()
		return
	}

	var msg MSG
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	engine.ReleaseAll()
	stopHook()
}

func findMainWindow() uintptr {
	h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(u16p(mainClass))), 0)
	return h
}
