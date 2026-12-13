package auth

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/spf13/viper"

	"github.com/nimbolus/terraform-backend/pkg/auth/basic"
	"github.com/nimbolus/terraform-backend/pkg/auth/jwt"
	"github.com/nimbolus/terraform-backend/pkg/auth/keystone"
	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

type Authenticator interface {
	GetName() string
	Authenticate(secret string, s *terraform.State) (bool, error)
}

func Authenticate(req *http.Request, s *terraform.State) (ok bool, err error) {
	backend, secret, ok := req.BasicAuth()
	if !ok {
		return false, fmt.Errorf("no basic auth header found")
	}

	var authenticator Authenticator
	switch backend {
	case basic.Name:
		viper.SetDefault("auth_basic_enabled", true)
		if !viper.GetBool("auth_basic_enabled") {
			return false, fmt.Errorf("basic auth is not enabled")
		}
		authenticator = basic.NewBasicAuth()
	case jwt.Name:
		issuerURL := jwtIssuerURL()
		if issuerURL == "" {
			return false, fmt.Errorf("jwt auth is not enabled")
		}
		authenticator, err = jwtAuthenticator(issuerURL)
	case keystone.Name:
		identityEndpoint := viper.GetString("auth_keystone_identity_endpoint")
		viper.SetDefault("auth_keystone_role", "member")
		role := viper.GetString("auth_keystone_role")
		if identityEndpoint == "" {
			return false, fmt.Errorf("keystone auth is not enabled")
		}
		authenticator = keystone.NewKeystoneAuth(identityEndpoint, role)
	default:
		err = fmt.Errorf("backend is not implemented")
	}
	if err != nil {
		return false, fmt.Errorf("failed to initialize auth backend %s: %v", backend, err)
	}

	return authenticator.Authenticate(secret, s)
}

// CheckConfig validates the auth config, e.g. the expressions of the JWT auth,
// so that a misconfiguration fails at startup instead of on each request.
func CheckConfig() error {
	issuerURL := jwtIssuerURL()
	if issuerURL == "" {
		return nil
	}

	_, err := jwtAuthenticator(issuerURL)

	return err
}

var (
	jwtAuthMu     sync.Mutex
	jwtAuthConfig jwt.Config
	jwtAuth       *jwt.JWTAuth
)

// jwtAuthenticator returns the JWT authenticator for the current config. It is
// only recreated if the config changed, as compiling its expressions is expensive
// and it caches the OIDC discovery and the JWKS.
func jwtAuthenticator(issuerURL string) (*jwt.JWTAuth, error) {
	viper.SetDefault("auth_jwt_oidc_client_id", "terraform-backend")
	cfg := jwt.Config{
		IssuerURL:            issuerURL,
		ClientID:             viper.GetString("auth_jwt_oidc_client_id"),
		ProjectExpression:    viper.GetString("auth_jwt_project_expression"),
		StateExpression:      viper.GetString("auth_jwt_state_expression"),
		ValidationExpression: viper.GetString("auth_jwt_validation_expression"),
	}

	jwtAuthMu.Lock()
	defer jwtAuthMu.Unlock()

	if jwtAuth != nil && cfg == jwtAuthConfig {
		return jwtAuth, nil
	}

	a, err := jwt.NewJWTAuth(cfg)
	if err != nil {
		return nil, err
	}
	jwtAuth, jwtAuthConfig = a, cfg
	return a, nil
}

// jwtIssuerURL returns the configured OIDC issuer URL, falling back to the
// Vault identity issuer if only VAULT_ADDR is set. It is empty if JWT auth is disabled.
func jwtIssuerURL() string {
	if issuerURL := viper.GetString("auth_jwt_oidc_issuer_url"); issuerURL != "" {
		return issuerURL
	}
	if addr := viper.GetString("vault_addr"); addr != "" {
		return fmt.Sprintf("%s/v1/identity/oidc", addr)
	}
	return ""
}
