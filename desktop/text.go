package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"

	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"

	"math/big"
	"net"
	"sort"
	"strings"

	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

const pairLifetime = 5 * time.Minute
const maxChars = 2000

type network struct {
	ip     string
	weight int
}

func addresses() []network {
	var out []network
	ifs, _ := net.Interfaces()
	for _, nic := range ifs {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(nic.Name)
		score := 0
		for _, v := range []string{"wi-fi", "wireless", "wlan", "鏃犵嚎", "wlp"} {
			if strings.Contains(name, v) {
				score += 10
			}
		}
		for _, v := range []string{"virtual", "vmware", "vethernet", "docker", "virbr", "vbox", "tailscale", "tun", "vpn", "wsl", "br-"} {
			if strings.Contains(name, v) {
				score -= 40
			}
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && ip.To4() != nil && ip.IsPrivate() {
				out = append(out, network{ip.String(), score})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	return out
}

func identity() (*tls.Config, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	cert := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	cert.Subject = pkix.Name{CommonName: "MobileInput WiFi"}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, key.Public(), key)
	if err != nil {
		return nil, "", err
	}
	fingerprint := sha256.Sum256(der)
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
	return cfg, base64.RawURLEncoding.EncodeToString(fingerprint[:]), nil
}

func validText(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxChars {
		return false
	}
	for _, r := range s {
		if (unicode.IsControl(r) && r != '\n') || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

// The phone sends complete snapshots. Only change the suffix of the current
// segment. No network command can request arbitrary keys or a deletion count.
type mirror struct {
	text      string
	target    uintptr
	uncertain bool
}
type change struct {
	target       uintptr
	remove       int
	insert       string
	before, full string
}

func diff(old, next string) change {
	a, b := uniseg.NewGraphemes(old), uniseg.NewGraphemes(next)
	end := 0
	for a.Next() && b.Next() && a.Str() == b.Str() {
		_, end = a.Positions()
	}
	return change{remove: uniseg.GraphemeClusterCount(old[end:]), insert: next[end:], before: old, full: next}
}
func (m *mirror) update(next string, write func(change) (uintptr, string)) string {
	if m.uncertain {
		return "RESET"
	}
	if m.text == next {
		return "OK"
	}
	step := diff(m.text, next)
	step.target = m.target
	target, result := write(step)
	if result == "OK" {
		m.text = next
		m.target = target
		if next == "" {
			m.target = 0
		}
	} else if result == "RESET" {
		m.uncertain = true
	}
	return result
}
