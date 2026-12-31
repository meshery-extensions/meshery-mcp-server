package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListConnections(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"connections":[
			{"id":"c1","name":"kind-local","kind":"kubernetes","status":"connected"},
			{"id":"c2","name":"prom","type":"metrics","status":"discovered"}
		],"page":0,"pageSize":10,"totalCount":2}`))
	}))
	t.Cleanup(srv.Close)
	c := &Connections{client: NewClient(srv.URL)}

	conns, err := c.ListConnections(WithToken(context.Background(), "abc"), "kind", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 2 || conns[0].Kind != "kubernetes" || conns[0].Status != "connected" || conns[1].Kind != "metrics" {
		t.Errorf("conns = %+v", conns)
	}
	if want := "/api/integrations/connections?page=0&pageSize=10&pagesize=10&search=kind"; got.URL.String() != want {
		t.Errorf("request = %s, want %s", got.URL, want)
	}
	if cookie, err := got.Cookie("token"); err != nil || cookie.Value != "abc" {
		t.Errorf("token cookie = %v, %v", cookie, err)
	}
}

func TestListConnections_ErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html>secret-token</html>`))
	}))
	t.Cleanup(srv.Close)
	c := &Connections{client: NewClient(srv.URL)}
	_, err := c.ListConnections(WithToken(context.Background(), "secret-token"), "", 1, 25)
	if err == nil || !strings.Contains(err.Error(), "invalid reply") || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want a token-free invalid-reply error", err)
	}
}
