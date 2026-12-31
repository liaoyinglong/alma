package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/proxy"
)

func TestLiteMainChatProxy(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("ALMA_GO_LAZY_NODE", "1")
	t.Setenv("ALMA_USER_DATA_DIR", t.TempDir())
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	s.early.Store(true)
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		io.WriteString(w, r.Method+" "+r.URL.RequestURI()+" "+string(body))
	}))
	defer node.Close()
	s.Proxy = proxy.New(node.Listener.Addr().String, func(context.Context) error { return nil })
	const mainChat = "/api/lite/main-chat"
	const manage = mainChat + "/manage"
	const query = "?threadId=existing%2Bthread%2F1"
	m := nodeRoutes()
	for _, tc := range []struct{ method, path, query string }{
		{"GET", mainChat, ""},
		{"POST", mainChat, ""},
		{"GET", manage, query},
		{"POST", manage, query},
	} {
		method, path := tc.method, tc.path
		target := path + tc.query
		// An idle Go front end answers unknown, bodyless requests with 404.
		known := false
		for i, match := range m.http {
			if rowTakesMethod(m.methods[i], method) && match(splitPath(path), path) {
				known = true
				break
			}
		}
		if !known {
			t.Fatalf("missing Node route for %s %s", method, path)
		}
		body := ""
		if method == "POST" {
			body = `{"threadId":"existing"}`
		}
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Host = "127.0.0.1"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != method+" "+target+" "+body {
			t.Fatalf("%s %s: %d %s", method, target, w.Code, w.Body.String())
		}
	}
}
