package main

import (
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed web/*
var files embed.FS

type controller interface {
	update(mask, x, y int)
	close()
}
type panel struct {
	*bridge
	host, auth string
	last       atomic.Int64
	quit       chan struct{}
}
type snapshot struct {
	Addr, OS, QR, Token string
	Seconds             int
	Paused, Virtual     bool
	Networks            []string
	Devices             []device
}

func (a *panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
	if r.Host != a.host {
		http.Error(w, "host", 403)
		return
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/live/") {
		a.stream(w, r)
		return
	}
	if !strings.HasPrefix(path, "/api/") {
		f, _ := fs.Sub(files, "web")
		http.FileServer(http.FS(f)).ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("X-MobileInput") != a.auth {
		http.Error(w, "locked", 403)
		return
	}
	b := a.bridge
	q := r.URL.Query()
	if path == "/api/pcm" {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
		if err != nil || len(raw) <= 8 || len(raw)%4 != 0 {
			return
		}
		when := int64(binary.BigEndian.Uint64(raw[:8]))
		delta := when - time.Now().UnixMilli()
		if delta < -50 || delta > 1200 {
			return
		}
		b.Lock()
		defer b.Unlock()
		if b.paused {
			return
		}
		pkt := packet('A', raw)
		for _, p := range b.peers {
			if p.Mode == "audio" && len(p.queue) < 6 {
				p.queue <- pkt
			}
		}
		return
	}
	if path == "/api/nic" {
		for _, nic := range addresses() {
			if nic.ip == q.Get("ip") {
				if err := b.start(nic.ip); err != nil {
					http.Error(w, "bind", 409)
				}
				return
			}
		}
		http.Error(w, "unknown", 400)
		return
	}
	b.Lock()
	defer b.Unlock()
	id, _ := integer(q.Get("id"), 1, 1<<30)
	p := b.peers[id]
	switch path {
	case "/api/state":
		a.last.Store(time.Now().Unix())
		qr := b.qr()
		v := snapshot{Addr: b.addr, OS: runtime.GOOS, Paused: b.paused, Virtual: b.virtual, Seconds: max(0, int(time.Until(b.expiry).Seconds())), Devices: b.devices()}
		if q.Has("net") {
			for _, n := range addresses() {
				v.Networks = append(v.Networks, n.ip)
			}
		}
		if qr != "" {
			v.Token = b.token
			if b.token != q.Get("known") {
				png, err := qrcode.Encode(qr, qrcode.Medium, -12)
				if err == nil {
					v.QR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
				}
			}
		}
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	case "/api/detach":
		// Revoke access immediately when the console closes. Allow a short reload window.
		for _, peer := range b.peers {
			b.drop(peer)
		}
		b.renew()
		a.last.Store(time.Now().Unix() - 97)
	case "/api/rotate":
		b.renew()
	case "/api/pause":
		b.pause()
	case "/api/virtual":
		b.virtual = !b.virtual
		for _, d := range b.peers {
			if d.Mode == "wheel" || d.Mode == "pad" {
				b.mode(d, d.Mode)
			}
		}
	case "/api/buzz":
		if p != nil && !b.paused {
			p.buzz(210, 190)
		}
	case "/api/beat":
		level, ok := integer(q.Get("v"), 1, 255)
		if ok && !b.paused {
			for _, d := range b.peers {
				if d.Mode == "wheel" || d.Mode == "pad" {
					d.buzz(65, level)
				}
			}
		}
	case "/api/kick":
		if p != nil {
			b.drop(p)
		}
	case "/api/channel":
		ch := q.Get("ch")
		if p != nil && p.Mode == "audio" && (ch == "L" || ch == "R" || ch == "stereo") {
			p.Channel = ch
			p.send("CHANNEL " + ch)
		}
	case "/api/quit":
		select {
		case a.quit <- struct{}{}:
		default:
		}
	default:
		http.NotFound(w, r)
	}
}

func (a *panel) stream(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || (r.Header.Get("Sec-Fetch-Site") == "cross-site") {
		http.Error(w, "denied", 403)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/live/")
	var last int
	ticker := time.NewTicker(32 * time.Millisecond)
	defer ticker.Stop()
	for {
		a.Lock()
		var frame []byte
		n := 0
		for _, d := range a.peers {
			if key != "" && key == d.Camera {
				frame = d.frame
				n = d.Frames
				break
			}
		}
		a.Unlock()
		if frame == nil {
			if last == 0 {
				http.NotFound(w, r)
			}
			return
		}
		if n != last {
			if last == 0 {
				w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=mobileinput")
			}
			last = n
			http.NewResponseController(w).SetWriteDeadline(time.Now().Add(4 * time.Second))
			fmt.Fprintf(w, "--mobileinput\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(frame))
			if _, err := w.Write(frame); err != nil {
				return
			}
			fmt.Fprint(w, "\r\n")
			w.(http.Flusher).Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
func main() {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)
		return
	}
	b := new(bridge)
	a := &panel{bridge: b, host: l.Addr().String(), auth: secret(), quit: make(chan struct{}, 1)}
	for _, nic := range addresses() {
		if b.start(nic.ip) == nil {
			break
		}
	}
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, IdleTimeout: 12 * time.Second}
	go srv.Serve(l)
	url := "http://" + a.host + "/#" + a.auth
	if len(os.Args) > 1 && os.Args[1] == "--no-open" {
		fmt.Println(url)
	} else {
		cmd := exec.Command("xdg-open", url)
		if runtime.GOOS == "windows" {
			cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
		}
		if e := cmd.Start(); e != nil {
			fmt.Println(url)
		} else {
			go cmd.Wait()
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	a.last.Store(time.Now().Unix())
	ticker := time.NewTicker(100 * time.Millisecond)
	defer func() { ticker.Stop(); b.Lock(); b.stopLocked(); b.Unlock(); srv.Close() }()
	for {
		select {
		case <-a.quit:
			time.Sleep(120 * time.Millisecond)
			return
		case <-sig:
			return
		case <-ticker.C:
			b.tick()
			if time.Now().Unix()-a.last.Load() > 105 {
				return
			}
		}
	}
}
