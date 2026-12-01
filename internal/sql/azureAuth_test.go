package sql

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/assert"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigureDefault(t *testing.T) {
	u := url.URL{}
	auth := ConnectionAuthAzure{}

	auth.configure(context.Background(), &u)

	assert.Equal(t, "ActiveDirectoryDefault", u.Query().Get("fedauth"))
}

func TestConfigureServicePrincipal(t *testing.T) {
	u := url.URL{}
	auth := ConnectionAuthAzure{
		ClientId:     "test_client_id",
		ClientSecret: "test_client_secret",
	}

	auth.configure(context.Background(), &u)

	assert.Equal(t, "ActiveDirectoryServicePrincipal", u.Query().Get("fedauth"))
	assert.Equal(t, auth.ClientId, u.Query().Get("user id"), "user id")
	assert.Equal(t, auth.ClientSecret, u.Query().Get("password"), "password")
}

func TestConfigureServicePrincipalWithTenant(t *testing.T) {
	u := url.URL{}
	auth := ConnectionAuthAzure{
		ClientId:     "test_client_id",
		ClientSecret: "test_client_secret",
		TenantId:     "test_tenant_id",
	}

	auth.configure(context.Background(), &u)

	assert.Equal(t, fmt.Sprintf("%s@%s", auth.ClientId, auth.TenantId), u.Query().Get("user id"))
}

func TestConfigureClientAssertion(t *testing.T) {
	u := url.URL{}
	auth := ConnectionAuthAzure{ClientId: "test_client_id", TenantId: "tenant", UseOidc: true, OidcToken: "jwt"}

	diags := auth.configure(context.Background(), &u)

	assert.False(t, diags.HasError())
	assert.Equal(t, "ActiveDirectoryClientAssertion", u.Query().Get("fedauth"))
	assert.Equal(t, "jwt", u.Query().Get("clientassertion"))
	assert.Equal(t, "test_client_id@tenant", u.Query().Get("user id"))
}

func TestConfigureClientAssertionFromFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "token")
	assert.NoError(t, os.WriteFile(f, []byte("file-jwt\n"), 0600))
	u := url.URL{}

	ConnectionAuthAzure{ClientId: "id", UseOidc: true, OidcTokenFile: f}.configure(context.Background(), &u)

	assert.Equal(t, "file-jwt", u.Query().Get("clientassertion"))
}

func TestConfigureAzurePipelines(t *testing.T) {
	t.Setenv("SYSTEM_OIDCREQUESTURI", "")
	u := url.URL{}
	auth := ConnectionAuthAzure{
		ClientId: "id", TenantId: "tenant", UseOidc: true,
		OidcServiceConnectionId: "conn", OidcRequestToken: "sys-token", OidcRequestUrl: "https://ado/oidc",
	}

	diags := auth.configure(context.Background(), &u)

	assert.False(t, diags.HasError())
	assert.Equal(t, "ActiveDirectoryAzurePipelines", u.Query().Get("fedauth"))
	assert.Equal(t, "conn", u.Query().Get("serviceconnectionid"))
	assert.Equal(t, "sys-token", u.Query().Get("systemtoken"))
	assert.Equal(t, "id@tenant", u.Query().Get("user id"))
	assert.Equal(t, "https://ado/oidc", os.Getenv("SYSTEM_OIDCREQUESTURI"))
}

func TestConfigureOidcRequiresOptIn(t *testing.T) {
	u := url.URL{}

	ConnectionAuthAzure{ClientId: "id", OidcToken: "jwt"}.configure(context.Background(), &u)

	assert.Equal(t, "ActiveDirectoryDefault", u.Query().Get("fedauth"))
}
