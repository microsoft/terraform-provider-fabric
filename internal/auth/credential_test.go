// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package auth_test

import (
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/auth"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

func TestUnit_NewCredential(t *testing.T) {
	certPass := testhelp.RandomName()
	cert, key, _ := auth.ConvertBase64ToCert(testhelp.RandomP12CertB64(certPass), certPass)

	testCases := map[string]struct {
		cfg         auth.Config
		expected    auth.AuthenticationMethod
		expectError bool
		envs        map[string]string
		pipelines   bool
	}{
		"AzureDevCLIAuth valid": {
			cfg: auth.Config{
				UseDevCLI: true,
			},
			expected:    auth.AzureDevCLIAuth,
			expectError: false,
		},
		"ManagedServiceIdentityUserAuth valid": {
			cfg: auth.Config{
				UseMSI:   true,
				ClientID: testhelp.RandomUUID(),
			},
			expected:    auth.ManagedServiceIdentityUserAuth,
			expectError: false,
		},
		"ManagedServiceIdentitySystemAuth valid": {
			cfg: auth.Config{
				UseMSI: true,
			},
			expected:    auth.ManagedServiceIdentitySystemAuth,
			expectError: false,
		},
		"AzureDevOpsWorkloadIdentityFederationAuth valid": {
			cfg: auth.Config{
				UseOIDC:  true,
				TenantID: testhelp.RandomUUID(),
				ClientID: testhelp.RandomUUID(),
			},
			expected:    auth.AzureDevOpsWorkloadIdentityFederationAuth,
			expectError: false,
			pipelines:   true,
			envs: map[string]string{
				"SYSTEM_OIDCREQUESTURI": "https://vstoken.dev.azure.com/example/oidctoken",
			},
		},
		"AzureDevOpsWorkloadIdentityFederationAuth invalid": {
			cfg: auth.Config{
				UseOIDC:  true,
				ClientID: testhelp.RandomUUID(),
			},
			expected:    auth.AzureDevOpsWorkloadIdentityFederationAuth,
			expectError: true,
			pipelines:   true,
		},
		"ServicePrincipalOIDCAuth valid": {
			cfg: auth.Config{
				UseOIDC:  true,
				TenantID: testhelp.RandomUUID(),
				OIDC: auth.OIDCConfig{
					Token: "test-token",
				},
			},
			expected:    auth.ServicePrincipalOIDCAuth,
			expectError: false,
		},
		"ServicePrincipalOIDCAuth invalid": {
			cfg: auth.Config{
				UseOIDC: true,
			},
			expected:    auth.ServicePrincipalOIDCAuth,
			expectError: true,
		},
		"ServicePrincipalCertificateAuth valid": {
			cfg: auth.Config{
				TenantID:             testhelp.RandomUUID(),
				ClientID:             testhelp.RandomUUID(),
				ClientCertificate:    cert,
				ClientCertificateKey: key,
			},
			expected:    auth.ServicePrincipalCertificateAuth,
			expectError: false,
		},
		"ServicePrincipalCertificateAuth invalid": {
			cfg: auth.Config{
				ClientID:             testhelp.RandomUUID(),
				ClientCertificate:    cert,
				ClientCertificateKey: key,
			},
			expected:    auth.ServicePrincipalCertificateAuth,
			expectError: true,
		},
		"ServicePrincipalSecretAuth valid": {
			cfg: auth.Config{
				TenantID:     testhelp.RandomUUID(),
				ClientID:     testhelp.RandomUUID(),
				ClientSecret: "test-client-secret",
			},
			expected:    auth.ServicePrincipalSecretAuth,
			expectError: false,
		},
		"ServicePrincipalSecretAuth invalid": {
			cfg: auth.Config{
				ClientID:     testhelp.RandomUUID(),
				ClientSecret: "test-client-secret",
			},
			expected:    auth.ServicePrincipalSecretAuth,
			expectError: true,
		},
		"AzureCLIAuth valid": {
			cfg: auth.Config{
				UseCLI: true,
			},
			expected:    auth.AzureCLIAuth,
			expectError: false,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			for k, v := range testCase.envs {
				t.Setenv(k, v)
			}

			if testCase.pipelines {
				t.Setenv("SYSTEM_OIDCREQUESTURI", "https://vstoken.dev.azure.com/example/oidctoken")

				request, err := auth.BindOIDCRequest(nil, "test-token", "", testhelp.RandomUUID())
				require.NoError(t, err)

				testCase.cfg.OIDC.Request = request
			}

			credResponse, err := auth.NewCredential(testCase.cfg)
			if testCase.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected, credResponse.AuthMethod)
				assert.NotNil(t, credResponse.Cred)
			}
		})
	}
}

func TestUnit_NewCredential_AuthenticationCloud(t *testing.T) {
	t.Setenv("SYSTEM_OIDCREQUESTURI", "https://vstoken.dev.azure.com/example/oidctoken")

	certPass := testhelp.RandomName()
	cert, key, err := auth.ConvertBase64ToCert(testhelp.RandomP12CertB64(certPass), certPass)
	require.NoError(t, err)

	clouds := map[string]cloud.Configuration{
		"AzureGovernment": cloud.AzureGovernment,
		"Bleu": {
			ActiveDirectoryAuthorityHost: "https://login.sovcloud-identity.fr",
			Services:                     map[cloud.ServiceName]cloud.ServiceConfiguration{},
		},
	}

	for _, method := range []auth.AuthenticationMethod{
		auth.ServicePrincipalSecretAuth,
		auth.ServicePrincipalCertificateAuth,
		auth.ServicePrincipalOIDCAuth,
		auth.AzureDevOpsWorkloadIdentityFederationAuth,
	} {
		t.Run(string(method), func(t *testing.T) {
			cfg := auth.Config{
				TenantID: testhelp.RandomUUID(),
				ClientID: testhelp.RandomUUID(),
			}

			switch method {
			case auth.ServicePrincipalSecretAuth:
				cfg.ClientSecret = "test-client-secret"
			case auth.ServicePrincipalCertificateAuth:
				cfg.ClientCertificate = cert
				cfg.ClientCertificateKey = key
			case auth.ServicePrincipalOIDCAuth:
				cfg.UseOIDC = true
				cfg.OIDC.Token = "test-token"
			case auth.AzureDevOpsWorkloadIdentityFederationAuth:
				cfg.UseOIDC = true
				request, err := auth.BindOIDCRequest(nil, "test-token", "", testhelp.RandomUUID())
				require.NoError(t, err)

				cfg.OIDC.Request = request
			default:
				t.Fatalf("unexpected authentication method %q", method)
			}

			for cloudName, cloudCfg := range clouds {
				t.Run(cloudName, func(t *testing.T) {
					cloudTestCfg := cfg
					cloudTestCfg.Environment = cloudCfg

					response, err := auth.NewCredential(cloudTestCfg)
					require.NoError(t, err)
					require.Equal(t, method, response.AuthMethod)
				})
			}

			cfg.Environment = cloud.Configuration{ActiveDirectoryAuthorityHost: "http://invalid.example.com"}
			_, err = auth.NewCredential(cfg)
			require.ErrorContains(t, err, "cannot use an authority host without https")
		})
	}
}
