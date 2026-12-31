package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListDesigns(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"patterns":[
			{"id":"d1","name":"bookinfo","visibility":"private","updatedAt":"2026-12-01T00:00:00Z","patternFile":"kind: Service"},
			{"id":"d2","name":"emojivoto","visibility":"public","updated_at":"2026-11-01T00:00:00Z"}
		],"page":1,"pageSize":25,"totalCount":2}`))
	}))
	t.Cleanup(srv.Close)
	d := &Designs{client: NewClient(srv.URL)}

	designs, err := d.ListDesigns(WithToken(context.Background(), "abc"), "book", 2, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(designs) != 2 || designs[0].ID != "d1" || designs[0].Visibility != "private" ||
		designs[0].UpdatedAt != "2026-12-01T00:00:00Z" || designs[1].UpdatedAt != "2026-11-01T00:00:00Z" {
		t.Errorf("designs = %+v", designs)
	}
	if want := "/api/pattern?page=1&pagesize=25&search=book"; got.URL.String() != want {
		t.Errorf("request = %s, want %s", got.URL, want)
	}
	if c, err := got.Cookie("token"); err != nil || c.Value != "abc" {
		t.Errorf("token cookie = %v, %v", c, err)
	}
}

func TestListDesigns_ErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad token secret-token", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	d := &Designs{client: NewClient(srv.URL)}
	_, err := d.ListDesigns(WithToken(context.Background(), "secret-token"), "", 1, 25)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want a token-free error", err)
	}
}
