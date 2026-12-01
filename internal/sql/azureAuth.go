package sql

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/microsoft/go-mssqldb/azuread"
)

type ConnectionAuthAzure struct {
	ClientId     string
	ClientSecret string
	TenantId     string

	// Federated (OIDC) credentials. Used only when UseOidc is set, ClientId is set and ClientSecret is empty.
	UseOidc          bool
	OidcToken        string
	OidcTokenFile    string
	OidcRequestUrl   string
	OidcRequestToken string

	// Azure DevOps service connection ID. With OidcRequestToken (System.AccessToken) it selects the Azure Pipelines flow.
	OidcServiceConnectionId string
}

func (auth ConnectionAuthAzure) configure(ctx context.Context, u *url.URL) diag.Diagnostics {
	q := u.Query()

	userId := auth.ClientId
	if auth.TenantId != "" {
		userId = fmt.Sprintf("%s@%s", auth.ClientId, auth.TenantId)
	}

	switch {
	case auth.ClientId != "" && auth.ClientSecret != "":
		q.Set("fedauth", "ActiveDirectoryServicePrincipal")
		q.Set("password", auth.ClientSecret)
		q.Set("user id", userId)
	case auth.ClientId != "" && auth.UseOidc && auth.usesAzurePipelines():
		if os.Getenv("SYSTEM_OIDCREQUESTURI") == "" && auth.OidcRequestUrl != "" {
			// azidentity's AzurePipelinesCredential reads the request URL from this variable
			if err := os.Setenv("SYSTEM_OIDCREQUESTURI", auth.OidcRequestUrl); err != nil {
				return diag.Diagnostics{diag.NewErrorDiagnostic("Failed to configure Azure Pipelines OIDC", err.Error())}
			}
		}
		q.Set("fedauth", "ActiveDirectoryAzurePipelines")
		q.Set("serviceconnectionid", auth.OidcServiceConnectionId)
		q.Set("systemtoken", auth.OidcRequestToken)
		q.Set("user id", userId)
	case auth.ClientId != "" && auth.UseOidc:
		assertion, err := auth.oidcAssertion(ctx)
		if err != nil {
			return diag.Diagnostics{diag.NewErrorDiagnostic("Failed to obtain OIDC token", err.Error())}
		}
		q.Set("fedauth", "ActiveDirectoryClientAssertion")
		q.Set("clientassertion", assertion)
		q.Set("user id", userId)
	default:
		q.Set("fedauth", "ActiveDirectoryDefault")
	}

	u.RawQuery = q.Encode()
	return nil
}

func (auth ConnectionAuthAzure) usesAzurePipelines() bool {
	return auth.OidcToken == "" && auth.OidcTokenFile == "" && auth.OidcServiceConnectionId != "" && auth.OidcRequestToken != ""
}

func (auth ConnectionAuthAzure) oidcAssertion(ctx context.Context) (string, error) {
	if auth.OidcToken != "" {
		return auth.OidcToken, nil
	}

	if auth.OidcTokenFile != "" {
		b, err := os.ReadFile(auth.OidcTokenFile)
		if err != nil {
			return "", fmt.Errorf("reading OIDC token file: %w", err)
		}
		return strings.TrimSpace(string(b)), nil
	}

	if auth.OidcRequestUrl == "" || auth.OidcRequestToken == "" {
		return "", fmt.Errorf("use_oidc is set, but none of oidc_token, oidc_token_file_path or oidc_request_url with oidc_request_token is provided")
	}

	// GitHub Actions style token endpoint
	reqUrl, err := url.Parse(auth.OidcRequestUrl)
	if err != nil {
		return "", fmt.Errorf("invalid OIDC request URL: %w", err)
	}
	rq := reqUrl.Query()
	rq.Set("audience", "api://AzureADTokenExchange")
	reqUrl.RawQuery = rq.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqUrl.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+auth.OidcRequestToken)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting OIDC token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("requesting OIDC token: unexpected status %s", resp.Status)
	}

	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("decoding OIDC token response: %w", err)
	}
	if body.Value == "" {
		return "", fmt.Errorf("OIDC token response did not contain a token")
	}
	return body.Value, nil
}

func (ConnectionAuthAzure) getDriverName() string {
	return azuread.DriverName
}
