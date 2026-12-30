package cronops

import (
	"github.com/yetone/alma/server-go/internal/jsonx"
	"testing"
)

// Nil ops are intentional. The Lite gate must short-circuit before fetching
// a saved token, opening a client or falling back to Node.
func TestLiteChannelDelivery(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	for _, p := range []string{"telegram", "discord", "weixin", "feishu", "lark", "dingtalk", "plugin:test:qq"} {
		b := jsonx.NewObject()
		b.Set("platform", p)
		o, err := (*Ops)(nil).deliver(b)
		if o != nil || err == nil || err.Error() != "External channel delivery is unavailable in Lite" {
			t.Fatalf("%s result %v %v", p, o, err)
		}
	}
}
