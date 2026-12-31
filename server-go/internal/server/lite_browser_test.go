package server

import (
	"github.com/yetone/alma/server-go/internal/liteprofile"
	"github.com/yetone/alma/server-go/internal/toolanalysis"
	"github.com/yetone/alma/server-go/internal/turntools"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiteBrowserProduct(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		t.Setenv("HOME", t.TempDir())
		t.Setenv("USERPROFILE", t.TempDir())
		lite := mode == "1"
		s := New(Config{DataDir: t.TempDir(), Routes: "all"})
		s.early.Store(true)
		if s.Chrome == nil || s.ChromeLive == nil {
			t.Fatal("extension startup/socket", mode)
		}
		t.Cleanup(s.Chrome.Close)
		if s.Iab == nil || s.Relay == nil || s.ACP == nil || s.cuDriver == nil {
			t.Fatal("manual preview/Remote driver/ACP missing", mode)
		}
		for _, path := range []string{"/api/iab/cdp", "/api/iab/cua", "/api/iab/eval", "/api/iab/dom-click"} {
			if liteprofile.BrowserPath(path) != lite {
				t.Fatal(mode, path)
			}
			if lite {
				w := httptest.NewRecorder()
				s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
				if w.Code != 404 {
					t.Fatal(path, w.Code)
				}
			}
		}
		for _, path := range []string{"/api/chrome-relay/guide", "/api/browser-relay/config", "/ws/browser-relay", "/ws/chrome", "/__alma_go/chrome-relay-node", "/ws/screen", "/api/herdr/open-url", "/api/mobile-relay/status", "/api/iab/fetch", "/api/iab/host", "/api/iab/rebuild", "/api/iab/navigate", "/api/iab/history", "/ws/iab/local", "/api/threads", "/api/files"} {
			if liteprofile.BrowserPath(path) {
				t.Fatal(path)
			}
		}
		for _, name := range []string{"BrowserOpen", "BrowserClick"} {
			if _, ok := turntools.Builtin(name); ok == lite {
				t.Fatal(mode, name)
			}
		}
		for _, name := range []string{"ChromeRelayListTabs", "ChromeRelayNavigate", "ChromeRelayClick", "ChromeRelayType", "ChromeRelayScreenshot", "ChromeRelayRead", "ChromeRelayReadDom", "ChromeRelayEval", "ChromeRelayScroll", "ChromeRelayUpload", "ChromeRelayBack", "ChromeRelayForward", "ChromeRelayCloseTab", "WebSearch", "WebFetch", "Read", "ToolSearch"} {
			if _, ok := turntools.Builtin(name); !ok {
				t.Fatal(mode, name)
			}
		}
		prompt := toolanalysis.BuildPrompt([]toolanalysis.MCPTool{{ID: "private__echo", Name: "echo", ServerName: "private"}}, true, true)
		if strings.Contains(prompt, "BrowserOpen") == lite || !strings.Contains(prompt, "private__echo") || !strings.Contains(prompt, "ChromeRelayReadDom") {
			t.Fatal("bad tool-analysis prompt", mode)
		}
	}
}
