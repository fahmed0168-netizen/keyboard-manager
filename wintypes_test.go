package main

import (
	"testing"
	"unsafe"
)

// These sizes are the 64-bit Windows ABI. Go lays out structs the same way on
// every 64-bit target, so checking them here catches a wrong field order long
// before the exe ever runs.
func TestStructSizes(t *testing.T) {
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"MSG", unsafe.Sizeof(MSG{}), 48},
		{"WNDCLASSEX", unsafe.Sizeof(WNDCLASSEX{}), 80},
		{"KBDLLHOOKSTRUCT", unsafe.Sizeof(KBDLLHOOKSTRUCT{}), 24},
		{"KEYBDINPUT", unsafe.Sizeof(KEYBDINPUT{}), 24},
		{"INPUT", unsafe.Sizeof(INPUT{}), 40},
		{"NOTIFYICONDATA", unsafe.Sizeof(NOTIFYICONDATA{}), 976},
		{"LVCOLUMN", unsafe.Sizeof(LVCOLUMN{}), 56},
		{"LVITEM", unsafe.Sizeof(LVITEM{}), 88},
		{"BITMAPINFOHEADER", unsafe.Sizeof(BITMAPINFOHEADER{}), 40},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s is %d bytes, want %d", c.name, c.got, c.want)
		}
	}
}

func TestStructOffsets(t *testing.T) {
	var m MSG
	if got := unsafe.Offsetof(m.message); got != 8 {
		t.Errorf("MSG.message at %d, want 8", got)
	}
	if got := unsafe.Offsetof(m.wParam); got != 16 {
		t.Errorf("MSG.wParam at %d, want 16", got)
	}
	var n NOTIFYICONDATA
	if got := unsafe.Offsetof(n.hWnd); got != 8 {
		t.Errorf("NOTIFYICONDATA.hWnd at %d, want 8", got)
	}
	if got := unsafe.Offsetof(n.szTip); got != 40 {
		t.Errorf("NOTIFYICONDATA.szTip at %d, want 40", got)
	}
	var in INPUT
	if got := unsafe.Offsetof(in.ki); got != 8 {
		t.Errorf("INPUT.ki at %d, want 8", got)
	}
	var it LVITEM
	if got := unsafe.Offsetof(it.pszText); got != 24 {
		t.Errorf("LVITEM.pszText at %d, want 24", got)
	}
	if got := unsafe.Offsetof(it.lParam); got != 40 {
		t.Errorf("LVITEM.lParam at %d, want 40", got)
	}
}
