// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	tfprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/auth"
	"github.com/microsoft/terraform-provider-fabric/internal/provider"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
)

type oidcRoutingCase struct {
	name        string
	env         map[string]string
	values      map[string]tftypes.Value
	expectError bool
	authMethod  auth.AuthenticationMethod
}

func TestUnit_Provider_OIDCRouting(t *testing.T) {
	const githubURL = "https://pipelines.actions.githubusercontent.com/example/idtoken"
	const azureURL = "https://vstoken.dev.azure.com/example/project/oidctoken"
	const customURL = "https://custom.example/token"
	const fakeBearer = "fake-ci-bearer" // #nosec G101 -- Fake credentials used only for local configuration tests.

	tests := []oidcRoutingCase{
		{
			name: "GitHub ambient pair",
			env: map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
		},
		{
			name: "provider URL cannot redirect ambient GitHub bearer",
			env: map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
			values:      map[string]tftypes.Value{"oidc_request_url": tftypes.NewValue(tftypes.String, customURL)},
			expectError: true,
		},
		{
			name: "unrelated FABRIC URL does not override ambient GitHub endpoint",
			env: map[string]string{
				"FABRIC_OIDC_REQUEST_URL":        customURL,
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
		},
		{
			name: "explicit FABRIC pair overrides ambient values",
			env: map[string]string{
				"FABRIC_OIDC_REQUEST_URL":        customURL,
				"FABRIC_OIDC_REQUEST_TOKEN":      "fake-custom-bearer",
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
				"SYSTEM_ACCESSTOKEN":             fakeBearer,
			},
		},
		{
			name: "ARM pair is not shadowed by an unrelated Azure job credential",
			env: map[string]string{
				"ARM_OIDC_REQUEST_URL":   customURL,
				"ARM_OIDC_REQUEST_TOKEN": "fake-custom-bearer",
				"SYSTEM_ACCESSTOKEN":     fakeBearer,
			},
		},
		{
			name: "explicit provider pair",
			values: map[string]tftypes.Value{
				"oidc_request_url":   tftypes.NewValue(tftypes.String, customURL),
				"oidc_request_token": tftypes.NewValue(tftypes.String, "fake-custom-bearer"),
			},
			env: map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
		},
		{
			name: "Azure ambient bearer",
			env: map[string]string{
				"SYSTEM_ACCESSTOKEN":    fakeBearer,
				"SYSTEM_OIDCREQUESTURI": azureURL,
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
		},
		{
			name: "Azure bearer cannot be used with GitHub endpoint",
			env: map[string]string{
				"SYSTEM_ACCESSTOKEN":           fakeBearer,
				"ACTIONS_ID_TOKEN_REQUEST_URL": githubURL,
			},
			expectError: true,
		},
		{
			name: "Azure preserves FABRIC precedence over the runtime bearer and ARM",
			env: map[string]string{ // #nosec G101 -- Fake credentials used only for local configuration tests.
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
				"SYSTEM_ACCESSTOKEN":             "fake-azure-bearer",
				"SYSTEM_OIDCREQUESTURI":          azureURL,
				"FABRIC_OIDC_REQUEST_TOKEN":      "fake-legacy-fabric-bearer",
				"ARM_OIDC_REQUEST_TOKEN":         "fake-legacy-arm-bearer",
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
		},
		{
			name: "Azure prefers its runtime bearer to ARM and GitHub",
			env: map[string]string{ // #nosec G101 -- Fake credentials used only for local configuration tests.
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
				"SYSTEM_ACCESSTOKEN":             fakeBearer,
				"SYSTEM_OIDCREQUESTURI":          azureURL,
				"ARM_OIDC_REQUEST_TOKEN":         "fake-legacy-arm-bearer",
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
		},
		{
			name: "Azure cannot fall back to a GitHub bearer",
			env: map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
				"SYSTEM_OIDCREQUESTURI":          azureURL,
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
			expectError: true,
		},
		{
			name: "empty explicit bearer does not fall back to ambient",
			env: map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
			values: map[string]tftypes.Value{
				"oidc_request_token": tftypes.NewValue(tftypes.String, ""),
			},
			expectError: true,
		},
		{
			name: "direct assertion bypasses unrelated ambient endpoint",
			env: map[string]string{ // #nosec G101 -- Fake CI environment; no token requests are made.
				"ACTIONS_ID_TOKEN_REQUEST_URL":   "http://untrusted.example",
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
			values: map[string]tftypes.Value{
				"oidc_token": tftypes.NewValue(tftypes.String, "fake-direct-assertion"),
			},
		},
		{
			name: "direct assertion takes precedence over service connection without request token",
			values: map[string]tftypes.Value{
				"oidc_token":                         tftypes.NewValue(tftypes.String, "fake-direct-assertion"),
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
		},
		{
			name: "Azure service connection wins when an assertion and usable Azure request are both configured",
			env: map[string]string{
				"SYSTEM_ACCESSTOKEN":    fakeBearer,
				"SYSTEM_OIDCREQUESTURI": azureURL,
			},
			values: map[string]tftypes.Value{
				"oidc_token":                         tftypes.NewValue(tftypes.String, "fake-direct-assertion"),
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
			authMethod: auth.AzureDevOpsWorkloadIdentityFederationAuth,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertOIDCRouting(t, tt)
		})
	}
}

func assertOIDCRouting(t *testing.T, tt oidcRoutingCase) {
	t.Helper()

	clearProviderEnvironment(t)

	for _, key := range []string{"ACTIONS_ID_TOKEN_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_TOKEN", "SYSTEM_ACCESSTOKEN", "SYSTEM_OIDCREQUESTURI"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}

	for key, value := range tt.env {
		t.Setenv(key, value)
	}

	values := map[string]tftypes.Value{
		"use_oidc":  tftypes.NewValue(tftypes.Bool, true),
		"tenant_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000001"),
		"client_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000002"),
	}
	maps.Copy(values, tt.values)

	prov := provider.New("testUnit")
	prov.ConfigureAffirmProviderConfig(func(cfg *pconfig.ProviderConfig) {
		if cfg.Auth.OIDC.Token != "" {
			cred, err := auth.NewCredential(*cfg.Auth)
			require.NoError(t, err)

			want := tt.authMethod
			if want == "" {
				want = auth.ServicePrincipalOIDCAuth
			}

			require.Equal(t, want, cred.AuthMethod)
		}
	})

	var resp tfprovider.ConfigureResponse
	prov.Configure(t.Context(), tfprovider.ConfigureRequest{Config: providerCloudConfig(t, prov, values)}, &resp)
	require.Equal(t, tt.expectError, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	if tt.expectError {
		require.Nil(t, resp.ResourceData)

		for _, diag := range resp.Diagnostics.Errors() {
			require.NotContains(t, diag.Detail(), "fake-ci-bearer")
		}
	} else {
		require.NotNil(t, resp.ResourceData)
	}
}

func TestUnit_Provider_OIDCAssertionFile(t *testing.T) {
	clearProviderEnvironment(t)
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "http://untrusted.example")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fake-ci-bearer")

	tokenFile := filepath.Join(t.TempDir(), "assertion")
	require.NoError(t, os.WriteFile(tokenFile, []byte("fake-file-assertion"), 0o600))

	prov := provider.New("testUnit")
	prov.ConfigureAffirmProviderConfig(func(cfg *pconfig.ProviderConfig) {
		require.Equal(t, "fake-file-assertion", cfg.Auth.OIDC.Token)
		cred, err := auth.NewCredential(*cfg.Auth)
		require.NoError(t, err)
		require.Equal(t, auth.ServicePrincipalOIDCAuth, cred.AuthMethod)
	})

	var resp tfprovider.ConfigureResponse
	prov.Configure(t.Context(), tfprovider.ConfigureRequest{Config: providerCloudConfig(t, prov, map[string]tftypes.Value{
		"use_oidc":                           tftypes.NewValue(tftypes.Bool, true),
		"tenant_id":                          tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000001"),
		"client_id":                          tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000002"),
		"oidc_token_file_path":               tftypes.NewValue(tftypes.String, tokenFile),
		"oidc_request_token":                 tftypes.NewValue(tftypes.String, ""),
		"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
	})}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
}
