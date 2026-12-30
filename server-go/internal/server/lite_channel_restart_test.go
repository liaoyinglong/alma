package server

import (
	"github.com/yetone/alma/server-go/internal/dingtalk"
	"github.com/yetone/alma/server-go/internal/discordbridge"
	"github.com/yetone/alma/server-go/internal/feishubridge"
	"github.com/yetone/alma/server-go/internal/raftbridge"
	"github.com/yetone/alma/server-go/internal/telegrambridge"
	"github.com/yetone/alma/server-go/internal/weixinbridge"
	"testing"
)

// Never contact an external channel: nil receivers prove restart/write
// callbacks return before accessing even the runtime or its settings.
func TestLiteCollaborationChannelRestart(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	(*telegrambridge.Service)(nil).SettingsWritten(nil, nil)
	(*telegrambridge.Service)(nil).Restart()
	(*discordbridge.Service)(nil).SettingsWritten(nil, nil)
	(*discordbridge.Service)(nil).Restart()
	(*feishubridge.Service)(nil).SettingsWritten(nil, nil)
	(*feishubridge.Service)(nil).Restart("lark")
	(*weixinbridge.Service)(nil).SettingsWritten(nil, nil)
	(*weixinbridge.Service)(nil).Restart()
	(*raftbridge.Service)(nil).SettingsWritten(nil, nil)
	(*raftbridge.Service)(nil).Restart()
	(*dingtalk.Service)(nil).SettingsWritten(nil, nil)
	(*dingtalk.Service)(nil).Restart()
}
