package turns

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/ai"
	"github.com/yetone/alma/server-go/ai/acp"
	"github.com/yetone/alma/server-go/ai/jsjson"
	"github.com/yetone/alma/server-go/ai/openaicompat"
	"github.com/yetone/alma/server-go/ai/provider"
)

func TestImageReferenceModelAndACPWires(t *testing.T) {
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(g247PNG(t))
	file := func(n, slice, count int) string {
		return fmt.Sprintf(`{"type":"file","mediaType":"image/png","url":%q,"filename":"image.png","almaImageNumber":%d,"almaImageSlice":%d,"almaImageSliceCount":%d}`, data, n, slice, count)
	}
	input := `[{"id":"u","role":"user","parts":[{"type":"text","text":"compare [#image3] with [#image1]"},` + file(1, 0, 0) + `,{"type":"text","text":"/notes.txt"},` + file(3, 1, 2) + `,` + file(3, 2, 2) + `]}]`
	raw := rawMsgs(t, input)
	msgs, err := ConvertHistory(&TurnHistoryRequest{Messages: raw})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatal(msgs)
	}
	want := []string{"compare [#image3] with [#image1]", "[#image1]", "file", "/notes.txt", "[#image3] (1/2)", "file", "[#image3] (2/2)", "file"}
	var actual []string
	for _, p := range msgs[0].Parts {
		if p.Type == "text" {
			actual = append(actual, p.Text)
		} else {
			actual = append(actual, p.Type)
		}
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("converted %v, want %v", actual, want)
	}
	// Same persisted UI message can be replayed without accumulating hidden labels.
	again, err := ConvertHistory(&TurnHistoryRequest{Messages: raw})
	if err != nil || !reflect.DeepEqual(msgs, again) {
		t.Fatalf("replay changed: %v", err)
	}
	st, err := ai.StandardizePrompt(ai.PromptOptions{Messages: msgs})
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := ai.ConvertToLanguageModelPrompt(context.Background(), st, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, fresh := range []bool{true, false} {
		blocks := acp.ConvertMessagesToACP(prompt, fresh)
		actual = nil
		for _, b := range blocks {
			o := b.(*jsjson.Object)
			if o.GetString("type") == "text" {
				actual = append(actual, o.GetString("text"))
			} else {
				actual = append(actual, "file")
			}
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatalf("ACP fresh=%v: %v", fresh, actual)
		}
	}
	// Send the real compatible provider implementation to a controlled loopback
	// endpoint, capture the actual serialized request, never contact a model.
	var wire []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"fixture","object":"chat.completion","created":1,"model":"fixture","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":1,"total_tokens":11}}`)
	}))
	defer srv.Close()
	model := openaicompat.New(openaicompat.Settings{Name: "fixture", BaseURL: srv.URL}).ChatModel("fixture")
	if _, err := model.DoGenerate(context.Background(), provider.CallOptions{Prompt: prompt}); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Messages []struct{ Content []struct{ Type, Text string } }
	}
	if err := json.Unmarshal(wire, &request); err != nil {
		t.Fatal(err)
	}
	actual = nil
	for _, p := range request.Messages[0].Content {
		if p.Type == "text" {
			actual = append(actual, p.Text)
		} else if p.Type == "image_url" {
			actual = append(actual, "file")
		}
	}
	if !reflect.DeepEqual(actual, want) || strings.Contains(string(wire), "almaImageNumber") {
		t.Fatalf("provider wire %s", wire)
	}
}

func TestImageReferenceIgnoresOldAndMalformedParts(t *testing.T) {
	raw := rawMsgs(t, `[{"id":"u","role":"user","parts":[{"type":"file","mediaType":"image/png","url":"data:image/png;base64,AAAA"},{"type":"file","mediaType":"image/png","url":"data:image/png;base64,AAAA","almaImageNumber":"inject"},{"type":"file","mediaType":"image/png","url":"data:image/png;base64,AAAA","almaImageNumber":1.5},{"type":"file","mediaType":"application/pdf","url":"data:application/pdf;base64,AAAA","almaImageNumber":1}]}]`)
	out, err := ConvertHistory(&TurnHistoryRequest{Messages: raw})
	if err != nil {
		t.Fatal(err)
	}
	if len(out[0].Parts) != 4 {
		t.Fatalf("unlabeled parts unexpectedly labeled: %+v", out)
	}
}
