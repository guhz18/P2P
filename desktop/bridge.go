package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxFrame = 512 << 10
const maxPhones = 8
const keyCount = 13
const mouseMask = 3 << 11

type device struct {
	ID                                          int
	Name, IP, Mode, Channel, Status             string
	Mask, X, Y, Events, Frames, FPS, Ping, Caps int
	Data                                        []float64
	Hall                                        string
	Camera                                      string
}
type peer struct {
	device
	net.Conn
	queue                        chan []byte
	closed                       chan struct{}
	mirror                       mirror
	lastHold, lastFrame, lastFPS time.Time
	frame                        []byte
	frameCount                   int
	game                         controller
}
type bridge struct {
	sync.Mutex
	ln                        net.Listener
	addr, pin, token          string
	expiry                    time.Time
	peers                     map[int]*peer
	next, held                int
	paused, virtual, simulate bool
}

func secret() string {
	var buf [18]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}
func (b *bridge) renew() {
	b.token = secret()
	b.expiry = time.Now().Add(pairLifetime)
}
func (b *bridge) qr() string {
	if b.ln == nil || b.paused || len(b.peers) >= maxPhones {
		return ""
	}
	if time.Now().After(b.expiry) {
		b.renew()
	}
	return "mobileinput://" + b.addr + "/" + b.token + "#" + b.pin
}
func (b *bridge) start(ip string) error {
	cfg, pin, err := identity()
	if err != nil {
		return err
	}
	ln, err := tls.Listen("tcp4", net.JoinHostPort(ip, "0"), cfg)
	if err != nil {
		return err
	}
	b.Lock()
	defer b.Unlock()
	b.stopLocked()
	b.addr, b.pin, b.ln = ln.Addr().String(), pin, ln
	b.peers = make(map[int]*peer)
	b.renew()
	go b.accept(ln)
	return nil
}
func (b *bridge) stopLocked() {
	if b.ln != nil {
		b.ln.Close()
		b.ln = nil
	}
	for _, p := range b.peers {
		b.drop(p)
	}
	b.addr, b.token = "", ""
}
func (b *bridge) drop(p *peer) {
	if b.peers[p.ID] != p {
		return
	}
	delete(b.peers, p.ID)
	close(p.closed)
	go p.Close()
	b.release(p, true)
}
func (b *bridge) accept(ln net.Listener) {
	slots := make(chan struct{}, maxPhones+6)
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		ip := c.RemoteAddr().(*net.TCPAddr).IP
		if !ip.IsPrivate() && !ip.IsLoopback() {
			c.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); b.serve(ln, c) }()
		default:
			c.Close()
		}
	}
}

// Framing is common to control, JPEG and PCM. A bounded outbox isolates slow phones.
func packet(kind byte, payload []byte) []byte {
	buf := make([]byte, 5+len(payload))
	buf[0] = kind
	binary.BigEndian.PutUint32(buf[1:5], uint32(len(payload)))
	copy(buf[5:], payload)
	return buf
}
func readPacket(c io.Reader, limit uint32) (byte, []byte, error) {
	var header [5]byte
	if _, err := io.ReadFull(c, header[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(header[1:])
	if n > limit || (header[0] != 'J' && n > 16384) {
		return 0, nil, errors.New("oversize")
	}
	data := make([]byte, n)
	_, err := io.ReadFull(c, data)
	return header[0], data, err
}
func (p *peer) send(msg string) {
	select {
	case p.queue <- packet('T', []byte(msg)):
	default:
		go p.Close()
	}
}
func (p *peer) buzz(ms, power int) {
	select {
	case <-p.closed:
		return
	default:
	}
	select {
	case p.queue <- packet('T', []byte(fmt.Sprintf("BUZZ %d %d", ms, power))):
	default:
	}
}
func (p *peer) writer() {
	for {
		select {
		case <-p.closed:
			return
		case data := <-p.queue:
			p.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if _, err := p.Write(data); err != nil {
				p.Close()
				return
			}
		}
	}
}
func (b *bridge) serve(ln net.Listener, c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(6 * time.Second))
	kind, data, err := readPacket(c, 256)
	if err != nil || kind != 'T' || !utf8.Valid(data) {
		return
	}
	fields := strings.SplitN(string(data), " ", 3)
	b.Lock()
	if b.ln != ln || b.paused || len(b.peers) >= maxPhones || len(fields) != 3 || fields[0] != "MOBILEINPUT/1" || time.Now().After(b.expiry) || subtle.ConstantTimeCompare([]byte(fields[1]), []byte(b.token)) != 1 {
		b.Unlock()
		c.Write(packet('T', []byte("EXPIRED")))
		return
	}
	b.next++
	ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	p := &peer{device: device{ID: b.next, Name: fields[2], IP: ip, Mode: "home", Channel: "stereo", Ping: -1}, Conn: c, queue: make(chan []byte, 16), closed: make(chan struct{})}
	b.peers[p.ID] = p
	b.renew()
	p.send("OK")
	b.Unlock()
	go p.writer()
	defer func() { b.Lock(); defer b.Unlock(); b.drop(p) }()
	for {
		c.SetReadDeadline(time.Now().Add(9 * time.Second))
		kind, data, err = readPacket(c, maxFrame)
		if err != nil {
			return
		}
		b.Lock()
		if b.peers[p.ID] != p {
			b.Unlock()
			return
		}
		switch kind {
		case 'T':
			if utf8.Valid(data) {
				b.command(p, string(data))
			}
		case 'J':
			if !b.paused && p.Mode == "camera" {
				p.video(data)
			}
		}
		b.Unlock()
	}
}
func (p *peer) video(data []byte) {
	now := time.Now()
	if now.Sub(p.lastFrame) < 33*time.Millisecond {
		return
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 1920 || cfg.Height > 1920 {
		return
	}
	if p.Camera == "" {
		p.Camera = secret()
		p.lastFPS = now
	}
	p.frame = data
	p.lastFrame = now
	p.Frames++
	p.frameCount++
	if sec := now.Sub(p.lastFPS).Seconds(); sec >= 1 {
		p.FPS = int(math.Round(float64(p.frameCount) / sec))
		p.lastFPS = now
		p.frameCount = 0
	}
}
func (b *bridge) release(p *peer, closeGame bool) {
	p.Mask, p.X, p.Y = 0, 0, 0
	p.lastHold = time.Time{}
	if p.game != nil {
		p.game.update(0, 0, 0)
		if closeGame {
			p.game.close()
			p.game = nil
		}
	}
	b.keys()
}
func (b *bridge) keys() bool {
	all := 0
	for _, p := range b.peers {
		if p.game == nil {
			all |= p.Mask
		}
	}
	if b.held == all {
		return true
	}
	// Track successes individually so a partial OS failure cannot orphan a down key.
	for i := 0; i < keyCount; i++ {
		bit := 1 << i
		if (all^b.held)&bit != 0 && (b.simulate || inputKeys(b.held, b.held^bit)) {
			b.held ^= bit
		}
	}
	return b.held == all
}
func (b *bridge) tick() {
	b.Lock()
	defer b.Unlock()
	for _, p := range b.peers {
		if !p.lastHold.IsZero() && time.Since(p.lastHold) > 700*time.Millisecond {
			b.release(p, false)
		}
		if p.Camera != "" && time.Since(p.lastFrame) > 3*time.Second {
			p.Camera = ""
			p.frame = nil
			p.FPS = 0
		}
	}
	b.keys()
}
func (b *bridge) pause() {
	b.paused = !b.paused
	b.renew()
	for _, p := range b.peers {
		if b.paused {
			b.mode(p, "home")
			p.send("PAUSED")
		} else {
			p.send("RESUMED")
		}
	}
}
func (b *bridge) mode(p *peer, mode string) {
	b.release(p, true)
	p.Mode, p.Status = mode, ""
	p.Camera = ""
	p.frame = nil
	p.FPS = 0
	p.frameCount = 0
	p.Data = nil
	p.Hall = ""
	p.Caps = 0
	p.mirror = mirror{}
	if mode == "pad" || mode == "wheel" {
		if b.virtual && !b.simulate {
			p.game = newController(p.buzz)
		}
		if p.game != nil {
			p.Status = "模拟手柄"
			p.send("OUTPUT virtual")
		} else {
			p.Status = "键盘映射"
			p.send("OUTPUT keys")
		}
	}
}
func integer(s string, lo, hi int) (int, bool) {
	v, err := strconv.Atoi(s)
	return v, err == nil && v >= lo && v <= hi
}
func (b *bridge) command(p *peer, s string) {
	cmd, arg, _ := strings.Cut(s, " ")
	f := strings.Fields(arg)
	if cmd == "SYNC" && len(f) == 2 {
		stamp, e := strconv.ParseInt(f[0], 10, 64)
		rtt, ok := integer(f[1], -1, 9999)
		if e == nil && ok {
			p.Ping = rtt
			p.send(fmt.Sprintf("CLOCK %d %d", stamp, time.Now().UnixMilli()))
		}
		return
	}
	if b.paused {
		if cmd == "SEND" || cmd == "TEXT" {
			p.send("TEXT PAUSED")
		}
		return
	}
	switch cmd {
	case "MODE":
		switch arg {
		case "home", "text", "touch", "pad", "wheel", "field", "audio", "camera":
			b.mode(p, arg)
		}
	case "CHANNEL":
		if p.Mode == "audio" && (arg == "L" || arg == "R" || arg == "stereo") {
			p.Channel = arg
		}
	case "NEW":
		p.mirror = mirror{}
	case "SEND", "TEXT":
		if p.Mode != "text" {
			p.send("TEXT INVALID")
			return
		}
		raw, e := base64.RawURLEncoding.DecodeString(arg)
		if e != nil || !validText(string(raw)) || (cmd == "SEND" && len(raw) == 0) {
			p.send("TEXT INVALID")
			return
		}
		write := writeText
		if b.simulate {
			write = func(change) (uintptr, string) { return 1, "OK" }
		}
		result := p.mirror.update(string(raw), write)
		if cmd == "SEND" {
			if result != "OK" {
				if copyText(string(raw)) {
					result = "CLIP"
				} else {
					result = "COPY_FAILED"
				}
			}
			if result == "OK" || result == "CLIP" {
				p.mirror = mirror{}
			}
		}
		p.Status = result
		p.send("TEXT " + result)
		p.Events++
	case "MOVE":
		if p.Mode != "touch" || len(f) != 3 {
			return
		}
		x, a := integer(f[0], -500, 500)
		y, d := integer(f[1], -500, 500)
		w, c := integer(f[2], -8, 8)
		if a && d && c {
			if !b.simulate && !inputMove(x, y, w) {
				p.fail()
			}
			p.X = x
			p.Y = y
			p.Events++
		}
	case "HOLD":
		if len(f) != 3 {
			return
		}
		mask, a := integer(f[0], 0, (1<<keyCount)-1)
		x, d := integer(f[1], -1000, 1000)
		y, c := integer(f[2], -1000, 1000)
		if !a || !d || !c {
			return
		}
		switch p.Mode {
		case "touch":
			mask &= mouseMask
		case "pad", "wheel":
			mask &^= mouseMask
		default:
			return
		}
		if p.Mask != mask || p.X != x || p.Y != y {
			p.Events++
		}
		p.Mask, p.X, p.Y = mask, x, y
		p.lastHold = time.Now()
		if p.game != nil {
			if p.Mode == "pad" {
				// WASD already drives the left stick and should not fire triggers.
				mask &^= 15
			} else if mask&(1<<10) != 0 {
				mask = (mask &^ (1 << 10)) | (1 << 5) // wheel handbrake = B
			}
			p.game.update(mask, x, y)
		} else if !b.keys() {
			p.fail()
		}
	case "FIELD":
		if p.Mode != "field" || len(f) != 11 {
			return
		}
		flags, ok := integer(f[0], 0, 15)
		if !ok {
			return
		}
		values := make([]float64, 9)
		for i := range values {
			v, e := strconv.ParseFloat(f[i+1], 64)
			if e != nil || math.IsNaN(v) || math.Abs(v) > 1e7 {
				return
			}
			values[i] = v
		}
		if len(f[10]) > 24 {
			return
		}
		p.Data, p.Caps, p.Hall = values, flags, f[10]
		p.Events++
	}
}
func (p *peer) fail() {
	if p.Status != "系统未接受输入" {
		p.Status = "系统未接受输入"
		p.send("ERROR input")
	}
}
func (b *bridge) devices() []device {
	out := make([]device, 0, len(b.peers))
	for _, p := range b.peers {
		out = append(out, p.device)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
