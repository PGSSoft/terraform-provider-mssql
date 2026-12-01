package provider

import (
	"context"
	"fmt"
	"github.com/PGSSoft/terraform-provider-mssql/internal/sql"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"os"
	"strconv"
)

type sqlAuth struct {
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
}

type azureAuth struct {
	ClientId     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	TenantId     types.String `tfsdk:"tenant_id"`

	UseOidc                 types.Bool   `tfsdk:"use_oidc"`
	OidcToken               types.String `tfsdk:"oidc_token"`
	OidcTokenFile           types.String `tfsdk:"oidc_token_file_path"`
	OidcRequestUrl          types.String `tfsdk:"oidc_request_url"`
	OidcRequestToken        types.String `tfsdk:"oidc_request_token"`
	OidcServiceConnectionId types.String `tfsdk:"ado_pipeline_service_connection_id"`
}

type providerData struct {
	Hostname  types.String `tfsdk:"hostname"`
	Port      types.Int64  `tfsdk:"port"`
	SqlAuth   *sqlAuth     `tfsdk:"sql_auth"`
	AzureAuth *azureAuth   `tfsdk:"azure_auth"`
}

func (pd providerData) asConnectionDetails(context.Context) (sql.ConnectionDetails, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	var addComputedError = func(summary string) {
		diags.AddError(summary, "SQL connection details must be known during plan execution")
	}

	if pd.Hostname.IsUnknown() {
		addComputedError("Hostname cannot be a computed value")
	}

	connDetails := sql.ConnectionDetails{
		Host: os.Getenv("MSSQL_HOSTNAME"),
	}

	if !pd.Hostname.IsNull() {
		connDetails.Host = pd.Hostname.ValueString()
	}

	if !pd.Port.IsNull() {
		connDetails.Host = fmt.Sprintf("%s:%d", connDetails.Host, pd.Port.ValueInt64())
	} else if envPort := os.Getenv("MSSQL_PORT"); envPort != "" {
		connDetails.Host = fmt.Sprintf("%s:%s", connDetails.Host, envPort)
	}

	if pd.SqlAuth != nil {
		if pd.SqlAuth.Username.IsUnknown() {
			addComputedError("SQL username cannot be a computed value")
		}

		if pd.SqlAuth.Password.IsUnknown() {
			addComputedError("SQL password cannot be a computed value")
		}

		connDetails.Auth = sql.ConnectionAuthSql{Username: pd.SqlAuth.Username.ValueString(), Password: pd.SqlAuth.Password.ValueString()}
	}

	if pd.AzureAuth != nil {
		if pd.AzureAuth.ClientId.IsUnknown() {
			addComputedError("Azure AD Service Principal client_id cannot be a computed value")
		}

		if pd.AzureAuth.ClientSecret.IsUnknown() {
			addComputedError("Azure AD Service Principal client_secret cannot be a computed value")
		}

		if pd.AzureAuth.TenantId.IsUnknown() {
			addComputedError("Azure AD Service Principal tenant_id cannot be a computed value")
		}

		if pd.AzureAuth.UseOidc.IsUnknown() {
			addComputedError("Azure AD use_oidc cannot be a computed value")
		}

		for name, v := range map[string]types.String{
			"oidc_token":                         pd.AzureAuth.OidcToken,
			"oidc_token_file_path":               pd.AzureAuth.OidcTokenFile,
			"oidc_request_url":                   pd.AzureAuth.OidcRequestUrl,
			"oidc_request_token":                 pd.AzureAuth.OidcRequestToken,
			"ado_pipeline_service_connection_id": pd.AzureAuth.OidcServiceConnectionId,
		} {
			if v.IsUnknown() {
				addComputedError(fmt.Sprintf("Azure AD %s cannot be a computed value", name))
			}
		}

		connAuth := sql.ConnectionAuthAzure{
			ClientId:                pd.AzureAuth.ClientId.ValueString(),
			ClientSecret:            pd.AzureAuth.ClientSecret.ValueString(),
			TenantId:                pd.AzureAuth.TenantId.ValueString(),
			UseOidc:                 pd.AzureAuth.UseOidc.ValueBool(),
			OidcToken:               pd.AzureAuth.OidcToken.ValueString(),
			OidcTokenFile:           pd.AzureAuth.OidcTokenFile.ValueString(),
			OidcRequestUrl:          pd.AzureAuth.OidcRequestUrl.ValueString(),
			OidcRequestToken:        pd.AzureAuth.OidcRequestToken.ValueString(),
			OidcServiceConnectionId: pd.AzureAuth.OidcServiceConnectionId.ValueString(),
		}

		envFallback := func(target *string, names ...string) {
			for _, n := range names {
				if *target != "" {
					return
				}
				*target = os.Getenv(n)
			}
		}
		if pd.AzureAuth.UseOidc.IsNull() {
			connAuth.UseOidc, _ = strconv.ParseBool(os.Getenv("ARM_USE_OIDC"))
		}
		envFallback(&connAuth.OidcToken, "ARM_OIDC_TOKEN")
		envFallback(&connAuth.OidcTokenFile, "ARM_OIDC_TOKEN_FILE_PATH")
		envFallback(&connAuth.OidcRequestUrl, "ARM_OIDC_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_URL", "SYSTEM_OIDCREQUESTURI")
		envFallback(&connAuth.OidcRequestToken, "ARM_OIDC_REQUEST_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_TOKEN", "SYSTEM_ACCESSTOKEN")
		envFallback(&connAuth.OidcServiceConnectionId, "ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID", "ARM_OIDC_AZURE_SERVICE_CONNECTION_ID")

		if connAuth.ClientId == "" {
			connAuth.ClientId = os.Getenv("ARM_CLIENT_ID")
		}

		if connAuth.ClientSecret == "" {
			connAuth.ClientSecret = os.Getenv("ARM_CLIENT_SECRET")
		}

		if connAuth.TenantId == "" {
			connAuth.TenantId = os.Getenv("ARM_TENANT_ID")
		}

		connDetails.Auth = connAuth
	}

	return connDetails, diags
}
