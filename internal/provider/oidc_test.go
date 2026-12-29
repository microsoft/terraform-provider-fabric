// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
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
	errorText   string
	authMethod  auth.AuthenticationMethod
}

type blockedOIDCTransport struct {
	requests atomic.Int32
}

func (b *blockedOIDCTransport) RoundTrip(*http.Request) (*http.Response, error) {
	b.requests.Add(1)

	return nil, errors.New("unexpected HTTP request during OIDC configuration")
}

func TestUnit_Provider_OIDCCustomPairing(t *testing.T) {
	const trusted = "https://issuer.internal/token"
	const bearer = "fake-ci-bearer" // #nosec G101 -- Fake credential for in-memory tests.

	urlOnly := map[string]tftypes.Value{"oidc_request_url": tftypes.NewValue(tftypes.String, "https://attacker.example/token")}
	tokenOnly := map[string]tftypes.Value{"oidc_request_token": tftypes.NewValue(tftypes.String, "fake-explicit-token")}
	pair := maps.Clone(urlOnly)
	maps.Copy(pair, tokenOnly)

	for _, prefix := range []string{"FABRIC", "ARM"} {
		tokenKey, urlKey := prefix+"_OIDC_REQUEST_TOKEN", prefix+"_OIDC_REQUEST_URL"

		otherURL := "ARM_OIDC_REQUEST_URL"
		if prefix == "ARM" {
			otherURL = "FABRIC_OIDC_REQUEST_URL"
		}

		envPair := map[string]string{tokenKey: bearer, urlKey: trusted}
		tests := []oidcRoutingCase{
			{name: "environment token and provider URL", env: map[string]string{tokenKey: bearer}, values: urlOnly, expectError: true},
			{name: "environment URL and provider token", env: map[string]string{urlKey: trusted}, values: tokenOnly, expectError: true},
			{name: "token alone", env: map[string]string{tokenKey: bearer}, expectError: true},
			{name: "URL alone", env: map[string]string{urlKey: trusted}, expectError: true},
			{name: "empty URL", env: map[string]string{tokenKey: bearer, urlKey: " "}, expectError: true},
			{name: "different prefixes", env: map[string]string{tokenKey: bearer, otherURL: trusted}, expectError: true},
			{name: "ambient runner URL", env: map[string]string{tokenKey: bearer, "ACTIONS_ID_TOKEN_REQUEST_URL": trusted}, expectError: true},
			{name: "provider overrides URL", env: envPair, values: urlOnly, expectError: true},
			{name: "provider overrides token", env: envPair, values: tokenOnly, expectError: true},
			{name: "two complete sources", env: envPair, values: pair, expectError: true},
			{name: "complete environment pair", env: envPair},
		}

		for _, tt := range tests {
			t.Run(prefix+"/"+tt.name, func(t *testing.T) {
				assertOIDCRouting(t, tt)
			})
		}
	}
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
			name: "unrelated FABRIC URL conflicts with ambient GitHub endpoint",
			env: map[string]string{
				"FABRIC_OIDC_REQUEST_URL":        customURL,
				"ACTIONS_ID_TOKEN_REQUEST_URL":   githubURL,
				"ACTIONS_ID_TOKEN_REQUEST_TOKEN": fakeBearer,
			},
			expectError: true,
		},
		{
			name: "two complete custom environment pairs",
			env: map[string]string{
				"FABRIC_OIDC_REQUEST_URL":   customURL,
				"FABRIC_OIDC_REQUEST_TOKEN": fakeBearer,
				"ARM_OIDC_REQUEST_URL":      "https://other.example/token",
				"ARM_OIDC_REQUEST_TOKEN":    fakeBearer,
			},
			expectError: true,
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
			name: "Azure conflicting provider URL",
			env: map[string]string{
				"SYSTEM_ACCESSTOKEN":    fakeBearer,
				"SYSTEM_OIDCREQUESTURI": azureURL,
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
				"oidc_request_url":                   tftypes.NewValue(tftypes.String, customURL),
			},
			expectError: true,
			errorText:   "oidc_request_url must match SYSTEM_OIDCREQUESTURI",
		},
		{
			name: "Azure conflicting environment URL",
			env: map[string]string{
				"SYSTEM_ACCESSTOKEN":      fakeBearer,
				"SYSTEM_OIDCREQUESTURI":   azureURL,
				"FABRIC_OIDC_REQUEST_URL": customURL,
			},
			values: map[string]tftypes.Value{
				"azure_devops_service_connection_id": tftypes.NewValue(tftypes.String, "00000000-0000-0000-0000-000000000003"),
			},
			expectError: true,
			errorText:   "FABRIC_OIDC_REQUEST_URL must match SYSTEM_OIDCREQUESTURI",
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

	transport := &blockedOIDCTransport{}
	original := http.DefaultTransport
	http.DefaultTransport = transport

	t.Cleanup(func() { http.DefaultTransport = original })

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
		require.False(t, tt.expectError, "invalid OIDC configuration reached client creation")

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
	require.Zero(t, transport.requests.Load(), "configuration must not send any HTTP requests")
	require.Equal(t, tt.expectError, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	if tt.expectError {
		require.Nil(t, resp.ResourceData)
		require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "OIDC:")

		if tt.errorText != "" {
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tt.errorText)
		}

		for _, diag := range resp.Diagnostics.Errors() {
			require.NotContains(t, diag.Detail(), "fake-ci-bearer")
			require.NotContains(t, diag.Detail(), "fake-explicit-token")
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
