package api

import (
	"context"
	"errors"
	"net/url"
)

type LiteSettings struct {
	Enabled     bool `json:"enabled"`
	Compactions int  `json:"compactions"`
	IdleHours   int  `json:"idleHours"`
	Dreaming    bool `json:"dreaming"`
}

type LiteManagement struct {
	ThreadID    string `json:"threadId"`
	Session     int    `json:"session"`
	Compactions int    `json:"compactions"`
	History     []struct {
		At      string `json:"at"`
		Summary string `json:"summary"`
	} `json:"history"`
	Memory   string       `json:"memory"`
	Settings LiteSettings `json:"settings"`
	Preview  string       `json:"preview"`
	Revision string       `json:"revision"`
}

type LiteChange struct {
	ThreadID string        `json:"threadId"`
	Revision string        `json:"revision"`
	Action   string        `json:"action"`
	Summary  string        `json:"summary,omitempty"`
	Memory   *string       `json:"memory,omitempty"` // An explicit empty string clears memory.
	Settings *LiteSettings `json:"settings,omitempty"`
}

// ManageLiteChat reads the current revision when Action is empty.
func (c *Client) ManageLiteChat(ctx context.Context, change LiteChange) (LiteManagement, error) {
	var out LiteManagement
	path := liteMainChatPath + "/manage"
	var err error
	if change.Action == "" {
		err = c.do(ctx, "GET", path+"?threadId="+url.QueryEscape(change.ThreadID), nil, &out)
	} else {
		err = c.do(ctx, "POST", path, change, &out)
	}
	if err == nil && (out.ThreadID != change.ThreadID || out.Revision == "") {
		err = errors.New("alma api: invalid main chat revision or threadId")
	}
	return out, err
}
