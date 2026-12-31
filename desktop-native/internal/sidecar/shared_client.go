package sidecar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AttachShared is intentionally separate from StartWith. Never claims a
// port, follows a moved port, stops or starts a process, changes a daemon,
// reads database contents, or migrates data.
func AttachShared(ctx context.Context, port int, version string) (*Server, error) {
	if port == 0 {
		port = Port()
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid shared server port %d", port)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/health", nil)
	if err != nil {
		return nil, err
	}
	// The shared server is local; never use a proxy or follow a redirect.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	hc := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("No compatible Alma server at %s. Start the original Alma or the D-Alma Lite server explicitly, then Retry. See README: Shared server.", base)
	}
	defer resp.Body.Close()
	var h HealthInfo
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&h) != nil || h.Status != "ok" {
		return nil, fmt.Errorf("Alma server at %s is not ready or compatible. Retry after it is ready; D-Alma will not start another server.", base)
	}
	if h.isForeignUser() {
		return nil, fmt.Errorf("Shared port belongs to another user; refusing to attach")
	}
	if version == "" || h.Version != version || h.VersionMismatch || (h.GoVersion != "" && h.GoVersion != version) {
		return nil, fmt.Errorf("Shared server version %q (Go %q) differs from D-Alma's expected %q. Use a matching backend; no automatic upgrade.", h.Version, h.GoVersion, version)
	}
	// Older health payloads report dataDir only for a daemon, while every
	// current Alma server reports the stable device id. Match the local
	// server-owned file (read-only), including Windows, where there is no UID.
	dir := Gd1DataDir()
	id, err := os.ReadFile(filepath.Join(dir, "device-id"))
	if err != nil || h.DeviceID == "" || strings.TrimSpace(string(id)) != h.DeviceID || (h.DataDir != "" && !fa6SamePath(h.DataDir, dir)) {
		return nil, fmt.Errorf("Shared server data directory could not be verified. Use the same ALMA_DATA_DIR as the running server; D-Alma will not open or migrate its database.")
	}
	return &Server{BaseURL: base, Port: port, Owned: false, Daemon: h.Daemon, SharedHost: h.DAlmaShared, settled: true}, nil
}

// AttachOrStartShared attaches to a compatible running server on port. When
// no server is listening on port (it is completely free), it spawns the
// bundled Lite backend owned by this process so OnQuit stops it cleanly.
// When port is occupied by an incompatible or foreign server, it returns the
// attach error without killing or replacing that server.
func AttachOrStartShared(ctx context.Context, port int, version string, opts Options) (*Server, error) {
	if port == 0 {
		port = Port()
	}
	attachCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	s, attachErr := AttachShared(attachCtx, port, version)
	cancel()
	if attachErr == nil {
		return s, nil
	}
	if fa6Held(port) {
		return nil, attachErr
	}
	resolved, err := Resolve()
	if err != nil {
		return nil, attachErr
	}
	if version == "" || !resolved.Bundled || !resolved.GoServer || BundleVersion(resolved.BundleDir) != version || ServerScriptVersion(resolved.BundleDir) != version {
		return nil, attachErr
	}
	dir := Gd1DataDir()
	if port != DefaultPort && (os.Getenv("ALMA_DATA_DIR") == "" || fa6SamePath(dir, defaultDesktopDataDir())) {
		return nil, fmt.Errorf("A non-default port requires an explicit isolated ALMA_DATA_DIR")
	}
	vctx, vcancel := context.WithTimeout(ctx, 3*time.Second)
	versionCmd := exec.CommandContext(vctx, resolved.Name, "--build-version")
	versionCmd.Env = sidecarEnv(os.Environ())
	built, err := versionCmd.Output()
	vcancel()
	if err != nil || strings.TrimSpace(string(built)) != version {
		return nil, fmt.Errorf("bundled Go server version mismatch; refusing to open data")
	}
	l := &Launch{
		Source:    resolved.Source,
		Name:      resolved.Name,
		Args:      []string{"serve", "--daemon", "--port", strconv.Itoa(port), "--data-dir", dir},
		Env:       append(append([]string(nil), resolved.Env...), "ALMA_LITE=1", "D_ALMA_SERVER=1", "ALMA_VERSION="+version, "ALMA_KEYCHAIN_SERVICE=com.yetone.alma", "ALMA_TOOL_APPROVAL=ask"),
		Bundled:   resolved.Bundled,
		BundleDir: resolved.BundleDir,
		GoServer:  resolved.GoServer,
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	srv := &Server{BaseURL: base, Port: port, Owned: true, SharedHost: true}
	opts.DataDir = dir
	exited, err := srv.fa6Spawn(l, opts)
	if err != nil {
		return nil, err
	}
	if opts.OnSpawn != nil {
		opts.OnSpawn(srv)
	}
	if err := srv.fa6WaitHealthy(ctx, exited); err != nil {
		return nil, err
	}
	srv.mu.Lock()
	srv.settled = true
	srv.mu.Unlock()
	return srv, nil
}

// RunSharedBackend is an explicit foreground CLI command for the bundled
// Lite backend, not used as a fallback by the UI. --daemon is the existing
// server's strict-port mode; it binds before loading keys/opening SQLite.
func RunSharedBackend(version string) error {
	if version == "" {
		return fmt.Errorf("a stamped packaged backend is required; see README for source builds")
	}
	l, err := Resolve()
	if err != nil {
		return err
	}
	if !l.Bundled || !l.GoServer || BundleVersion(l.BundleDir) != version || ServerScriptVersion(l.BundleDir) != version {
		return fmt.Errorf("a matching bundled Go/Node server is required")
	}
	if Port() != DefaultPort && (os.Getenv("ALMA_DATA_DIR") == "" || fa6SamePath(Gd1DataDir(), defaultDesktopDataDir())) {
		return fmt.Errorf("A non-default port requires an explicit isolated ALMA_DATA_DIR")
	}
	if fa6Held(Port()) {
		return fmt.Errorf("Port %d is already occupied: no server started. Attach to the existing server instead.", Port())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	versionCmd := exec.CommandContext(ctx, l.Name, "--build-version")
	versionCmd.Env = sidecarEnv(os.Environ())
	built, err := versionCmd.Output()
	if err != nil || strings.TrimSpace(string(built)) != version {
		return fmt.Errorf("bundled Go server version mismatch; refusing to open data")
	}
	cmd := exec.Command(l.Name, "serve", "--daemon", "--port", strconv.Itoa(Port()), "--data-dir", Gd1DataDir())
	cmd.Env = append(append(sidecarEnv(os.Environ()), l.Env...), "ALMA_LITE=1", "D_ALMA_SERVER=1", "ALMA_VERSION="+version, "ALMA_KEYCHAIN_SERVICE=com.yetone.alma", "ALMA_TOOL_APPROVAL=ask")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
