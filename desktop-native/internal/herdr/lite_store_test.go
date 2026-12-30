package herdr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLiteStoreKeepsDisplayButNotAgentSocket(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.URL.Path != "/api/health" {
			t.Errorf("unexpected Herdr request %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"display":true}`))
	}))
	defer srv.Close()
	store := NewStore(BackendFor(LocalHostID, srv.URL, ""))
	store.run(context.Background())
	st := store.State()
	if count != 1 || !st.DisplayAsked || st.NoDisplay || st.Available != AvailNo || st.HerdrOnline {
		t.Fatalf("display/agent state %+v requests %d", st, count)
	}
}
