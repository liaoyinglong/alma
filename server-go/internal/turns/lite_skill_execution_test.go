package turns

import (
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/ai/jsjson"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/turnprep"
)

func TestLiteDirectSkillExecution(t *testing.T) {
	names := []string{"browser", "computer-use", "google-drive", "image-gen", "notebook", "plan-mode", "relay-setup", "skill-hub", "skill-search"}
	var rows []*jsonx.Object
	var ids []any
	for _, n := range names {
		o := jsonx.NewObject()
		o.Set("id", "old-"+n)
		o.Set("name", n)
		o.Set("path", "/fixture/"+n)
		o.Set("source", "bundled")
		o.Set("enabled", true)
		rows = append(rows, o)
		ids = append(ids, "old-"+n)
	}
	user := jsonx.NewObject()
	user.Set("id", "custom-browser")
	user.Set("name", "browser")
	user.Set("path", "/fixture/user")
	user.Set("source", "personal")
	user.Set("enabled", true)
	rows = append(rows, user)
	ids = append(ids, "custom-browser")
	req := jsonx.NewObject()
	req.Set("enabledIds", ids)
	req.Set("unofferedIds", []any{})
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		sk, why := turnprep.NativeSkills(rows, req, nil, "", nil)
		if why != "" {
			t.Fatal(why)
		}
		read := func(dir string) (string, bool) { return "BODY:" + dir, true }
		run := func(name string) string {
			in := jsjson.NewObject()
			in.Set("skill", name)
			val, err := skillRunWith(sk, in, read)
			if err != nil {
				t.Fatal(err)
			}
			return val.(string)
		}
		for _, n := range names {
			for _, key := range []string{n, "old-" + n} {
				out := run(key)
				if strings.Contains(out, "BODY:") == (mode == "1") {
					t.Fatalf("mode %s direct skill %s: %s", mode, key, out)
				}
			}
		}
		if out := run("custom-browser"); !strings.Contains(out, "BODY:/fixture/user") {
			t.Fatalf("mode %s user copy missing: %s", mode, out)
		}
	}
}
