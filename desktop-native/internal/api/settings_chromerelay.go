package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// ChromeRelayProfile is one registered Chrome extension installation instance.
type ChromeRelayProfile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Browser      string `json:"browser,omitempty"`
	Version      string `json:"version,omitempty"`
	Allowed      bool   `json:"allowed"`
	IsDefault    bool   `json:"isDefault"`
	Connected    bool   `json:"connected"`
	State        string `json:"state"`
	Outdated     bool   `json:"outdated,omitempty"`
	AttachedTabs int    `json:"attachedTabs"`
	LastSeenAt   int64  `json:"lastSeenAt"`
}

// ChromeRelayTabGrant is a single-tab, revocable authorization for ordinary
// background interactions on an existing user tab.
type ChromeRelayTabGrant struct {
	ID          string   `json:"id"`
	Session     string   `json:"session"`
	ProfileID   string   `json:"profileId"`
	ProfileName string   `json:"profileName"`
	TabID       int64    `json:"tabId"`
	URL         string   `json:"url"`
	Origin      string   `json:"origin"`
	Title       string   `json:"title"`
	Scope       []string `json:"scope"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason,omitempty"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
}

// ChromeRelayStatus is GET /api/chrome-relay/status.
type ChromeRelayStatus struct {
	Connected     bool    `json:"connected"`
	AttachedTabs  []int64 `json:"attachedTabs"`
	ExtensionPath string  `json:"extensionPath"`
	// n1: 3913611c
	ExtensionError string `json:"extensionError"`

	Version          string               `json:"version"`
	Browser          string               `json:"browser"`  // the one it is, or was last, in
	Outdated         bool                 `json:"outdated"` // connected, from before 2.0, and has to be reloaded once
	Seen             bool                 `json:"seen"`     // not connected now, but it has been
	Profiles         []ChromeRelayProfile `json:"profiles,omitempty"`
	DefaultProfileID string               `json:"defaultProfileId,omitempty"`
}

// ChromeRelayRenameProfile is POST /api/chrome-relay/profiles/rename.
func (c *Client) ChromeRelayRenameProfile(ctx context.Context, profileID, name string) (*ChromeRelayProfile, error) {
	var out struct {
		Profile ChromeRelayProfile `json:"profile"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/profiles/rename", map[string]any{"profileId": profileID, "name": name}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Profile, nil
}

// ChromeRelayAllowProfile is POST /api/chrome-relay/profiles/allow.
func (c *Client) ChromeRelayAllowProfile(ctx context.Context, profileID string, allowed bool) (*ChromeRelayProfile, error) {
	var out struct {
		Profile ChromeRelayProfile `json:"profile"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/profiles/allow", map[string]any{"profileId": profileID, "allowed": allowed}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Profile, nil
}

// ChromeRelayDefaultProfile is POST /api/chrome-relay/profiles/default.
func (c *Client) ChromeRelayDefaultProfile(ctx context.Context, profileID string) (*ChromeRelayProfile, error) {
	var out struct {
		Profile ChromeRelayProfile `json:"profile"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/profiles/default", map[string]any{"profileId": profileID}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Profile, nil
}

// ChromeRelayDisconnectProfile is POST /api/chrome-relay/profiles/disconnect.
func (c *Client) ChromeRelayDisconnectProfile(ctx context.Context, profileID string) error {
	return c.do(ctx, "POST", "/api/chrome-relay/profiles/disconnect", map[string]any{"profileId": profileID}, nil)
}

// ChromeRelayGrants is GET /api/chrome-relay/grants.
func (c *Client) ChromeRelayGrants(ctx context.Context, session string) ([]ChromeRelayTabGrant, error) {
	path := "/api/chrome-relay/grants"
	if session != "" {
		path += "?session=" + session
	}
	var out struct {
		Grants []ChromeRelayTabGrant `json:"grants"`
	}
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return nil, err
	}
	return out.Grants, nil
}

// ChromeRelayApproveGrant is POST /api/chrome-relay/grants/approve.
func (c *Client) ChromeRelayApproveGrant(ctx context.Context, grantID string) (*ChromeRelayTabGrant, error) {
	var out struct {
		Grant ChromeRelayTabGrant `json:"grant"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/grants/approve", map[string]any{"grantId": grantID}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Grant, nil
}

// ChromeRelayRevokeGrant is POST /api/chrome-relay/grants/revoke.
func (c *Client) ChromeRelayRevokeGrant(ctx context.Context, grantID, reason string) (*ChromeRelayTabGrant, error) {
	var out struct {
		Grant ChromeRelayTabGrant `json:"grant"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/grants/revoke", map[string]any{"grantId": grantID, "reason": reason}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Grant, nil
}

// ChromeRelayStatus reports the extension connection, attached tabs and
// the unpacked extension's path.
func (c *Client) ChromeRelayStatus(ctx context.Context) (*ChromeRelayStatus, error) {
	var out ChromeRelayStatus
	if err := c.do(ctx, "GET", "/api/chrome-relay/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ChromeRelayToken is GET /api/chrome-relay/token.
func (c *Client) ChromeRelayToken(ctx context.Context) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.do(ctx, "GET", "/api/chrome-relay/token", nil, &out)
	return out.Token, err
}

// ChromeRelayRegenerateToken is POST /api/chrome-relay/token/regenerate.
func (c *Client) ChromeRelayRegenerateToken(ctx context.Context) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.do(ctx, "POST", "/api/chrome-relay/token/regenerate", nil, &out)
	return out.Token, err
}

// ChromeRelayLaunchError is a failed launch-chrome: the body's code
// (LOAD_EXTENSION_UNSUPPORTED, CHROME_NOT_FOUND, or empty).
type ChromeRelayLaunchError struct{ Code string }

func (e *ChromeRelayLaunchError) Error() string { return "launch chrome: " + e.Code }

// ChromeRelayLaunchChrome is POST /api/chrome-relay/launch-chrome. A
// non-2xx reply comes back as *ChromeRelayLaunchError; other errors
// (the server unreachable) as they are.
func (c *Client) ChromeRelayLaunchChrome(ctx context.Context) error {
	// do() keeps only the body's error message; the code is needed here.
	req, err := http.NewRequestWithContext(ctx, "POST", c.Base+"/api/chrome-relay/launch-chrome", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(data, &body)
		return &ChromeRelayLaunchError{Code: body.Code}
	}
	return nil
}
