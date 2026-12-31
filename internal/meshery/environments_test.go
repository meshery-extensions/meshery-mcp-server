package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListEnvironments(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"environments":[{"id":"e1","name":"default","description":"local","organizationId":"o1"}],"page":0,"pageSize":10,"totalCount":1}`))
	}))
	t.Cleanup(srv.Close)
	e := &Environments{client: NewClient(srv.URL)}

	envs, err := e.ListEnvironments(WithToken(context.Background(), "abc"), "o1", "def", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 1 || envs[0].ID != "e1" || envs[0].Name != "default" || envs[0].Description != "local" {
		t.Errorf("envs = %+v", envs)
	}
	if want := "/api/environments?orgId=o1&page=0&pagesize=10&search=def"; got.URL.String() != want {
		t.Errorf("request = %s, want %s", got.URL, want)
	}
	if c, err := got.Cookie("token"); err != nil || c.Value != "abc" {
		t.Errorf("token cookie = %v, %v", c, err)
	}
}

func TestListEnvironments_NoOrgOmitsOrgID(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"environments":[]}`))
	}))
	t.Cleanup(srv.Close)
	e := &Environments{client: NewClient(srv.URL)}
	if _, err := e.ListEnvironments(context.Background(), "", "", 1, 25); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.URL.String(), "orgId") {
		t.Errorf("request = %s, want no orgId", got.URL)
	}
}

func TestListEnvironments_ErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	e := &Environments{client: NewClient(srv.URL)}
	_, err := e.ListEnvironments(WithToken(context.Background(), "secret-token"), "o1", "", 1, 25)
	if err == nil || !strings.Contains(err.Error(), "asks for a login") || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want a token-free login error", err)
	}
}
