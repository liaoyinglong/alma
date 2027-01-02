package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// This local settings capability isn't valid across browser, relay or SSH transports.
var ErrDejaUnavailable = errors.New("D-Alma local history integration is unavailable")

// DejaActionError contains only allowlisted server status codes, never raw response text.
type DejaActionError string

func (e DejaActionError) Error() string { return string(e) }

type DejaHistoryStatus struct {
	Enabled         bool   `json:"enabled"`
	Busy            bool   `json:"busy"`
	Available       bool   `json:"available"`
	LastSuccess     string `json:"lastSuccess"`
	Error           string `json:"error"`
	Processed       int    `json:"processed"`
	Skipped         int    `json:"skipped"`
	BackfillPending bool   `json:"backfillPending"`
}

func (c *Client) dejaEndpoint() string {
	if c == nil || c.Remote || runtime.GOOS == "js" {
		return ""
	}
	u, e := url.Parse(c.Base)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return ""
	}
	ip, e := netip.ParseAddr(u.Hostname())
	if e != nil || !ip.IsLoopback() || ip.Zone() != "" || u.Port() == "" {
		return ""
	}
	u.Path = "/api/lite/deja/history"
	return u.String()
}
func (c *Client) CanManageDejaHistory() bool { return c.dejaEndpoint() != "" }

// No proxy, redirect, shared authentication, cookies, browser or tunnel. The consent
// capability never appears in the URL, in returned errors, or in logs.
var dejaHTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil, IdleConnTimeout: 15 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *Client) DejaHistory(ctx context.Context, action string) (s DejaHistoryStatus, err error) {
	endpoint := c.dejaEndpoint()
	if endpoint == "" {
		return s, ErrDejaUnavailable
	}
	var reader io.Reader
	method := http.MethodGet
	if action != "" {
		switch action {
		case "backfill", "retry", "enable", "disable":
		default:
			return s, ErrDejaUnavailable
		}
		method = http.MethodPost
		body, _ := json.Marshal(map[string]string{"action": action})
		reader = bytes.NewReader(body)
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		return s, ErrDejaUnavailable
	}
	path := filepath.Join(dir, "D-Alma", "deja-history", "consent")
	fi, e := os.Lstat(path)
	if e != nil || !fi.Mode().IsRegular() || fi.Size() < 1 || fi.Size() > 512 || (runtime.GOOS != "windows" && fi.Mode().Perm()&0077 != 0) {
		return s, ErrDejaUnavailable
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return s, ErrDejaUnavailable
	}
	token := strings.TrimSpace(string(raw))
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return s, ErrDejaUnavailable
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if e != nil {
		return s, ErrDejaUnavailable
	}
	req.Header.Set("X-D-Alma-Local-Consent", token)
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := dejaHTTP.Do(req)
	if e != nil {
		return s, ErrDejaUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var msg struct{ Error string }
		if action != "" && json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&msg) == nil {
			switch msg.Error {
			case "busy", "missing_deja", "history_unavailable", "checkpoint_failed", "nothing_pending":
				return s, DejaActionError(msg.Error)
			}
		}
		return s, ErrDejaUnavailable
	}
	var wire struct {
		DejaHistoryStatus
		Available *bool `json:"available"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&wire) != nil || wire.Available == nil {
		return s, ErrDejaUnavailable
	}
	s = wire.DejaHistoryStatus
	s.Available = *wire.Available
	return s, nil
}
