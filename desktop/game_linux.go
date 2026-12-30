package main

import (
	"encoding/binary"
	"syscall"
	"time"
	"unsafe"
)

// Linux x86-64 input_event and uinput_user_dev. The device is open only
// while a paired phone is in a game mode and virtual output is enabled.
type event struct {
	sec, usec  int64
	kind, code uint16
	value      int32
}
type joy struct {
	fd         int
	stop, done chan struct{}
}

func (j *joy) ioctl(op, arg uintptr) bool {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(j.fd), op, arg)
	return e == 0
}
func newController(buzz func(int, int)) controller {
	fd, err := syscall.Open("/dev/uinput", syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	j := &joy{fd, make(chan struct{}), make(chan struct{})}
	ok := j.ioctl(0x40045564, 1) && j.ioctl(0x40045564, 3) && j.ioctl(0x40045564, 21) && j.ioctl(0x4004556b, 0x50)
	for _, k := range buttons {
		ok = ok && j.ioctl(0x40045565, uintptr(k))
	}
	var dev [1116]byte
	copy(dev[:], "MobileInput WiFi")
	le := binary.LittleEndian
	le.PutUint16(dev[80:], 3)
	le.PutUint16(dev[82:], 0x1209)
	le.PutUint16(dev[84:], 0x4d49)
	le.PutUint16(dev[86:], 1)
	le.PutUint32(dev[88:], 16)
	for _, a := range []int{0, 1, 2, 5} {
		ok = ok && j.ioctl(0x40045567, uintptr(a))
		if a < 2 {
			le.PutUint32(dev[92+4*a:], 32767)
			le.PutUint32(dev[348+4*a:], 0xffff8001)
		} else {
			le.PutUint32(dev[92+4*a:], 255)
		}
	}
	n, _ := syscall.Write(fd, dev[:])
	if !ok || n != len(dev) || !j.ioctl(0x5501, 0) {
		syscall.Close(fd)
		return nil
	}
	go j.feedback(buzz)
	return j
}

var buttons = []uint16{304, 305, 307, 308, 310, 311, 315}

func (j *joy) update(mask, x, y int) {
	list := []event{{kind: 3, code: 0, value: int32(x * 32767 / 1000)}, {kind: 3, code: 1, value: int32(y * 32767 / 1000)},
		{kind: 3, code: 2, value: int32((mask>>1)&1) * 255}, {kind: 3, code: 5, value: int32(mask&1) * 255}}
	for i, k := range buttons {
		list = append(list, event{kind: 1, code: k, value: int32(mask>>(i+4)) & 1})
	}
	list = append(list, event{})
	syscall.Write(j.fd, unsafe.Slice((*byte)(unsafe.Pointer(&list[0])), 24*len(list)))
}
func (j *joy) close() { close(j.stop); <-j.done; j.ioctl(0x5502, 0); syscall.Close(j.fd) }
func (j *joy) feedback(buzz func(int, int)) {
	defer close(j.done)
	var effects [16]struct{ ms, power int }
	le := binary.LittleEndian
	tick := time.NewTicker(8 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-j.stop:
			return
		case <-tick.C:
		}
		var e event
		for {
			n, _ := syscall.Read(j.fd, unsafe.Slice((*byte)(unsafe.Pointer(&e)), 24))
			if n != 24 {
				break
			}
			switch {
			case e.kind == 0x101 && e.code == 1:
				var upload [104]byte
				le.PutUint32(upload[:], uint32(e.value))
				if j.ioctl(0xc06855c8, uintptr(unsafe.Pointer(&upload[0]))) {
					id := le.Uint16(upload[10:])
					if id < 16 {
						effects[id].ms = int(le.Uint16(upload[18:]))
						effects[id].power = int(max(upload[25], upload[27]))
					}
					j.ioctl(0x406855c9, uintptr(unsafe.Pointer(&upload[0])))
				}
			case e.kind == 0x101 && e.code == 2:
				erase := [3]uint32{uint32(e.value)}
				if j.ioctl(0xc00c55ca, uintptr(unsafe.Pointer(&erase))) {
					j.ioctl(0x400c55cb, uintptr(unsafe.Pointer(&erase)))
				}
			case e.kind == 21 && e.code < 16:
				fx := effects[e.code]
				if e.value > 0 {
					buzz(min(1000, max(30, fx.ms)), fx.power)
				} else {
					buzz(0, 0)
				}
			}
		}
	}
}
