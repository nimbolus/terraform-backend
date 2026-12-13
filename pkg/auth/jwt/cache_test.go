package jwt

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

func newDiscoveryServer(t *testing.T, healthy bool) (*httptest.Server, *atomic.Int32) {
	var hits atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		if !healthy {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":   srv.URL,
			"jwks_uri": srv.URL + "/keys",
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestDiscoveryIsCached(t *testing.T) {
	srv, hits := newDiscoveryServer(t, true)
	a, err := NewJWTAuth(Config{IssuerURL: srv.URL, ClientID: "terraform-backend"})
	require.NoError(t, err)

	for range 3 {
		ok, err := a.Authenticate("not-a-jwt", &terraform.State{Project: "p", Name: "n"})
		require.Error(t, err)
		require.False(t, ok)
	}
	require.EqualValues(t, 1, hits.Load())
}

func TestFailedDiscoveryIsRateLimited(t *testing.T) {
	srv, hits := newDiscoveryServer(t, false)
	a, err := NewJWTAuth(Config{IssuerURL: srv.URL, ClientID: "terraform-backend"})
	require.NoError(t, err)

	for range 3 {
		ok, err := a.Authenticate("not-a-jwt", &terraform.State{Project: "p", Name: "n"})
		require.ErrorContains(t, err, "failed to discover OIDC provider")
		require.False(t, ok)
	}
	require.EqualValues(t, 1, hits.Load())
}
