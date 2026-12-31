package threadshttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/alma/server-go/internal/httpx"
)

// Real threads API handlers backed by one SQLite database; two HTTP clients
// have no data path and cannot open SQLite themselves. No Agent/provider run.
func TestSharedDAlmaThreadAPI(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run("backend-"+mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			db, reg, _ := setup(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				route := reg.Lookup(r)
				if route == nil {
					http.NotFound(w, r)
					return
				}
				b, over, err := httpx.ReadBody(r, httpx.BodyLimit)
				if err == nil {
					err = route.Handler(w, r, b, over)
				}
				if err != nil {
					http.Error(w, err.Error(), 500)
				}
			}))
			defer srv.Close()
			a := &http.Client{Transport: &http.Transport{}}
			b := &http.Client{Transport: &http.Transport{}}
			defer a.CloseIdleConnections()
			defer b.CloseIdleConnections()
			call := func(c *http.Client, method, path, body string, want int, out any) {
				t.Helper()
				rq, err := http.NewRequest(method, srv.URL+path, bytes.NewBufferString(body))
				if err != nil {
					t.Fatal(err)
				}
				rq.Header.Set("Content-Type", "application/json")
				r, err := c.Do(rq)
				if err != nil {
					t.Fatal(err)
				}
				defer r.Body.Close()
				if r.StatusCode != want {
					t.Fatalf("%s %s: got %d want %d", method, path, r.StatusCode, want)
				}
				if err := json.NewDecoder(r.Body).Decode(out); err != nil {
					t.Fatal(err)
				}
			}
			var row struct{ ID, Title string }
			call(a, "POST", "/api/threads", `{"title":"Shared from D-Alma","model":"fixture:model"}`, 201, &row)
			var rows []struct{ ID, Title string }
			call(b, "GET", "/api/threads?fields=list", "", 200, &rows)
			if len(rows) != 1 || rows[0].ID != row.ID || rows[0].Title != row.Title {
				t.Fatal(rows)
			}
			call(b, "PUT", "/api/threads/"+row.ID, `{"title":"Updated from Full client"}`, 200, &row)
			a.CloseIdleConnections() // client shutdown does not close the server
			call(b, "GET", "/api/threads?fields=list", "", 200, &rows)
			if len(rows) != 1 || rows[0].Title != "Updated from Full client" {
				t.Fatal(rows)
			}
			var n int
			var title string
			if err := db.QueryRow("SELECT count(*),title FROM chat_threads").Scan(&n, &title); err != nil || n != 1 || title != rows[0].Title {
				t.Fatal(fmt.Sprintf("db rows %d title %q: %v", n, title, err))
			}
		})
	}
}
