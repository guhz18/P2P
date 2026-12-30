package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

type widget struct {
	Bus  string
	Path dbus.ObjectPath
}
type accessibility struct {
	sync.Mutex
	conn       *dbus.Conn
	last       widget
	generation uintptr
	caret      int32
}

const atspi = "org.a11y.atspi."
const focusMask = 1<<12 | 1<<7

func (a *accessibility) connect(ctx context.Context) bool {
	if a.conn != nil && a.conn.Connected() {
		return true
	}
	bus, e := dbus.SessionBus()
	if e != nil {
		return false
	}
	var addr string
	if bus.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&addr) != nil {
		return false
	}
	a.conn, e = dbus.Connect(addr)
	return e == nil
}
func (a *accessibility) focused(ctx context.Context) widget {
	state := func(w widget) uint32 {
		var bits []uint32
		if a.conn.Object(w.Bus, w.Path).CallWithContext(ctx, atspi+"Accessible.GetState", 0).Store(&bits) == nil && len(bits) > 0 {
			return bits[0]
		}
		return 0
	}
	if a.last.Bus != "" && state(a.last)&focusMask == focusMask {
		return a.last
	}
	type entry struct {
		widget
		depth int
	}
	queue := []entry{{widget{atspi + "Registry", "/org/a11y/atspi/accessible/root"}, 0}}
	for n := 0; len(queue) > 0 && n < 700 && ctx.Err() == nil; n++ {
		node := queue[0]
		queue = queue[1:]
		if node.depth >= 2 {
			bits := state(node.widget)
			if bits&focusMask == focusMask {
				return node.widget
			}
			if node.depth == 2 && bits&2 == 0 {
				continue
			}
		}
		var children []widget
		a.conn.Object(node.Bus, node.Path).CallWithContext(ctx, atspi+"Accessible.GetChildren", 0).Store(&children)
		for _, w := range children {
			if w.Bus == "" {
				w.Bus = node.Bus
			}
			if w.Path.IsValid() {
				queue = append(queue, entry{w, node.depth + 1})
			}
		}
	}
	return widget{}
}

// Use AT-SPI's text operations on the focused widget on both X11 and Wayland.
// Check the preceding segment before replacing a suffix; never synthesize
// shortcuts or use the clipboard during automatic synchronization.
func (a *accessibility) write(c change) (uintptr, string) {
	a.Lock()
	defer a.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 1100*time.Millisecond)
	defer cancel()
	if !a.connect(ctx) {
		return 0, "WAIT"
	}
	w := a.focused(ctx)
	if w.Bus == "" {
		return 0, "WAIT"
	}
	if w != a.last {
		a.last = w
		a.generation++
	}
	if c.target != 0 && c.target != a.generation {
		return 0, "MOVED"
	}
	obj := a.conn.Object(w.Bus, w.Path)
	call := func(name string, args ...any) *dbus.Call { return obj.CallWithContext(ctx, atspi+name, 0, args...) }
	var role uint32
	if call("Accessible.GetRole").Store(&role) != nil || role == 40 {
		return 0, "WAIT"
	}
	var val dbus.Variant
	if obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, atspi+"Text", "CaretOffset").Store(&val) != nil {
		return 0, "WAIT"
	}
	pos, ok := val.Value().(int32)
	if !ok || pos < 0 {
		return 0, "WAIT"
	}
	var selections int32
	if call("Text.GetNSelections").Store(&selections) == nil && selections > 0 {
		return 0, "MOVED"
	}
	count := func(s string) int32 { return int32(utf8.RuneCountInString(s)) }
	if c.target != 0 {
		var before string
		start := pos - count(c.before)
		if start < 0 || pos != a.caret || call("Text.GetText", start, pos).Store(&before) != nil || before != c.before {
			return 0, "MOVED"
		}
	}
	at := pos - count(c.before) + count(c.full) - count(c.insert)
	if c.remove > 0 {
		if call("EditableText.DeleteText", at, pos).Store(&ok) != nil || !ok {
			return 0, "RESET"
		}
	}
	if c.insert != "" {
		if call("EditableText.InsertText", at, c.insert, int32(len(c.insert))).Store(&ok) != nil || !ok {
			if c.remove > 0 {
				return 0, "RESET"
			}
			return 0, "WAIT"
		}
	}
	a.caret = at + count(c.insert)
	call("Text.SetCaretOffset", a.caret)
	return a.generation, "OK"
}

var access accessibility

func writeText(c change) (uintptr, string) { return access.write(c) }
func copyText(s string) bool {
	for _, argv := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		if argv[0] == "wl-copy" && os.Getenv("WAYLAND_DISPLAY") == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader(s)
		err := cmd.Run()
		cancel()
		if err == nil {
			return true
		}
	}
	return false
}

var x struct {
	once        sync.Once
	display     uintptr
	keycode     func(uintptr, uintptr) uint32
	key, button func(uintptr, uint32, int32, uintptr) int32
	move        func(uintptr, int32, int32, uintptr) int32
	flush       func(uintptr) int32
}

func ready() bool {
	x.once.Do(func() {
		lib, e := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			return
		}
		xt, e := purego.Dlopen("libXtst.so.6", purego.RTLD_NOW)
		if e != nil {
			return
		}
		var open func(uintptr) uintptr
		purego.RegisterLibFunc(&open, lib, "XOpenDisplay")
		purego.RegisterLibFunc(&x.flush, lib, "XFlush")
		purego.RegisterLibFunc(&x.keycode, lib, "XKeysymToKeycode")
		purego.RegisterLibFunc(&x.key, xt, "XTestFakeKeyEvent")
		purego.RegisterLibFunc(&x.button, xt, "XTestFakeButtonEvent")
		purego.RegisterLibFunc(&x.move, xt, "XTestFakeRelativeMotionEvent")
		x.display = open(0)
	})
	return x.display != 0
}
func inputKeys(old, next int) bool {
	if !ready() {
		return false
	}
	ok := true
	for i := 0; i < keyCount; i++ {
		bit := 1 << i
		if (old^next)&bit == 0 {
			continue
		}
		var down int32
		if next&bit != 0 {
			down = 1
		}
		if i >= 11 {
			if x.button(x.display, uint32(1+2*(i-11)), down, 0) == 0 {
				ok = false
			}
		} else {
			code := x.keycode(x.display, uintptr("wsadjkuiqe "[i]))
			if code == 0 || x.key(x.display, code, down, 0) == 0 {
				ok = false
			}
		}
	}
	x.flush(x.display)
	return ok
}
func inputMove(dx, dy, w int) bool {
	if !ready() {
		return false
	}
	if dx != 0 || dy != 0 {
		x.move(x.display, int32(dx), int32(dy), 0)
	}
	for w != 0 {
		btn := uint32(4)
		if w < 0 {
			btn = 5
			w++
		} else {
			w--
		}
		x.button(x.display, btn, 1, 0)
		x.button(x.display, btn, 0, 0)
	}
	x.flush(x.display)
	return true
}
