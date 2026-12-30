package cron

import (
	"github.com/yetone/alma/server-go/internal/jsonx"
	"testing"
)

func TestLitePersonalSchedule(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	for _, raw := range []string{`{"payload":{"personalCheckIn":true}}`, `{"payload":{"viaAgent":true}}`, `{"payload":{"botId":"bot-a"}}`} {
		job, err := jsonx.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !litePersonalJob(job) {
			t.Fatal("personal job eligible", raw)
		}
		if r := (*Service)(nil).skipReason(job); r == "" {
			t.Fatal("manual run did not skip")
		}
	}
	for _, raw := range []string{`{"payload":{"threadId":"old-chat"}}`, `{"payload":{"botId":"alma","threadId":"chat"}}`, `{"payload":{"prompt":"today"}}`} {
		job, _ := jsonx.Parse([]byte(raw))
		if litePersonalJob(job) {
			t.Fatal("ordinary job blocked", raw)
		}
	}
	t.Setenv("ALMA_LITE", "0")
	job, _ := jsonx.Parse([]byte(`{"payload":{"botId":"bot-a"}}`))
	if litePersonalJob(job) {
		t.Fatal("full mode blocked")
	}
}
