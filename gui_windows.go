//go:build windows

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// Window messages used here.
const (
	wmCreate  = 0x0001
	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmCommand = 0x0111
	wmTimer   = 0x0113
	wmSetFont = 0x0030
	wmApp     = 0x8000

	wmTray     = wmApp + 1
	wmCaptured = wmApp + 2
	wmShowMain = wmApp + 3
)

// Control ids.
const (
	idAdd = 1001 + iota
	idEdit
	idRemove
	idOpenFolder
	idReload
	idToggleEnabled
	idToggleStartup
	idStatus
	idTrayToggle = 1100 + iota
	idTrayShow
	idTrayExit

	idPressFrom = 1200 + iota
	idPressTo
	idSave
	idCancel
	idEdFrom
	idEdTo
	idEdApp
)

// Window styles and misc constants.
const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabStop      = 0x00010000
	wsBorder       = 0x00800000
	wsOverlapped   = 0x00000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsExClientEdge = 0x00000200
	esAutoHScroll  = 0x00000080
	bsCheckbox     = 0x00000003
	bsPushButton   = 0x00000000
	lvsReport      = 0x00000001
	lvsSingleSel   = 0x00000004
	lvsShowSel     = 0x00000008
	lvsExFullRow   = 0x00000020
	lvsExGridLines = 0x00000001
	lvniSelected   = 0x0002

	lvmFirst          = 0x1000
	lvmDeleteAllItems = lvmFirst + 9
	lvmInsertColumn   = lvmFirst + 97
	lvmInsertItem     = lvmFirst + 77
	lvmSetItemText    = lvmFirst + 116
	lvmGetNextItem    = lvmFirst + 12
	lvmSetExtStyle    = lvmFirst + 54
	lvifText          = 0x0001
	lvcfmtLeft        = 0x0000

	bmGetCheck   = 0x00F0
	bmSetCheck   = 0x00F9
	bstChecked   = 1
	bstUnchecked = 0

	swHide = 0
	swShow = 5

	wmRButtonUp = 0x0205
	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800
	tpmRight    = 0x0002
	tpmReturn   = 0x0100

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002

	mbOK          = 0x00000000
	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	mbIconInfo    = 0x00000040
	idYes         = 6

	iccListViewClasses = 0x00000001
	idiApplication     = 32512
	idcArrow           = 32512
	smCxScreen         = 0
	smCyScreen         = 1

	hkeyCurrentUser = 0x80000001
	keyWrite        = 0x20006
	regSZ           = 1
	rrfRtRegSz      = 0x00000002
)

const mainClass = "KM_MainWindow"
const dialogClass = "KM_EditWindow"

var (
	cfg     *Config
	cfgPath string

	hMain   uintptr
	hList   uintptr
	hStatus uintptr
	hCbOn   uintptr
	hCbAuto uintptr
	hFont   uintptr

	iconOn  uintptr
	iconOff uintptr
	trayOn  bool

	hDlg         uintptr
	hEdFrom      uintptr
	hEdTo        uintptr
	hEdApp       uintptr
	dlgResult    *Rule
	dlgEditingID string
	captureField int

	mainClassReady   bool
	dialogClassReady bool
)

func initCommonControls() {
	var icc INITCOMMONCONTROLSEX
	icc.dwSize = uint32(unsafe.Sizeof(icc))
	icc.dwICC = iccListViewClasses
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
}

func makeFont() uintptr {
	height := int32(-13) // negative means "character height", not cell height
	h, _, _ := procCreateFontW.Call(
		uintptr(height),
		0, 0, 0,
		400,
		0, 0, 0,
		1, // DEFAULT_CHARSET
		4, // OUT_TT_PRECIS
		0, // CLIP_DEFAULT_PRECIS
		5, // CLEARTYPE_QUALITY
		0, // DEFAULT_PITCH | FF_DONTCARE
		uintptr(unsafe.Pointer(u16p("Segoe UI"))),
	)
	return h
}

func applyConfig() {
	idx, _ := Compile(cfg.Rules)
	engine.SetRules(idx)
	engine.SetEnabled(cfg.Enabled)
}

func saveConfigNow() {
	if err := SaveConfig(cfgPath, cfg); err != nil {
		messageBox(hMain, "Settings could not be saved:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconWarning)
	}
}

func applyAndSave() {
	idx, _ := Compile(cfg.Rules)
	engine.SetRules(idx)
	engine.SetEnabled(cfg.Enabled)
	saveConfigNow()
	refreshList()
	syncControls()
}

func newRuleID() string {
	return fmt.Sprintf("r%d", timeNowNano())
}

// --- main window ----------------------------------------------------------

func createMainWindow() bool {
	inst := uintptr(0)
	if !mainClassReady {
		var wc WNDCLASSEX
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		wc.style = 0x0002 // CS_HREDRAW|CS_VREDRAW would repaint too much; 0x0002 = CS_VREDRAW
		wc.lpfnWndProc = syscall.NewCallback(wndProcMain)
		inst, _, _ = procGetModuleHandleW.Call(0)
		wc.hInstance = inst
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc.hCursor = cursor
		wc.hbrBackground = 6 // COLOR_WINDOW + 1
		wc.lpszClassName = u16p(mainClass)
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			messageBox(0, "The window class could not be registered:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconError)
			return false
		}
		mainClassReady = true
	}
	hFont = makeFont()
	h, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(u16p(mainClass))),
		uintptr(unsafe.Pointer(u16p("Keyboard Manager"))),
		wsOverlapped|wsCaption|wsSysMenu|wsMinimizeBox|wsVisible,
		140, 80, 800, 600,
		0, 0, inst, 0,
	)
	if h == 0 {
		messageBox(0, "The main window could not be created:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconError)
		return false
	}
	hMain = h
	procShowWindow.Call(h, swShow)
	procUpdateWindow.Call(h)
	return true
}

func showMain() {
	procShowWindow.Call(hMain, swShow)
	procSetForegroundWindow.Call(hMain)
}

func child(class, text string, style, exStyle uintptr, x, y, cx, cy int32, id int32) uintptr {
	h, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(u16p(class))),
		uintptr(unsafe.Pointer(u16p(text))),
		style,
		uintptr(x), uintptr(y), uintptr(cx), uintptr(cy),
		hMain,
		uintptr(id),
		0, 0,
	)
	if h != 0 && hFont != 0 {
		sendMessage(h, wmSetFont, hFont, 1)
	}
	return h
}

func buildMainUI() {
	hCbOn = child("Button", "Remapping enabled", wsChild|wsVisible|wsTabStop|bsCheckbox, 0, 14, 16, 190, 24, idToggleEnabled)
	hStatus = child("Static", "", wsChild|wsVisible, 0, 210, 20, 380, 20, idStatus)

	child("Button", "Reload file", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 500, 12, 100, 28, idReload)
	child("Button", "Open config folder", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 610, 12, 156, 28, idOpenFolder)

	hList = child("SysListView32", "", wsChild|wsVisible|wsBorder|wsTabStop|lvsReport|lvsSingleSel|lvsShowSel, wsExClientEdge, 14, 52, 752, 386, 1000)
	sendMessage(hList, lvmSetExtStyle, lvsExFullRow|lvsExGridLines, lvsExFullRow|lvsExGridLines)
	addColumn(0, "Press this", 210)
	addColumn(1, "Sends this", 210)
	addColumn(2, "Only in app", 200)
	addColumn(3, "On", 60)

	child("Button", "Add", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 14, 450, 100, 32, idAdd)
	child("Button", "Edit", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 122, 450, 100, 32, idEdit)
	child("Button", "Remove", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 230, 450, 100, 32, idRemove)

	hCbAuto = child("Button", "Start with Windows", wsChild|wsVisible|wsTabStop|bsCheckbox, 0, 350, 454, 220, 24, idToggleStartup)

	child("Static",
		"Add a rule, then click \"Press keys\" and type the shortcut. Closing this window keeps Keyboard Manager running in the tray; right-click the tray icon to quit.",
		wsChild|wsVisible, 0, 14, 490, 752, 40, 1009)

	procSetTimer.Call(hMain, 1, 1000, 0)
	addTray()
	refreshList()
	syncControls()
}

func addColumn(i int, title string, width int32) {
	var col LVCOLUMN
	col.mask = lvifText
	col.fmt = lvcfmtLeft
	col.cx = width
	col.pszText = u16p(title)
	sendMessage(hList, lvmInsertColumn, uintptr(i), uintptr(unsafe.Pointer(&col)))
}

func refreshList() {
	if hList == 0 {
		return
	}
	sendMessage(hList, lvmDeleteAllItems, 0, 0)
	for i, r := range cfg.Rules {
		setItem(i, 0, r.From)
		setItem(i, 1, r.To)
		app := r.App
		if app == "" {
			app = "all apps"
		}
		setItem(i, 2, app)
		state := "yes"
		if !r.Enabled {
			state = "no"
		}
		setItem(i, 3, state)
	}
}

func setItem(row, col int, text string) {
	var item LVITEM
	item.mask = lvifText
	item.iItem = int32(row)
	item.iSubItem = int32(col)
	item.pszText = u16p(text)
	if col == 0 {
		sendMessage(hList, lvmInsertItem, 0, uintptr(unsafe.Pointer(&item)))
		return
	}
	sendMessage(hList, lvmSetItemText, uintptr(row), uintptr(unsafe.Pointer(&item)))
}

func selectedIndex() int {
	r := sendMessage(hList, lvmGetNextItem, ^uintptr(0), lvniSelected)
	if int32(r) < 0 {
		return -1
	}
	return int(int32(r))
}

func syncControls() {
	if hCbOn != 0 {
		state := uintptr(bstUnchecked)
		if cfg.Enabled {
			state = bstChecked
		}
		sendMessage(hCbOn, bmSetCheck, state, 0)
	}
	if hCbAuto != 0 {
		state := uintptr(bstUnchecked)
		if autostartEnabled() {
			state = bstChecked
		}
		sendMessage(hCbAuto, bmSetCheck, state, 0)
	}
	setTrayIcon(cfg.Enabled)
	updateStatus()
}

func updateStatus() {
	if hStatus == 0 {
		return
	}
	mode := "OFF"
	if cfg.Enabled {
		mode = "ON"
	}
	msg := fmt.Sprintf("Remapping %s  -  %d rule(s)", mode, len(cfg.Rules))
	if app := foregroundApp(); app != "" {
		msg += "  -  app: " + app
	}
	setText(hStatus, msg)
}

func onToggleEnabled() {
	on := sendMessage(hCbOn, bmGetCheck, 0, 0) == bstChecked
	cfg.Enabled = on
	engine.SetEnabled(on)
	saveConfigNow()
	setTrayIcon(on)
	updateStatus()
}

func onToggleStartup() {
	want := sendMessage(hCbAuto, bmGetCheck, 0, 0) == bstChecked
	if err := setAutostart(want); err != nil {
		messageBox(hMain, "The startup entry could not be changed:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconWarning)
	}
	cfg.StartWithWindows = want
	saveConfigNow()
	syncControls()
}

func onAdd() {
	rule := showEditDialog(nil)
	if rule == nil {
		return
	}
	rule.ID = newRuleID()
	cfg.Rules = append(cfg.Rules, *rule)
	// The first rule the user adds switches remapping on, so it takes effect
	// straight away instead of looking broken.
	if !cfg.Enabled {
		cfg.Enabled = true
	}
	applyAndSave()
}

func onEdit() {
	i := selectedIndex()
	if i < 0 || i >= len(cfg.Rules) {
		messageBox(hMain, "Select a rule in the list first.", "Keyboard Manager", mbOK|mbIconInfo)
		return
	}
	rule := showEditDialog(&cfg.Rules[i])
	if rule == nil {
		return
	}
	rule.ID = cfg.Rules[i].ID
	cfg.Rules[i] = *rule
	applyAndSave()
}

func onRemove() {
	i := selectedIndex()
	if i < 0 || i >= len(cfg.Rules) {
		messageBox(hMain, "Select a rule in the list first.", "Keyboard Manager", mbOK|mbIconInfo)
		return
	}
	r := cfg.Rules[i]
	ans, _, _ := procMessageBoxW.Call(hMain,
		uintptr(unsafe.Pointer(u16p(fmt.Sprintf("Remove the rule \"%s -> %s\"?", r.From, r.To)))),
		uintptr(unsafe.Pointer(u16p("Keyboard Manager"))),
		mbYesNo|mbIconInfo)
	if ans != idYes {
		return
	}
	cfg.Rules = append(cfg.Rules[:i], cfg.Rules[i+1:]...)
	applyAndSave()
}

func onReload() {
	c, err := LoadConfig(cfgPath)
	if err != nil {
		messageBox(hMain, "The settings file could not be read:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconWarning)
		return
	}
	cfg = c
	applyConfig()
	refreshList()
	syncControls()
}

func openConfigFolder() {
	dir := filepath.Dir(cfgPath)
	procShellExecuteW.Call(hMain,
		uintptr(unsafe.Pointer(u16p("open"))),
		uintptr(unsafe.Pointer(u16p(dir))),
		0, 0, swShow)
}

func quitApp() {
	engine.ReleaseAll()
	stopHook()
	removeTray()
	procDestroyWindow.Call(hMain)
}

func wndProcMain(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case wmCreate:
		hMain = hwnd
		buildMainUI()
		return 0
	case wmCommand:
		switch int32(w & 0xFFFF) {
		case idAdd:
			onAdd()
		case idEdit:
			onEdit()
		case idRemove:
			onRemove()
		case idReload:
			onReload()
		case idOpenFolder:
			openConfigFolder()
		case idToggleEnabled:
			onToggleEnabled()
		case idToggleStartup:
			onToggleStartup()
		case idTrayToggle:
			cfg.Enabled = !cfg.Enabled
			engine.SetEnabled(cfg.Enabled)
			saveConfigNow()
			syncControls()
		case idTrayShow:
			showMain()
		case idTrayExit:
			quitApp()
		}
		return 0
	case wmTray:
		if int32(l&0xFFFF) == wmRButtonUp {
			showTrayMenu()
		}
		return 0
	case wmShowMain:
		showMain()
		return 0
	case wmTimer:
		updateStatus()
		return 0
	case wmClose:
		procShowWindow.Call(hwnd, swHide)
		return 0
	case wmDestroy:
		procKillTimer.Call(hwnd, 1)
		removeTray()
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, w, l)
	return r
}

// --- tray icon ------------------------------------------------------------

func addTray() {
	var nid NOTIFYICONDATA
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hMain
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTray
	iconOn = makeIcon(16, true)
	iconOff = makeIcon(16, false)
	nid.hIcon = iconOn
	copy(nid.szTip[:], syscall.StringToUTF16("Keyboard Manager"))
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	trayOn = true
}

func setTrayIcon(enabled bool) {
	if !trayOn || hMain == 0 {
		return
	}
	var nid NOTIFYICONDATA
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hMain
	nid.uID = 1
	nid.uFlags = nifIcon
	if enabled {
		nid.hIcon = iconOn
	} else {
		nid.hIcon = iconOff
	}
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func removeTray() {
	if !trayOn {
		return
	}
	var nid NOTIFYICONDATA
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hMain
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	trayOn = false
}

func showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	flags := uintptr(mfString)
	if cfg.Enabled {
		flags |= mfChecked
	}
	procAppendMenuW.Call(menu, flags, idTrayToggle, uintptr(unsafe.Pointer(u16p("Remapping enabled"))))
	procAppendMenuW.Call(menu, mfString, idTrayShow, uintptr(unsafe.Pointer(u16p("Open window"))))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, idTrayExit, uintptr(unsafe.Pointer(u16p("Quit"))))

	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hMain)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRight|tpmReturn, uintptr(pt.X), uintptr(pt.Y), 0, hMain, 0)
	postMessage(hMain, 0x0000, 0, 0) // WM_NULL, so the menu closes cleanly
	switch int32(cmd) {
	case idTrayToggle:
		postMessage(hMain, wmCommand, idTrayToggle, 0)
	case idTrayShow:
		showMain()
	case idTrayExit:
		quitApp()
	}
}

// --- tray icon bitmap -----------------------------------------------------

func putU32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

func putU16(b []byte, v uint16) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

// makeIcon builds a small circular icon in memory and hands it to Windows.
func makeIcon(size int32, enabled bool) uintptr {
	n := int(size)
	if n <= 0 {
		return 0
	}
	var cr, cg, cb uint8
	if enabled {
		cr, cg, cb = 0x2F, 0xA8, 0x6B
	} else {
		cr, cg, cb = 0x94, 0x94, 0x94
	}
	pixels := make([]byte, n*n*4)
	cx := float64(n) / 2
	cy := float64(n) / 2
	rad := float64(n) * 0.47
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Hypot(dx, dy)
			if d > rad {
				continue
			}
			row := n - 1 - y // DIB rows run bottom-up
			i := (row*n + x) * 4
			if math.Abs(dy) < float64(n)*0.11 && math.Abs(dx) < float64(n)*0.28 {
				pixels[i], pixels[i+1], pixels[i+2] = 0xFF, 0xFF, 0xFF
			} else {
				pixels[i], pixels[i+1], pixels[i+2] = cb, cg, cr
			}
			a := 255.0
			if d > rad-1 {
				a = 255 * (rad - d)
			}
			if a < 0 {
				a = 0
			}
			pixels[i+3] = uint8(a)
		}
	}
	maskRow := ((n + 31) / 32) * 4
	mask := make([]byte, maskRow*n) // zeros: every pixel is drawn

	hdr := make([]byte, 40)
	putU32(hdr[0:], 40)
	putU32(hdr[4:], uint32(n))
	putU32(hdr[8:], uint32(n*2))
	putU16(hdr[12:], 1)
	putU16(hdr[14:], 32)
	putU32(hdr[20:], uint32(len(pixels)))

	buf := make([]byte, 0, len(hdr)+len(pixels)+len(mask))
	buf = append(buf, hdr...)
	buf = append(buf, pixels...)
	buf = append(buf, mask...)

	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		1,          // fIcon
		0x00030000, // version 3
		uintptr(n), uintptr(n),
		0,
	)
	return h
}

// --- edit dialog ----------------------------------------------------------

func showEditDialog(existing *Rule) *Rule {
	if !dialogClassReady {
		var wc WNDCLASSEX
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		wc.lpfnWndProc = syscall.NewCallback(wndProcDialog)
		inst, _, _ := procGetModuleHandleW.Call(0)
		wc.hInstance = inst
		wc.hbrBackground = 6
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc.hCursor = cursor
		wc.lpszClassName = u16p(dialogClass)
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			messageBox(hMain, "The edit window could not be created:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconError)
			return nil
		}
		dialogClassReady = true
	}

	sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
	x := (int32(sw) - 560) / 2
	y := (int32(sh) - 380) / 2

	dlgResult = nil
	dlgEditingID = ""
	if existing != nil {
		dlgEditingID = existing.ID
	}
	procEnableWindow.Call(hMain, 0)
	h, _, err := procCreateWindowExW.Call(
		wsExClientEdge,
		uintptr(unsafe.Pointer(u16p(dialogClass))),
		uintptr(unsafe.Pointer(u16p("Edit rule"))),
		wsOverlapped|wsCaption|wsSysMenu,
		uintptr(x), uintptr(y), 576, 400,
		hMain, 0, 0, 0,
	)
	if h == 0 {
		procEnableWindow.Call(hMain, 1)
		messageBox(hMain, "The edit window could not be created:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconError)
		return nil
	}
	hDlg = h
	if existing != nil {
		setText(hEdFrom, existing.From)
		setText(hEdTo, existing.To)
		setText(hEdApp, existing.App)
	}
	procShowWindow.Call(h, swShow)

	var msg MSG
	for isWindow(h) {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) == 0 {
			procPostQuitMessage.Call(0)
			break
		}
		if int32(r) < 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	hDlg = 0
	procEnableWindow.Call(hMain, 1)
	procSetForegroundWindow.Call(hMain)
	return dlgResult
}

func dlgChild(hwnd uintptr, class, text string, style, exStyle uintptr, x, y, cx, cy int32, id int32) uintptr {
	h, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(u16p(class))),
		uintptr(unsafe.Pointer(u16p(text))),
		style,
		uintptr(x), uintptr(y), uintptr(cx), uintptr(cy),
		hwnd, uintptr(id), 0, 0,
	)
	if h != 0 && hFont != 0 {
		sendMessage(h, wmSetFont, hFont, 1)
	}
	return h
}

func buildDialogUI(hwnd uintptr) {
	dlgChild(hwnd, "Static", "Shortcut you press", wsChild|wsVisible, 0, 18, 18, 200, 20, 0)
	hEdFrom = dlgChild(hwnd, "Edit", "", wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 18, 42, 380, 28, idEdFrom)
	dlgChild(hwnd, "Button", "Press keys", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 410, 42, 130, 28, idPressFrom)

	dlgChild(hwnd, "Static", "Send this instead", wsChild|wsVisible, 0, 18, 88, 200, 20, 0)
	hEdTo = dlgChild(hwnd, "Edit", "", wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 18, 112, 380, 28, idEdTo)
	dlgChild(hwnd, "Button", "Press keys", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 410, 112, 130, 28, idPressTo)

	dlgChild(hwnd, "Static", "Only in this app (exe name, blank means every app)", wsChild|wsVisible, 0, 18, 158, 400, 20, 0)
	hEdApp = dlgChild(hwnd, "Edit", "", wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 18, 182, 240, 28, idEdApp)

	dlgChild(hwnd, "Static",
		"You can also type a shortcut directly, for example: CapsLock, Ctrl+Q, Alt+Tab, Win+Space, Ctrl+Shift+Esc.",
		wsChild|wsVisible, 0, 18, 224, 520, 40, 0)

	dlgChild(hwnd, "Button", "Save", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 330, 300, 110, 32, idSave)
	dlgChild(hwnd, "Button", "Cancel", wsChild|wsVisible|wsTabStop|bsPushButton, 0, 450, 300, 110, 32, idCancel)
}

func saveDialog() {
	fromRaw := strings.TrimSpace(getText(hEdFrom))
	toRaw := strings.TrimSpace(getText(hEdTo))
	if fromRaw == "" || toRaw == "" {
		messageBox(hDlg, "Fill in both the shortcut you press and the shortcut to send.", "Keyboard Manager", mbOK|mbIconInfo)
		return
	}
	from, err := ParseChord(fromRaw)
	if err != nil {
		messageBox(hDlg, "\""+fromRaw+"\" is not a shortcut I understand:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconWarning)
		return
	}
	to, err := ParseChord(toRaw)
	if err != nil {
		messageBox(hDlg, "\""+toRaw+"\" is not a shortcut I understand:\n\n"+err.Error(), "Keyboard Manager", mbOK|mbIconWarning)
		return
	}
	if from == to {
		messageBox(hDlg, "That rule would map a shortcut to itself.", "Keyboard Manager", mbOK|mbIconInfo)
		return
	}
	dlgResult = &Rule{
		ID:      dlgEditingID,
		From:    from.String(),
		To:      to.String(),
		App:     strings.TrimSpace(getText(hEdApp)),
		Enabled: true,
	}
	procDestroyWindow.Call(hDlg)
}

func wndProcDialog(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case wmCreate:
		atomic.StoreInt32(&remapOff, 1)
		buildDialogUI(hwnd)
		return 0
	case wmCommand:
		switch int32(w & 0xFFFF) {
		case idPressFrom:
			captureField = 1
			startCapture(1, hwnd, hEdFrom)
		case idPressTo:
			captureField = 2
			startCapture(2, hwnd, hEdTo)
		case idSave:
			saveDialog()
		case idCancel:
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmCaptured:
		if l == 0 {
			if s := takeCapturedText(); s != "" {
				if captureField == 2 {
					setText(hEdTo, s)
				} else {
					setText(hEdFrom, s)
				}
			}
		} else {
			// Cancelled: put the field back the way it was.
			if captureField == 2 {
				setText(hEdTo, "")
			} else {
				setText(hEdFrom, "")
			}
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		atomic.StoreInt32(&remapOff, 0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, w, l)
	return r
}

// --- start with Windows ---------------------------------------------------

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValueName = "KeyboardManager"

func autostartEnabled() bool {
	var buf [1024]uint16
	size := uint32(len(buf) * 2)
	r, _, _ := procRegGetValueW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(u16p(runKey))),
		uintptr(unsafe.Pointer(u16p(runValueName))),
		rrfRtRegSz,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	return r == 0
}

func setAutostart(on bool) error {
	var hkey uintptr
	r, _, err := procRegCreateKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(u16p(runKey))),
		0, 0, 0,
		keyWrite,
		0,
		uintptr(unsafe.Pointer(&hkey)),
		0,
	)
	if r != 0 || hkey == 0 {
		return fmt.Errorf("%v", err)
	}
	defer procRegCloseKey.Call(hkey)
	if !on {
		procRegDeleteValueW.Call(hkey, uintptr(unsafe.Pointer(u16p(runValueName))))
		return nil
	}
	exe, err2 := os.Executable()
	if err2 != nil {
		return err2
	}
	value := `"` + exe + `"`
	utf := syscall.StringToUTF16(value) // includes the terminating null
	r, _, err = procRegSetValueExW.Call(
		hkey,
		uintptr(unsafe.Pointer(u16p(runValueName))),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&utf[0])),
		uintptr(len(utf)*2),
	)
	if r != 0 {
		return fmt.Errorf("%v", err)
	}
	return nil
}
