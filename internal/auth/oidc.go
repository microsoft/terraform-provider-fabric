// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package auth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// OIDCRequest binds a bearer to the validated endpoint and authentication flow.
type OIDCRequest struct {
	endpoint            string
	bearer              string
	serviceConnectionID string
}

// BindOIDCRequest validates the bearer and its endpoint. An empty source denotes an explicit bearer.
func BindOIDCRequest(requestURL *string, bearer, source, serviceConnectionID string) (OIDCRequest, error) {
	if serviceConnectionID != "" {
		if bearer == "" {
			return OIDCRequest{}, errors.New("OIDC: provide an Azure DevOps request token for the service connection")
		}

		if source == "ACTIONS_ID_TOKEN_REQUEST_TOKEN" {
			return OIDCRequest{}, errors.New("OIDC: request token source is not supported for an Azure DevOps service connection")
		}

		endpoint := os.Getenv("SYSTEM_OIDCREQUESTURI")

		host, err := oidcEndpointHost(endpoint, "443")
		if err != nil {
			return OIDCRequest{}, err
		}

		if host != "vstoken.dev.azure.com" && host != "dev.azure.com" && !strings.HasSuffix(host, ".visualstudio.com") {
			return OIDCRequest{}, errors.New("OIDC: token endpoint does not belong to Azure DevOps")
		}

		return OIDCRequest{endpoint: endpoint, bearer: bearer, serviceConnectionID: serviceConnectionID}, nil
	}

	if source == "SYSTEM_ACCESSTOKEN" {
		return OIDCRequest{}, errors.New("OIDC: SYSTEM_ACCESSTOKEN requires an Azure DevOps service connection")
	}

	github := source == "ACTIONS_ID_TOKEN_REQUEST_TOKEN"

	var requiredPort string
	if github {
		requiredPort = "443"
	}

	runtimeURL := ""
	if github {
		runtimeURL = strings.TrimSpace(os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"))
	}

	endpoint := runtimeURL
	if requestURL != nil {
		endpoint = *requestURL
	} else if github {
		// Preserve the legacy audience override only when it targets the runner endpoint.
		legacyURL := strings.TrimSpace(os.Getenv("FABRIC_OIDC_REQUEST_URL"))

		_, err := oidcEndpointHost(legacyURL, requiredPort)
		if err == nil && sameOIDCEndpoint(legacyURL, runtimeURL) {
			endpoint = legacyURL
		}
	}

	if endpoint == "" || bearer == "" {
		return OIDCRequest{}, errors.New("OIDC: provide a direct assertion or both a request URL and request token")
	}

	host, err := oidcEndpointHost(endpoint, requiredPort)
	if err != nil {
		return OIDCRequest{}, err
	}

	if github {
		if host != "actions.githubusercontent.com" && !strings.HasSuffix(host, ".actions.githubusercontent.com") {
			return OIDCRequest{}, errors.New("OIDC: token endpoint does not belong to GitHub Actions")
		}

		if requestURL != nil && !sameOIDCEndpoint(endpoint, runtimeURL) {
			return OIDCRequest{}, errors.New("OIDC: GitHub Actions request token requires the GitHub Actions runtime URL")
		}
	}

	return OIDCRequest{endpoint: endpoint, bearer: bearer}, nil
}

func oidcEndpointHost(rawURL, requiredPort string) (string, error) {
	endpoint, err := url.Parse(rawURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.Fragment != "" || endpoint.Opaque != "" {
		return "", errors.New("OIDC: request token endpoint must be an absolute HTTPS URL without userinfo or a fragment")
	}

	if requiredPort != "" && endpoint.Port() != "" && endpoint.Port() != requiredPort {
		return "", errors.New("OIDC: CI token endpoints require HTTPS port 443")
	}

	return strings.ToLower(endpoint.Hostname()), nil
}

func sameOIDCEndpoint(rawURL, runtimeURL string) bool {
	_, err := oidcEndpointHost(runtimeURL, "")
	if err != nil {
		return false
	}

	actual, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	expected, err := url.Parse(runtimeURL)
	if err != nil {
		return false
	}

	actualQuery, err := url.ParseQuery(actual.RawQuery)
	if err != nil {
		return false
	}

	expectedQuery, err := url.ParseQuery(expected.RawQuery)
	if err != nil {
		return false
	}

	// The audience is configurable, but runtime routing parameters are not.
	actualQuery.Del("audience")
	expectedQuery.Del("audience")

	return actual.Scheme == expected.Scheme &&
		actual.Hostname() == expected.Hostname() &&
		cmp.Or(actual.Port(), "443") == cmp.Or(expected.Port(), "443") &&
		cmp.Or(actual.EscapedPath(), "/") == cmp.Or(expected.EscapedPath(), "/") &&
		actualQuery.Encode() == expectedQuery.Encode()
}

func newOIDCHTTPClient() *http.Client {
	client := *http.DefaultClient
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &client
}

type pipelinesRequestPolicy struct {
	client   *http.Client
	endpoint string
	token    string
}

func (p pipelinesRequestPolicy) Do(request *policy.Request) (*http.Response, error) {
	req := request.Raw()
	if req.Header.Get("Authorization") != "Bearer "+p.token {
		return request.Next()
	}

	endpoint, err := url.Parse(p.endpoint)
	if err != nil || req.URL.Scheme != endpoint.Scheme || req.URL.Host != endpoint.Host ||
		req.URL.EscapedPath() != endpoint.EscapedPath() || req.URL.User != nil {
		return nil, errors.New("OIDC: Azure DevOps request token destination changed")
	}

	// #nosec G704 -- The CI bearer is pinned to its validated endpoint above; redirects are disabled.
	return p.client.Do(req)
}

func (o *OIDCConfig) getAssertion(ctx context.Context) (string, error) {
	if o.Token != "" {
		return o.Token, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.Request.endpoint, http.NoBody)
	if err != nil {
		return "", errors.New("getAssertion: failed to build request")
	}

	query, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		return "", errors.New("getAssertion: cannot parse URL query")
	}

	if query.Get("audience") == "" {
		query.Set("audience", "api://AzureADTokenExchange")
		req.URL.RawQuery = query.Encode()
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.Request.bearer)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := newOIDCHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("getAssertion: cannot request token: %w", err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("getAssertion: cannot parse response: %w", err)
	}

	if c := resp.StatusCode; c < http.StatusOK || c > http.StatusIMUsed {
		return "", fmt.Errorf("getAssertion: received HTTP status %d", resp.StatusCode)
	}

	var tokenResp struct {
		Count *int    `json:"count"`
		Value *string `json:"value"`
	}

	err = json.Unmarshal(body, &tokenResp)
	if err != nil {
		return "", fmt.Errorf("getAssertion: cannot unmarshal response: %w", err)
	}

	if tokenResp.Value == nil {
		return "", errors.New("getAssertion: nil JWT assertion received from OIDC provider")
	}

	return *tokenResp.Value, nil
}
