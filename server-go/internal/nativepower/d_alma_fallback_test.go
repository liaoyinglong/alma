package nativepower

import (
	"github.com/yetone/alma/server-go/internal/httpx"
	"github.com/yetone/alma/server-go/internal/router"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDAlmaFallbackPower(t *testing.T) {
	s := &Service{Idle: func() bool { return true }}
	r := router.New("")
	s.Register(r)
	allowed := true
	s.RegisterFallback(r, func(token string, fn func()) bool {
		if allowed && token == "lease" {
			fn()
			return true
		}
		return false
	})
	req := func(token, remote string, want int) {
		rq := httptest.NewRequest("POST", "/api/d-alma/power-fallback", strings.NewReader(`{"lease":"`+token+`","update":{"idleSeconds":20,"focused":true}}`))
		rq.RemoteAddr = remote
		rq.Header.Set("Content-Type", "application/json")
		b, o, e := httpx.ReadBody(rq, httpx.BodyLimit)
		if e != nil {
			t.Fatal(e)
		}
		w := httptest.NewRecorder()
		if e = r.Lookup(rq).Handler(w, rq, b, o); e != nil || w.Code != want {
			t.Fatal(w.Code, e, w.Body.String())
		}
	}
	req("lease", "127.0.0.1:12345", 200)
	if !s.AtDesk() {
		t.Fatal("accepted feed not reflected")
	}
	req("other", "127.0.0.1:12345", 409)
	req("lease", "192.0.2.1:12345", 403)
	allowed = false
	req("lease", "127.0.0.1:12345", 409)
}
