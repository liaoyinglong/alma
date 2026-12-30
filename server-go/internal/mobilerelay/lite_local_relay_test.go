package mobilerelay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/relaye2e"
)

// Run only when the repository's pinned local Node relay dependency is
// installed. No external service, production code/token, FCM, or account.
// The Node process receives only its own ephemeral signing secret, loopback
// binding, temporary HOME, and executable PATH.
func TestLiteLocalRelayFullTransport(t *testing.T) {
	if os.Getenv("ALMA_TEST_LOCAL_RELAY") != "1" {
		t.Skip("set ALMA_TEST_LOCAL_RELAY=1 after npm ci in relay-server")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "relay-server"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "node_modules", "alma-relay", "index.mjs")); err != nil {
		t.Fatal("install pinned local relay dependency first: ", err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	secret := randomFixtureCode(t)
	token := fixtureRelayToken(t, secret, time.Now().Add(time.Hour).Unix())
	expired := fixtureRelayToken(t, secret, time.Now().Add(-time.Hour).Unix())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	origin := "http://" + addr.String()
	httpClient := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 8 * time.Second}
	t.Cleanup(httpClient.CloseIdleConnections)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	home := t.TempDir()
	logFile, err := os.Create(filepath.Join(home, "relay.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	cmd := exec.CommandContext(ctx, node, filepath.Join(root, "index.mjs"))
	cmd.Dir = root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "HOST=127.0.0.1", "PORT=" + fmt.Sprint(addr.Port), "RELAY_TOKEN_SECRET=" + secret}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			b, _ := os.ReadFile(logFile.Name())
			t.Logf("local relay: %s", b)
		}
	}()
	healthy := false
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		if res, e := httpClient.Get(origin + "/healthz"); e == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				healthy = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !healthy {
		t.Fatal("local relay never became healthy")
	}

	// Actual pinned relay, actual Go client and a synthetic local backend.
	release := make(chan struct{})
	var releaseOnce sync.Once
	allowTail := func() { releaseOnce.Do(func() { close(release) }) }
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"ok":true}`) })
	mux.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "data: second\n\n")
		w.(http.Flusher).Flush()
	})
	mux.HandleFunc("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			http.Error(w, "read", 500)
			return
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/ws/echo", func(w http.ResponseWriter, r *http.Request) {
		c, e := websocket.Accept(w, r, nil)
		if e != nil {
			return
		}
		defer c.CloseNow()
		for {
			typ, data, e := c.Read(r.Context())
			if e != nil {
				return
			}
			if e = c.Write(r.Context(), typ, data); e != nil {
				return
			}
		}
	})
	backend := httptest.NewServer(mux)
	defer func() { allowTail(); backend.Close() }()
	backendAddr := strings.TrimPrefix(backend.URL, "http://")
	cfg := func(code, key string, e2e bool) ClientConfig {
		return ClientConfig{ServerURL: origin, ConnectCode: code, RegistrationKey: key, DeviceName: "fixture", LocalAddr: backendAddr, RelayHTTP: httpClient, E2E: e2e, Phone: true}
	}
	// Authentication is checked by the real local relay, not a mock.
	for _, key := range []string{"", expired, fixtureRelayToken(t, randomFixtureCode(t), time.Now().Add(time.Hour).Unix())} {
		bad := startClient(t, cfg(randomFixtureCode(t), key, false), fastTiming)
		waitState(t, bad, "error")
		bad.Stop()
	}
	code := randomFixtureCode(t)
	plain := startClient(t, cfg(code, token, false), fastTiming)
	waitState(t, plain, "connected")
	base := origin + "/c/" + code
	res, err := httpClient.Get(base + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("HTTP %d %q", res.StatusCode, body)
	}

	// The second SSE chunk is held until the first reaches the caller. A
	// buffered relay therefore cannot accidentally pass this test.
	res, err = httpClient.Get(base + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(res.Body)
	first, err := reader.ReadString('\n')
	allowTail()
	if err != nil || first != "data: first\n" {
		res.Body.Close()
		t.Fatalf("incremental SSE: %q %v", first, err)
	}
	tail, err := io.ReadAll(reader)
	res.Body.Close()
	if err != nil || !strings.Contains(string(tail), "data: second") {
		t.Fatalf("SSE tail %q %v", tail, err)
	}
	payload := make([]byte, 3<<20)
	if _, err = rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	res, err = httpClient.Post(base+"/api/echo", "application/octet-stream", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	body, err = io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !bytes.Equal(body, payload) {
		t.Fatalf("relay binary echo: status %d len %d error %v", res.StatusCode, len(body), err)
	}

	wsBase := strings.Replace(base, "http://", "ws://", 1)
	ws, _, err := websocket.Dial(ctx, wsBase+"/ws/echo", &websocket.DialOptions{HTTPClient: httpClient})
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range []struct {
		typ  websocket.MessageType
		data []byte
	}{{websocket.MessageText, []byte("synthetic")}, {websocket.MessageBinary, []byte{0, 1, 2, 3, 255}}} {
		if err = ws.Write(ctx, frame.typ, frame.data); err != nil {
			ws.CloseNow()
			t.Fatal(err)
		}
		typ, data, err := ws.Read(ctx)
		if err != nil || typ != frame.typ || !bytes.Equal(data, frame.data) {
			ws.CloseNow()
			t.Fatalf("WS echo: %v %v", typ, err)
		}
	}
	ws.CloseNow()
	plain.Stop()

	// Real relay's encrypted routing token and real E2E endpoint; plaintext
	// through that same token is rejected, then a fresh encrypted session
	// after the desktop reconnect reads the same synthetic backend.
	ecode := randomFixtureCode(t)
	encrypted := startClient(t, cfg(ecode, token, true), fastTiming)
	waitState(t, encrypted, "connected")
	ebase := origin + "/c/" + relaye2e.DeriveRoutingToken(ecode)
	res, err = httpClient.Get(ebase + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("plaintext on E2E pairing: %d", res.StatusCode)
	}
	fixtureEncryptedHealth(t, ctx, httpClient, ebase, ecode)
	encrypted.Stop()
	again := startClient(t, cfg(ecode, token, true), fastTiming)
	defer again.Stop()
	waitState(t, again, "connected")
	fixtureEncryptedHealth(t, ctx, httpClient, ebase, ecode)
}

func randomFixtureCode(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		t.Fatal(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func fixtureRelayToken(t *testing.T, secret string, exp int64) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	b, e := json.Marshal(map[string]any{"sub": "fixture", "email": "fixture@example.invalid", "aud": "alma-relay", "iat": time.Now().Add(-2 * time.Hour).Unix(), "exp": exp})
	if e != nil {
		t.Fatal(e)
	}
	msg := header + "." + base64.RawURLEncoding.EncodeToString(b)
	h := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(h, msg)
	return msg + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func fixtureEncryptedHealth(t *testing.T, parent context.Context, httpClient *http.Client, base, code string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, strings.Replace(base, "http://", "ws://", 1)+E2ETunnelPath, &websocket.DialOptions{HTTPClient: httpClient})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ready := make(chan struct{})
	frames := make(chan *jsonx.Object, 32)
	errs := make(chan string, 8)
	fail := func(s string) {
		select {
		case errs <- s:
		default:
		}
	}
	s := relaye2e.NewSession(relaye2e.Options{Role: relaye2e.Initiator, Code: code, StreamedBodies: true, ResponseWindow: true,
		Send: func(b []byte, text bool) {
			typ := websocket.MessageBinary
			if text {
				typ = websocket.MessageText
			}
			if e := ws.Write(ctx, typ, b); e != nil {
				fail(e.Error())
			}
		},
		OnReady: func() { close(ready) }, OnError: fail, OnFrame: func(f *jsonx.Object) {
			select {
			case frames <- f:
			case <-ctx.Done():
			}
		},
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			typ, b, e := ws.Read(ctx)
			if e != nil {
				if ctx.Err() == nil {
					fail(e.Error())
				}
				return
			}
			s.OnMessage(b, typ == websocket.MessageText)
		}
	}()
	defer func() { cancel(); ws.CloseNow(); <-done }()
	if err = s.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case e := <-errs:
		t.Fatal("E2E handshake: ", e)
	case <-ctx.Done():
		t.Fatal("E2E handshake timed out")
	}
	s.SendFrame(frameOf("t", "hreq", "id", "h", "method", "GET", "path", "/api/health", "headers", jsonx.NewObject()))
	var body bytes.Buffer
	status := false
	for {
		select {
		case f := <-frames:
			switch f.Val("t") {
			case "hres":
				status = f.Val("status") == 200.0
			case "hchunk":
				b, ok := f.Val("b").([]byte)
				if !ok {
					t.Fatal("expected binary data")
				}
				body.Write(b)
			case "hend":
				if !status || body.String() != `{"ok":true}` {
					t.Fatalf("E2E response %v %s", status, body.String())
				}
				return
			}
		case e := <-errs:
			t.Fatal("E2E: ", e)
		case <-ctx.Done():
			t.Fatal("E2E response timed out")
		}
	}
}
