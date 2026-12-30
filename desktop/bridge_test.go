package main

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"github.com/skip2/go-qrcode"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func suite(t *testing.T) (*bridge, *panel) {
	b := &bridge{simulate: true}
	if err := b.start("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Lock(); b.stopLocked(); b.Unlock() })
	return b, &panel{bridge: b, auth: secret(), host: "127.0.0.1:9000"}
}

type client struct {
	*tls.Conn
	t *testing.T
}

func (c client) expect(prefix string) {
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	k, d, e := readPacket(c, maxFrame)
	if e != nil || k != 'T' || !strings.HasPrefix(string(d), prefix) {
		c.t.Fatalf("expected %s, got %c %q %v", prefix, k, d, e)
	}
}
func (c client) send(s string) {
	c.t.Helper()
	if _, e := c.Write(packet('T', []byte(s))); e != nil {
		c.t.Fatal(e)
	}
}
func (c client) sync() { c.send("SYNC 101 5"); c.expect("CLOCK 101 ") }
func connect(t *testing.T, b *bridge, token string) client {
	// Test-only loopback transport. The Android test separately exercises pinning.
	conn, e := tls.Dial("tcp4", b.addr, &tls.Config{InsecureSkipVerify: true})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { conn.Close() })
	c := client{conn, t}
	c.send("MOBILEINPUT/1 " + token + " unit-test")
	return c
}
func join(t *testing.T, b *bridge) client {
	b.Lock()
	token := b.token
	b.Unlock()
	c := connect(t, b, token)
	c.expect("OK")
	return c
}
func post(a *panel, path string, body []byte, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://"+a.host+"/api/"+path, bytes.NewReader(body))
	r.Header.Set("X-MobileInput", key)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func TestPeers(t *testing.T) {
	b, a := suite(t)
	token := b.token
	c := join(t, b)
	connect(t, b, token).expect("EXPIRED")
	d := join(t, b)
	for _, conn := range []client{c, d} {
		conn.send("MODE pad")
		conn.expect("OUTPUT keys")
		conn.send("HOLD 1 -1 9")
		conn.sync()
	}
	c.send("MODE home")
	c.sync()
	b.Lock()
	if b.held != 1 || len(b.peers) != 2 {
		t.Error("did not preserve second hold")
	}
	b.peers[2].lastHold = time.Now().Add(-time.Second)
	b.Unlock()
	b.tick()
	b.Lock()
	if b.held != 0 {
		t.Error("watchdog")
	}
	b.Unlock()
	d.send("HOLD 7 1 1")
	d.sync()
	if post(a, "pause", nil, "bad").Code != 403 {
		t.Fatal("unauthorized")
	}
	post(a, "pause", nil, a.auth)
	c.expect("PAUSED")
	d.expect("PAUSED")
	c.send("MODE pad")
	c.send("HOLD 1 1 1")
	c.sync()
	b.Lock()
	if b.held != 0 || b.qr() != "" {
		t.Error("paused")
	}
	b.Unlock()
	post(a, "pause", nil, a.auth)
	c.expect("RESUMED")
	d.expect("RESUMED")
	c.send("MODE touch")
	c.send("HOLD 2049 0 0")
	c.sync()
	b.Lock()
	if b.held != 2048 {
		t.Error("mode did not restrict key mask")
	}
	b.Unlock()
	c.Close()
	for i := 0; i < 100; i++ {
		b.Lock()
		ok := b.held == 0 && len(b.peers) == 1
		b.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("disconnect release")
}
func TestAudioSensorVideo(t *testing.T) {
	b, a := suite(t)
	c, d := join(t, b), join(t, b)
	c.send("MODE field")
	c.send("FIELD 15 1 2 3 4 5 6 7 8 9 1")
	c.send("FIELD 15 NaN 2 3 4 5 6 7 8 9 1")
	c.sync()
	b.Lock()
	p := b.peers[1]
	if p.Events != 1 || p.Data[8] != 9 || p.Hall != "1" {
		t.Error("sensor parsing")
	}
	b.Unlock()
	for _, cl := range []client{c, d} {
		cl.send("MODE audio")
		cl.sync()
	}
	post(a, "channel?id=1&ch=L", nil, a.auth)
	c.expect("CHANNEL L")
	post(a, "channel?id=2&ch=R", nil, a.auth)
	d.expect("CHANNEL R")
	audio := []byte{0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4}
	binary.BigEndian.PutUint64(audio, uint64(time.Now().UnixMilli()+220))
	post(a, "pcm", audio, a.auth)
	for _, cl := range []client{c, d} {
		cl.SetReadDeadline(time.Now().Add(time.Second))
		k, x, e := readPacket(cl, maxFrame)
		if e != nil || k != 'A' || !bytes.Equal(x, audio) {
			t.Fatal("audio delivery")
		}
	}
	post(a, "buzz?id=1", nil, a.auth)
	c.expect("BUZZ 210 190")
	c.send("MODE camera")
	var jpegBuf bytes.Buffer
	jpeg.Encode(&jpegBuf, image.NewRGBA(image.Rect(0, 0, 32, 24)), nil)
	c.Write(packet('J', jpegBuf.Bytes()))
	c.sync()
	b.Lock()
	key := p.Camera
	b.Unlock()
	if key == "" {
		t.Fatal("camera missing")
	}
	srv := httptest.NewServer(a)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/live/"+key, nil)
	req.Host = a.host
	resp, e := srv.Client().Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	c.send("MODE home")
	c.sync()
	raw, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(raw, jpegBuf.Bytes()) {
		t.Fatal("MJPEG")
	}
	resp, e = srv.Client().Do(req)
	if e != nil || resp.StatusCode != 404 {
		t.Fatal("stream URL not revoked")
	}
	resp.Body.Close()
}
func TestValidation(t *testing.T) {
	if _, _, err := readPacket(bytes.NewReader([]byte{'J', 255, 255, 255, 255}), maxFrame); err == nil {
		t.Fatal("packet limit")
	}
	if validText("a\x00b") || !validText("中文🙂\n") || validText(strings.Repeat("文", 2001)) {
		t.Fatal("text limits")
	}
	c := diff("中👨‍👩‍👧", "中好")
	if c.remove != 1 || c.insert != "好" {
		t.Error("grapheme")
	}
	m := new(mirror)
	calls := 0
	write := func(c change) (uintptr, string) { calls++; return 7, "OK" }
	m.update("你好", write)
	m.update("你好", write)
	if calls != 1 {
		t.Fatal("duplicate send")
	}
}
func TestAndroid(t *testing.T) {
	jdk := os.Getenv("TEST_JDK")
	if jdk == "" {
		t.Skip("set TEST_JDK to run Android client tests after APK build")
	}
	nets := addresses()
	if len(nets) == 0 {
		t.Fatal("no private network")
	}
	b := &bridge{simulate: true}
	if e := b.start(nets[0].ip); e != nil {
		t.Fatal(e)
	}
	defer func() { b.Lock(); b.stopLocked(); b.Unlock() }()
	dir := t.TempDir()
	name := filepath.Join(dir, "pair.png")
	b.Lock()
	qr := b.qr()
	b.Unlock()
	if e := qrcode.WriteFile(qr, qrcode.Medium, 320, name); e != nil {
		t.Fatal(e)
	}
	cp := strings.Join([]string{dir, "../.tools/apk/classes", "../.tools/core-3.5.3.jar"}, string(os.PathListSeparator))
	run := func(bin string, args ...string) {
		out, e := exec.Command(filepath.Join(jdk, "bin", bin), args...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s %v", out, e)
		}
		t.Log(string(out))
	}
	run("javac", "-encoding", "UTF-8", "-cp", cp, "-d", dir, "../tests/ClientCheck.java")
	run("java", "-cp", cp, "cn.ghz.mobileinput.ClientCheck", name)
	if _, err := os.Stat("../.tools/ui/qr.png"); err == nil {
		run("java", "-cp", cp, "cn.ghz.mobileinput.ClientCheck", "../.tools/ui/qr.png", "decode-only")
	}
}
