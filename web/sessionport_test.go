package web

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/librespeed/speedtest/database/schema"
)

func TestRecordSessionPort(t *testing.T) {
	const uuid = "0193e0a1-1111-7222-8333-444455556666"
	r := chi.NewRouter()
	r.Use(keepConnAddr)
	r.Use(middleware.RealIP)
	r.HandleFunc("/empty", empty)
	r.Get("/garbage", garbage)

	cases := []struct {
		name, method, url, remote, xRealIP string
		want                               string // endpoint．空なら記録しない
		wantIP                             string
	}{
		{"download", "GET", "/garbage?ckSize=1&uuid=" + uuid, "192.0.2.1:5000", "", "/garbage", "192.0.2.1"},
		{"upload", "POST", "/empty?uuid=" + uuid, "[2001:db8::1]:5000", "", "/empty", "2001:db8::1"},
		{"v4-mapped", "POST", "/empty?uuid=" + uuid, "[::ffff:192.0.2.1]:5000", "", "/empty", "192.0.2.1"},
		{"spoofed header is ignored", "POST", "/empty?uuid=" + uuid, "192.0.2.1:5000", "198.51.100.9", "/empty", "192.0.2.1"},
		{"ping", "GET", "/empty?uuid=" + uuid, "192.0.2.1:5000", "", "", ""},
		{"no uuid", "POST", "/empty", "192.0.2.1:5000", "", "", ""},
		{"bad uuid", "POST", "/empty?uuid=00000-00000-00000-00000-00000", "192.0.2.1:5000", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessionPortQueue = make(chan schema.SessionPort, 1)
			defer func() { sessionPortQueue = nil }()
			req := httptest.NewRequest(c.method, c.url, strings.NewReader("x"))
			req.RemoteAddr = c.remote
			if c.xRealIP != "" {
				req.Header.Set("X-Real-IP", c.xRealIP)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d", w.Code)
			}
			select {
			case p := <-sessionPortQueue:
				if p.Endpoint != c.want || p.SessionUUID != uuid || p.ClientPort != 5000 || net.IP(p.ClientIP).String() != c.wantIP {
					t.Errorf("unexpected record: %+v", p)
				}
				if strings.Contains(c.wantIP, ".") && len(p.ClientIP) != 4 {
					t.Errorf("IPv4 must be 4 bytes, got %d", len(p.ClientIP))
				}
			default:
				if c.want != "" {
					t.Error("not recorded")
				}
			}
		})
	}
}

func TestRecordSessionPortDoesNotBlock(t *testing.T) {
	sessionPortQueue = make(chan schema.SessionPort) // 受け手なし
	defer func() { sessionPortQueue = nil }()
	h := keepConnAddr(http.HandlerFunc(empty))
	req := httptest.NewRequest("POST", "/empty?uuid=0193e0a1-1111-7222-8333-444455556666", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)
}
