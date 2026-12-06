//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"
)

func timeNowNano() int64 { return time.Now().UnixNano() }

func main() {
	runtime.LockOSThread()
	// A GUI program has nowhere to print a crash, so make it visible instead
	// of vanishing silently.
	defer func() {
		if r := recover(); r != nil {
			reportCrash(r)
		}
	}()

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

// reportCrash shows the error in a message box and writes it next to the
// settings file, so a failure is never silent.
func reportCrash(r any) {
	text := fmt.Sprint(r)
	if cfgPath != "" {
		logPath := filepath.Join(filepath.Dir(cfgPath), "keyboard-manager-error.log")
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			fmt.Fprintf(f, "%s: %s\n", time.Now().Format(time.RFC3339), text)
			f.Close()
		}
	}
	messageBox(0, "Keyboard Manager hit an internal error and has to close:\n\n"+text, "Keyboard Manager", mbOK|mbIconError)
}

func findMainWindow() uintptr {
	h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(u16p(mainClass))), 0)
	return h
}
