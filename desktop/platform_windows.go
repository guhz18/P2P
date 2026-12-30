package main

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user   = syscall.NewLazyDLL("user32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")

	getThreadInfo = user.NewProc("GetGUIThreadInfo")
	getAsyncKey   = user.NewProc("GetAsyncKeyState")
	sendInput     = user.NewProc("SendInput")
)

//go:uintptrescapes
func u(name string, args ...uintptr) uintptr {
	r, _, _ := user.NewProc(name).Call(args...)
	return r
}
func k(name string, args ...uintptr) uintptr {
	r, _, _ := kernel.NewProc(name).Call(args...)
	return r
}
func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

type rect struct{ left, top, right, bottom int32 }
type guiInfo struct {
	size, flags                               uint32
	active, focus, capture, menu, move, caret uintptr
	box                                       rect
}

func foreground() guiInfo {
	var info guiInfo
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := getThreadInfo.Call(0, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.flags&0x1e != 0 || info.focus == 0 || info.active == 0 {
		return guiInfo{}
	}
	return info
}

type inputEvent struct {
	kind, pad              uint32
	key, scan              uint16
	flags, stamp, reserved uint32
	extra, padding         uintptr
}

func events(c change) []inputEvent {
	// KEYEVENTF_UNICODE allows Chinese and supplementary characters without
	// changing the user's keyboard layout or temporarily replacing the clipboard.
	out := make([]inputEvent, 0, 2*(c.remove+len(c.insert)))
	pair := func(vk, scan uint16, flags uint32) {
		e := inputEvent{kind: 1, key: vk, scan: scan, flags: flags}
		out = append(out, e)
		e.flags |= 2
		out = append(out, e)
	}
	for i := 0; i < c.remove; i++ {
		pair(8, 0, 0)
	}
	for _, s := range utf16.Encode([]rune(c.insert)) {
		if s == 10 {
			s = 13
		}
		pair(0, s, 4)
	}
	return out
}

var winPosition struct {
	sync.Mutex
	focus uintptr
	box   rect
}

func writeText(c change) (uintptr, string) {
	winPosition.Lock()
	defer winPosition.Unlock()
	info := foreground()
	if info.focus == 0 {
		return 0, "WAIT"
	}
	if c.target != 0 && info.focus != c.target {
		return 0, "MOVED"
	}
	var name [128]uint16
	user.NewProc("GetClassNameW").Call(info.focus, uintptr(unsafe.Pointer(&name[0])), 128)
	class := strings.ToLower(syscall.UTF16ToString(name[:]))
	if class == "edit" || strings.HasPrefix(class, "richedit") {
		style := u("GetWindowLongW", info.focus, ^uintptr(15))
		if style&0x820 != 0 {
			return 0, "WAIT"
		} // ES_READONLY or ES_PASSWORD
	}
	if c.target != 0 && winPosition.focus == c.target && info.caret != 0 &&
		winPosition.box.bottom > winPosition.box.top && winPosition.box != info.box {
		return 0, "MOVED"
	}
	if info.caret == 0 || info.box.bottom <= info.box.top {
		if !hasEditableFocus() {
			return 0, "WAIT"
		}
	}
	for _, key := range []uintptr{16, 17, 18, 91, 92} {
		if v, _, _ := getAsyncKey.Call(key); v&0x8000 != 0 {
			return 0, "WAIT"
		}
	}
	data := events(c)
	if foreground().focus != info.focus {
		return 0, "WAIT"
	}
	if len(data) == 0 {
		return info.focus, "OK"
	}
	n, _, _ := sendInput.Call(uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])), unsafe.Sizeof(inputEvent{}))
	if n == 0 {
		return 0, "WAIT"
	}
	if int(n) != len(data) {
		return 0, "RESET"
	}
	winPosition.focus = 0
	if info.caret != 0 {
		time.Sleep(38 * time.Millisecond)
		after := foreground()
		if after.focus == info.focus && after.caret != 0 && after.box != info.box {
			winPosition.focus = after.focus
			winPosition.box = after.box
		}
	}
	return info.focus, "OK"
}
func copyText(s string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	text, err := syscall.UTF16FromString(s)
	if err != nil {
		return false
	}
	for i := 0; i < 6; i++ {
		if u("OpenClipboard", u("GetDesktopWindow")) == 0 {
			time.Sleep(25 * time.Millisecond)
			continue
		}
		defer u("CloseClipboard")
		mem := k("GlobalAlloc", 2, uintptr(len(text)*2))
		if mem == 0 {
			return false
		}
		dst := k("GlobalLock", mem)
		if dst == 0 {
			k("GlobalFree", mem)
			return false
		}
		kernel.NewProc("RtlMoveMemory").Call(dst, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
		k("GlobalUnlock", mem)
		if u("EmptyClipboard") == 0 || u("SetClipboardData", 13, mem) == 0 {
			k("GlobalFree", mem)
			return false
		}
		return true
	}
	return false
}

// A number of browsers paint their own caret. Check the focused UI Automation
// element for an editable value in that case. Never read the field's content.
type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}
type com struct{ vt *[96]uintptr }

//go:uintptrescapes
func (p *com) call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(p.vt[i], append([]uintptr{uintptr(unsafe.Pointer(p))}, args...)...)
	return r
}
func hasEditableFocus() bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) < 0 {
		return false
	}
	defer ole.NewProc("CoUninitialize").Call()
	class := guid{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iid := guid{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	var auto, el, pattern *com
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&auto)))
	if int32(hr) < 0 || auto == nil {
		return false
	}
	defer auto.call(2)
	if auto.call(8, uintptr(unsafe.Pointer(&el))) != 0 || el == nil {
		return false
	}
	defer el.call(2)
	var typ, focused, password int32
	// IUIAutomationElement: CurrentControlType, CurrentHasKeyboardFocus, CurrentIsPassword.
	if el.call(21, uintptr(unsafe.Pointer(&typ))) != 0 || (typ != 50004 && typ != 50030) ||
		el.call(26, uintptr(unsafe.Pointer(&focused))) != 0 || focused == 0 || el.call(35, uintptr(unsafe.Pointer(&password))) != 0 || password != 0 {
		return false
	}
	valIID := guid{0xa94cd8b1, 0x0844, 0x4cd6, [8]byte{0x9d, 0x2d, 0x64, 0x05, 0x37, 0xab, 0x39, 0xe9}}
	if el.call(14, 10002, uintptr(unsafe.Pointer(&valIID)), uintptr(unsafe.Pointer(&pattern))) != 0 || pattern == nil {
		return false
	}
	defer pattern.call(2)
	var readonly int32
	return pattern.call(5, uintptr(unsafe.Pointer(&readonly))) == 0 && readonly == 0
}

// Scan codes also work with games that read physical keys.
var codes = [...]uint16{0x11, 0x1f, 0x1e, 0x20, 0x24, 0x25, 0x16, 0x17, 0x10, 0x12, 0x39}

func inputKeys(old, next int) bool {
	ok := true
	for i := 0; i < keyCount; i++ {
		bit := 1 << i
		if (old^next)&bit == 0 {
			continue
		}
		up := next&bit == 0
		if i >= 11 {
			flag := uint32(2) << (2 * (i - 11))
			if up {
				flag <<= 1
			}
			if !mouse(0, 0, 0, flag) {
				ok = false
			}
		} else {
			e := inputEvent{kind: 1, scan: codes[i], flags: 8}
			if up {
				e.flags |= 2
			}
			n, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e))
			if n != 1 {
				ok = false
			}
		}
	}
	return ok
}

type mouseEvent struct {
	kind, pad   uint32
	x, y, delta int32
	flags, t    uint32
	extra       uintptr
}

func mouse(x, y, w int, flags uint32) bool {
	e := mouseEvent{x: int32(x), y: int32(y), delta: int32(w * 120), flags: flags}
	n, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e))
	return n == 1
}
func inputMove(x, y, w int) bool {
	var flags uint32
	if x != 0 || y != 0 {
		flags = 1
	}
	if w != 0 {
		flags |= 0x800
	}
	return flags == 0 || mouse(x, y, w, flags)
}
