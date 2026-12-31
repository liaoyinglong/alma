package api

import (
	"context"
	"errors"
)

const liteMainChatPath = "/api/lite/main-chat"

// LiteMainChat reads the binding without creating a conversation. Null means unbound.
func (c *Client) LiteMainChat(ctx context.Context) (string, error) {
	var out struct {
		ThreadID string `json:"threadId"`
	}
	err := c.do(ctx, "GET", liteMainChatPath, nil, &out)
	return out.ThreadID, err
}

// SetLiteMainChat lets the server create or reuse a chat when id is empty.
func (c *Client) SetLiteMainChat(ctx context.Context, id string) (string, error) {
	body := map[string]string{}
	if id != "" {
		body["threadId"] = id
	}
	var out struct {
		ThreadID string `json:"threadId"`
	}
	if err := c.do(ctx, "POST", liteMainChatPath, body, &out); err != nil {
		return "", err
	}
	if out.ThreadID == "" {
		return "", errors.New("alma api: missing main chat threadId")
	}
	return out.ThreadID, nil
}
