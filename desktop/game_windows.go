package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Optional, explicitly enabled. Never search PATH or load a driver installer.
var drivers sync.Once
var api = map[string]*syscall.Proc{}
var rumblers sync.Map
var notifyRumble = syscall.NewCallback(func(_, target, large, small, led, ctx uintptr) uintptr {
	if cb, ok := rumblers.Load(target); ok {
		power := int(max(large&255, small&255))
		cb.(func(int, int))(180, power)
	}
	return 0
})

func loadDriver() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dll, err := syscall.LoadDLL(filepath.Join(filepath.Dir(exe), "ViGEmClient.dll"))
	if err != nil {
		return
	}
	for _, name := range strings.Fields("alloc free connect disconnect target_x360_alloc target_add target_remove target_free target_x360_update target_x360_register_notification target_x360_unregister_notification") {
		f, e := dll.FindProc("vigem_" + name)
		if e != nil {
			api = nil
			dll.Release()
			return
		}
		api[name] = f
	}
}
func invoke(name string, args ...uintptr) uintptr { v, _, _ := api[name].Call(args...); return v }

type xbox struct {
	client, target               uintptr
	linked, attached, registered bool
}

func newController(buzz func(int, int)) controller {
	drivers.Do(loadDriver)
	if len(api) == 0 {
		return nil
	}
	x := &xbox{client: invoke("alloc")}
	if x.client == 0 {
		return nil
	}
	x.linked = uint32(invoke("connect", x.client)) == 0x20000000
	if x.linked {
		x.target = invoke("target_x360_alloc")
	}
	if x.target != 0 {
		x.attached = uint32(invoke("target_add", x.client, x.target)) == 0x20000000
	}
	if !x.attached {
		x.close()
		return nil
	}
	rumblers.Store(x.target, buzz)
	x.registered = uint32(invoke("target_x360_register_notification", x.client, x.target, notifyRumble, 0)) == 0x20000000
	return x
}
func (x *xbox) close() {
	if x.target != 0 {
		rumblers.Delete(x.target)
		if x.registered {
			invoke("target_x360_unregister_notification", x.target)
		}
		if x.attached {
			invoke("target_remove", x.client, x.target)
		}
		invoke("target_free", x.target)
	}
	if x.linked {
		invoke("disconnect", x.client)
	}
	invoke("free", x.client)
}
func (x *xbox) update(mask, ax, ay int) {
	// Win64 passes a 12-byte XUSB_REPORT by pointer.
	var report struct {
		buttons        uint16
		lt, rt         uint8
		lx, ly, rx, ry int16
	}
	report.lx, report.ly = int16(ax*32767/1000), int16(-ay*32767/1000)
	if mask&1 != 0 {
		report.rt = 255
	}
	if mask&2 != 0 {
		report.lt = 255
	}
	for i, flag := range []uint16{0x1000, 0x2000, 0x4000, 0x8000, 0x100, 0x200, 0x10} {
		if mask&(16<<i) != 0 {
			report.buttons |= flag
		}
	}
	api["target_x360_update"].Call(x.client, x.target, uintptr(unsafe.Pointer(&report)))
}
