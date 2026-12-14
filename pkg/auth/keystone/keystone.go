package keystone

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gophercloud/gophercloud/v2"
	"github.com/gophercloud/gophercloud/v2/openstack"
	"github.com/gophercloud/gophercloud/v2/openstack/identity/v3/tokens"
	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

const (
	Name = "keystone"

	// httpTimeout limits the request to Keystone.
	httpTimeout = 10 * time.Second
)

type KeystoneAuth struct {
	httpClient       http.Client
	identityEndpoint string
	role             string
}

func NewKeystoneAuth(identityEndpoint string, role string) *KeystoneAuth {
	return &KeystoneAuth{
		httpClient:       http.Client{Timeout: httpTimeout},
		identityEndpoint: identityEndpoint,
		role:             role,
	}
}

func (k *KeystoneAuth) GetName() string {
	return Name
}

func (k *KeystoneAuth) Authenticate(secret string, s *terraform.State) (bool, error) {
	if secret == "" {
		return false, errors.New("keystone token is empty")
	}

	// NewClient doesn't send a request, unlike AuthenticatedClient, which would already fetch the token.
	provider, err := openstack.NewClient(k.identityEndpoint)
	if err != nil {
		return false, err
	}
	provider.HTTPClient = k.httpClient
	provider.SetToken(secret)

	identityClient, err := openstack.NewIdentityV3(provider, gophercloud.EndpointOpts{})
	if err != nil {
		return false, err
	}

	result := tokens.Get(context.Background(), identityClient, secret)
	if result.Err != nil {
		return false, result.Err
	}

	project, err := result.ExtractProject()
	if err != nil {
		return false, err
	}

	if project == nil || project.ID != s.Project {
		return false, nil
	}

	roles, err := result.ExtractRoles()
	if err != nil {
		return false, err
	}

	for _, r := range roles {
		if k.role == r.Name {
			return true, nil
		}
	}

	return false, nil
}
