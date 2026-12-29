// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package auth_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/auth"
)

const (
	githubOIDCURL = "https://pipelines.actions.githubusercontent.com/example/idtoken?api-version=2.0"
	azureOIDCURL  = "https://vstoken.dev.azure.com/example/project/_apis/distributedtask/oidctoken"
	fakeCIBearer  = "fake-ci-bearer" // #nosec G101 -- Fake credentials used only by in-memory transports.
	fakeAssertion = "fake-oidc-assertion"
)

type oidcRoundTripper func(*http.Request) (*http.Response, error)

func (f oidcRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func mockOIDCHTTP(t *testing.T, handler func(*http.Request) (*http.Response, error)) {
	t.Helper()

	original := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: oidcRoundTripper(handler)}

	t.Cleanup(func() { http.DefaultClient = original })
}

func clearCustomOIDC(t *testing.T) {
	t.Helper()

	for _, key := range []string{"FABRIC_OIDC_REQUEST_URL", "FABRIC_OIDC_REQUEST_TOKEN", "ARM_OIDC_REQUEST_URL", "ARM_OIDC_REQUEST_TOKEN"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func oidcResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func oidcAuthConfig(oidc auth.OIDCConfig) auth.Config {
	return auth.Config{
		UseOIDC:  true,
		TenantID: "00000000-0000-0000-0000-000000000001",
		ClientID: "00000000-0000-0000-0000-000000000002",
		OIDC:     oidc,
	}
}

func oidcDiscoveryResponse(req *http.Request) *http.Response {
	if req.URL.Host != "login.microsoftonline.com" {
		return nil
	}

	switch {
	case strings.Contains(req.URL.Path, "/discovery/instance"):
		return oidcResponse(
			req,
			http.StatusOK,
			`{"tenant_discovery_endpoint":"https://login.microsoftonline.com/00000000-0000-0000-0000-000000000001/v2.0/.well-known/openid-configuration","metadata":[{"preferred_network":"login.microsoftonline.com","preferred_cache":"login.microsoftonline.com","aliases":["login.microsoftonline.com"]}]}`,
		)
	case strings.Contains(req.URL.Path, "/.well-known/openid-configuration"):
		return oidcResponse(
			req,
			http.StatusOK,
			`{"authorization_endpoint":"https://login.microsoftonline.com/00000000-0000-0000-0000-000000000001/oauth2/v2.0/authorize","token_endpoint":"https://login.microsoftonline.com/00000000-0000-0000-0000-000000000001/oauth2/v2.0/token","issuer":"https://login.microsoftonline.com/00000000-0000-0000-0000-000000000001/v2.0"}`,
		)
	default:
		return nil
	}
}

func TestUnit_OIDC_EndpointBinding(t *testing.T) {
	clearCustomOIDC(t)

	tests := []struct {
		name       string
		endpoint   string
		requestURL string
		source     string
		pipelines  bool
		valid      bool
	}{
		{name: "GitHub runtime", endpoint: githubOIDCURL, source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GitHub audience override", endpoint: githubOIDCURL, requestURL: githubOIDCURL + "&audience=custom", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GitHub explicit default port", endpoint: githubOIDCURL, requestURL: strings.Replace(githubOIDCURL, ".com/", ".com:443/", 1), source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GHES case and root path", endpoint: "https://CI.internal", requestURL: "https://ci.internal:443/", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GHES reordered query", endpoint: "https://ci.internal/id?b=2&a=1", requestURL: "https://ci.internal/id?a=1&b=2&audience=app", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GHES duplicate routing key", endpoint: githubOIDCURL, requestURL: githubOIDCURL + "&api-version=3", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GHES changed port", endpoint: "https://ci.internal:8443/id", requestURL: "https://ci.internal/id", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GHES path encoding differs", endpoint: "https://ci.internal/id", requestURL: "https://ci.internal/%69d", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GHES malformed override query", endpoint: githubOIDCURL, requestURL: githubOIDCURL + "&audience=%zz", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GHES duplicate audience", endpoint: githubOIDCURL, requestURL: githubOIDCURL + "&audience=a&%61udience=b", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub custom override", endpoint: githubOIDCURL, requestURL: "https://custom.example/token", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{
			name:       "GitHub different runtime path",
			endpoint:   githubOIDCURL,
			requestURL: "https://pipelines.actions.githubusercontent.com/other/idtoken?api-version=2.0",
			source:     "ACTIONS_ID_TOKEN_REQUEST_TOKEN",
		},
		{name: "GitHub routing query override", endpoint: githubOIDCURL, requestURL: strings.ReplaceAll(githubOIDCURL, "2.0", "3.0"), source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub HTTP", endpoint: "http://pipelines.actions.githubusercontent.com/token", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub userinfo", endpoint: "https://user@pipelines.actions.githubusercontent.com/token", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub GHES custom host", endpoint: "https://actions.example.com/idtoken?api-version=2.0", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", valid: true},
		{name: "GitHub malformed endpoint", endpoint: "https://%zz/token", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub missing endpoint", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "GitHub fragment", endpoint: githubOIDCURL + "#fragment", source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{name: "Azure runtime", endpoint: azureOIDCURL, source: "SYSTEM_ACCESSTOKEN", pipelines: true, valid: true},
		{name: "Azure explicit bearer", endpoint: azureOIDCURL, pipelines: true, valid: true},
		{name: "Azure dev.azure.com", endpoint: "https://dev.azure.com/example/project/oidctoken", source: "SYSTEM_ACCESSTOKEN", pipelines: true, valid: true},
		{name: "Azure legacy organization", endpoint: "https://example.visualstudio.com/project/oidctoken", source: "SYSTEM_ACCESSTOKEN", pipelines: true, valid: true},
		{name: "Azure self-hosted server", endpoint: "https://azdo.example.com/tfs/project/oidctoken", source: "SYSTEM_ACCESSTOKEN", pipelines: true, valid: true},
		{name: "Azure HTTP", endpoint: "http://vstoken.dev.azure.com/token", source: "SYSTEM_ACCESSTOKEN", pipelines: true},
		{name: "Azure missing endpoint", source: "SYSTEM_ACCESSTOKEN", pipelines: true},
		{name: "Azure rejects conflicting URL", endpoint: azureOIDCURL, requestURL: "https://custom.example/token", source: "SYSTEM_ACCESSTOKEN", pipelines: true},
		{name: "Azure rejects changed audience", endpoint: azureOIDCURL, requestURL: azureOIDCURL + "?audience=app", source: "SYSTEM_ACCESSTOKEN", pipelines: true},
		{name: "Azure malformed runtime query", endpoint: azureOIDCURL + "?bad=%zz", source: "SYSTEM_ACCESSTOKEN", pipelines: true},
		{name: "Azure bearer without service connection", endpoint: githubOIDCURL, source: "SYSTEM_ACCESSTOKEN"},
		{name: "GitHub bearer with service connection", endpoint: azureOIDCURL, source: "ACTIONS_ID_TOKEN_REQUEST_TOKEN", pipelines: true},
		{
			name:       "FABRIC bearer with service connection rejects conflicting URL",
			endpoint:   azureOIDCURL,
			requestURL: "https://custom.example/token",
			source:     "FABRIC_OIDC_REQUEST_TOKEN",
			pipelines:  true,
		},
		{
			name:       "ARM bearer with service connection rejects conflicting URL",
			endpoint:   azureOIDCURL,
			requestURL: "https://custom.example/token",
			source:     "ARM_OIDC_REQUEST_TOKEN",
			pipelines:  true,
		},
		{name: "explicit custom credentials", endpoint: "https://custom.example/token", valid: true},
		{name: "explicit custom HTTPS port", endpoint: "https://custom.example:8443/token", valid: true},
		{name: "enterprise IPv6 and escaped space", endpoint: "https://[::1]:65535/Team%20Name/token", valid: true},
		{name: "empty port", endpoint: "https://custom.example:/token"},
		{name: "port zero", endpoint: "https://custom.example:0/token"},
		{name: "port overflow", endpoint: "https://custom.example:65536/token"},
		{name: "non-numeric port", endpoint: "https://custom.example:abc/token"},
		{name: "multiple ports", endpoint: "https://custom.example:443:8443/token"},
		{name: "padded port", endpoint: "https://custom.example:0443/token"},
		{name: "encoded separator", endpoint: "https://custom.example/a%2Fb"},
		{name: "encoded backslash", endpoint: "https://custom.example/a%5Cb"},
		{name: "encoded control", endpoint: "https://custom.example/a%00b"},
		{name: "encoded dot segments", endpoint: "https://custom.example/a/%2E./token"},
		{name: "dot segment", endpoint: "https://custom.example/./token"},
		{name: "opaque", endpoint: "https:custom.example/token"},
		{name: "empty fragment", endpoint: "https://custom.example/token#"},
		{name: "malformed query encoding", endpoint: "https://custom.example/token?a=%zz"},
		{name: "malformed query separator", endpoint: "https://custom.example/token?a=1;b=2"},
		{name: "explicit custom HTTP rejected", endpoint: "http://custom.example/token"},
		{name: "explicit custom relative URL rejected", endpoint: "/token"},
		{name: "explicit custom userinfo rejected", endpoint: "https://user@custom.example/token"},
	}

	mockOIDCHTTP(t, func(_ *http.Request) (*http.Response, error) {
		t.Fatal("credential construction must not send requests")

		return nil, errors.New("unexpected token request")
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", tt.endpoint)
			t.Setenv("SYSTEM_OIDCREQUESTURI", tt.endpoint)

			requestURL := tt.requestURL
			if requestURL == "" {
				requestURL = tt.endpoint
			}

			var serviceConnectionID string
			if tt.pipelines {
				serviceConnectionID = "fake-service-connection"
			}

			_, err := auth.BindOIDCRequest(&requestURL, fakeCIBearer, tt.source, serviceConnectionID)
			if tt.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.NotContains(t, err.Error(), fakeCIBearer)
			}
		})
	}
}

func TestUnit_OIDC_Requests(t *testing.T) {
	clearCustomOIDC(t)

	for _, mode := range []string{"github", "github audience", "github legacy audience", "pipelines", "custom", "arm", "direct"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", githubOIDCURL)
			t.Setenv("SYSTEM_OIDCREQUESTURI", azureOIDCURL)

			var oidc auth.OIDCConfig

			requestURL, source, serviceConnectionID := githubOIDCURL, "ACTIONS_ID_TOKEN_REQUEST_TOKEN", ""
			endpointHost := "pipelines.actions.githubusercontent.com"
			expectedAudience := "api://AzureADTokenExchange"

			switch mode {
			case "github audience":
				requestURL = strings.Replace(githubOIDCURL, ".com/", ".COM:443/", 1) + "&audience=custom"
				expectedAudience = "custom"
			case "github legacy audience":
				t.Setenv("FABRIC_OIDC_REQUEST_URL", githubOIDCURL+"&audience=custom")

				expectedAudience = "custom"
			case "pipelines":
				requestURL = azureOIDCURL
				source = "SYSTEM_ACCESSTOKEN"
				serviceConnectionID = "fake-service-connection"
				endpointHost = "vstoken.dev.azure.com"
			case "custom", "arm":
				prefix := "FABRIC"
				if mode == "arm" {
					prefix = "ARM"
				}

				t.Setenv(prefix+"_OIDC_REQUEST_URL", "https://custom.example/token")

				source = prefix + "_OIDC_REQUEST_TOKEN"
				endpointHost = "custom.example"
			case "direct":
				oidc.Token = fakeAssertion
			}

			if oidc.Token == "" {
				urlOverride := &requestURL
				if mode == "github legacy audience" || mode == "custom" || mode == "arm" {
					urlOverride = nil
				}

				request, err := auth.BindOIDCRequest(urlOverride, fakeCIBearer, source, serviceConnectionID)
				require.NoError(t, err)

				oidc.Request = request
			}

			requests, exchanges, exchangeRedirects := 0, 0, 0

			mockOIDCHTTP(t, func(req *http.Request) (*http.Response, error) {
				if res := oidcDiscoveryResponse(req); res != nil {
					return res, nil
				}

				switch {
				case req.URL.Host == endpointHost:
					requests++

					require.Equal(t, "Bearer "+fakeCIBearer, req.Header.Get("Authorization"))

					if mode == "pipelines" {
						require.Equal(t, http.MethodPost, req.Method)
						require.Equal(t, "Suppress", req.Header.Get("X-Tfs-Fedauthredirect"))
						require.Equal(t, "7.1", req.URL.Query().Get("api-version"))
						require.Equal(t, "fake-service-connection", req.URL.Query().Get("serviceConnectionId"))

						return oidcResponse(req, http.StatusOK, `{"oidcToken":"`+fakeAssertion+`"}`), nil
					}

					require.Equal(t, http.MethodGet, req.Method)
					require.Equal(t, expectedAudience, req.URL.Query().Get("audience"))

					return oidcResponse(req, http.StatusOK, `{"value":"`+fakeAssertion+`"}`), nil
				case req.URL.Host == "login.microsoftonline.com" && strings.HasSuffix(req.URL.Path, "/token"):
					require.NoError(t, req.ParseForm())
					require.Equal(t, fakeAssertion, req.Form.Get("client_assertion"))

					if req.URL.Path != "/exchange/token" {
						exchangeRedirects++
						res := oidcResponse(req, http.StatusTemporaryRedirect, "")
						res.Header.Set("Location", "/exchange/token")

						return res, nil
					}

					exchanges++

					return oidcResponse(req, http.StatusOK, `{"access_token":"fake-access-token","expires_in":3600,"token_type":"Bearer"}`), nil
				default:
					t.Fatalf("unexpected mocked request: %s", req.URL.Redacted())

					return nil, errors.New("unexpected token request")
				}
			})

			cred, err := auth.NewCredentialWithTransport(oidcAuthConfig(oidc), http.DefaultClient)
			require.NoError(t, err)
			token, err := cred.Cred.GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{"https://api.fabric.microsoft.com/.default"}})
			require.NoError(t, err)
			require.Equal(t, "fake-access-token", token.Token)
			require.Equal(t, 1, exchanges)
			require.Equal(t, 1, exchangeRedirects)

			if mode == "direct" {
				require.Zero(t, requests)
			} else {
				require.Equal(t, 1, requests)
			}
		})
	}
}

func TestUnit_OIDC_Redirects(t *testing.T) {
	clearCustomOIDC(t)

	for _, mode := range []string{"github", "pipelines", "custom"} {
		for _, status := range []int{301, 302, 303, 307, 308} {
			for _, target := range []string{"http://pipelines.actions.githubusercontent.com/other", "https://other.actions.githubusercontent.com/other", "https://custom.example/token", "/other"} {
				t.Run(fmt.Sprintf("%s/status=%d/target=%s", mode, status, target), func(t *testing.T) {
					t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", githubOIDCURL)
					t.Setenv("SYSTEM_OIDCREQUESTURI", azureOIDCURL)

					requestURL, source, serviceConnectionID := githubOIDCURL, "ACTIONS_ID_TOKEN_REQUEST_TOKEN", ""

					switch mode {
					case "pipelines":
						requestURL = azureOIDCURL
						source = "SYSTEM_ACCESSTOKEN"
						serviceConnectionID = "fake-service-connection"
					case "custom":
						requestURL = "https://issuer.internal/token"
						source = ""
					}

					request, err := auth.BindOIDCRequest(&requestURL, fakeCIBearer, source, serviceConnectionID)
					require.NoError(t, err)

					requests := 0

					mockOIDCHTTP(t, func(req *http.Request) (*http.Response, error) {
						if res := oidcDiscoveryResponse(req); res != nil {
							return res, nil
						}

						requests++

						require.Equal(t, "Bearer "+fakeCIBearer, req.Header.Get("Authorization"))
						res := oidcResponse(req, status, "")
						res.Header.Set("Location", target)

						return res, nil
					})

					cred, err := auth.NewCredentialWithTransport(oidcAuthConfig(auth.OIDCConfig{Request: request}), http.DefaultClient)
					require.NoError(t, err)
					_, err = cred.Cred.GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{"https://api.fabric.microsoft.com/.default"}})
					require.Error(t, err)
					require.Equal(t, 1, requests)
					require.NotContains(t, err.Error(), fakeCIBearer)
					require.NotContains(t, err.Error(), fakeAssertion)
				})
			}
		}
	}
}
