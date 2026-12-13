package keystone

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

// TestAuthenticateRequests checks the result and that a token is validated with a single request.
func TestAuthenticateRequests(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		token := r.Header.Get("X-Subject-Token")
		if r.URL.Path != "/v3/auth/tokens" || r.Header.Get("X-Auth-Token") != token {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		w.Header().Set("X-Subject-Token", token)

		switch token {
		case "project-scoped":
			_, _ = w.Write([]byte(`{"token": {"project": {"id": "p1"}, "roles": [{"name": "reader"}, {"name": "member"}]}}`))
		case "unscoped":
			_, _ = w.Write([]byte(`{"token": {}}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()

	for _, tt := range []struct {
		name     string
		endpoint string
		token    string
		project  string
		role     string
		ok       bool
		err      bool
		requests int32
	}{
		{name: "valid", endpoint: "/v3", token: "project-scoped", project: "p1", role: "member", ok: true, requests: 1},
		{name: "endpoint without version", endpoint: "", token: "project-scoped", project: "p1", role: "member", ok: true, requests: 1},
		{name: "other project", endpoint: "/v3", token: "project-scoped", project: "p2", role: "member", requests: 1},
		{name: "missing role", endpoint: "/v3", token: "project-scoped", project: "p1", role: "admin", requests: 1},
		{name: "unscoped token", endpoint: "/v3", token: "unscoped", project: "p1", role: "member", requests: 1},
		{name: "invalid token", endpoint: "/v3", token: "invalid", project: "p1", role: "member", err: true, requests: 1},
		{name: "empty token", endpoint: "/v3", token: "", project: "p1", role: "member", err: true, requests: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requests.Store(0)

			ok, err := NewKeystoneAuth(srv.URL+tt.endpoint, tt.role).Authenticate(tt.token, &terraform.State{Project: tt.project})
			require.Equal(t, tt.err, err != nil, "error: %v", err)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.requests, requests.Load())
		})
	}
}

func TestAuthenticateTimeout(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer srv.Close()
	defer close(done)

	a := NewKeystoneAuth(srv.URL+"/v3", "member")
	require.Equal(t, httpTimeout, a.httpClient.Timeout)
	a.httpClient.Timeout = 50 * time.Millisecond

	ok, err := a.Authenticate("token", &terraform.State{Project: "p1"})
	require.ErrorContains(t, err, "Client.Timeout exceeded")
	require.False(t, ok)
}
