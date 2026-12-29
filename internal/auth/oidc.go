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
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// OIDCRequest binds a bearer to the validated endpoint and authentication flow.
type OIDCRequest struct {
	endpoint            string
	bearer              string
	serviceConnectionID string
}

// BindOIDCRequest takes only the provider-block URL. Resolve environment URLs
// here, after identifying the bearer source, never by independent fallback.
func BindOIDCRequest(requestURL *string, bearer, source, serviceConnectionID string) (OIDCRequest, error) {
	if strings.TrimSpace(bearer) == "" {
		return OIDCRequest{}, errors.New("OIDC: provide a direct assertion or a request token and its matching endpoint")
	}

	var (
		endpoint string
		err      error
	)

	switch {
	case serviceConnectionID != "":
		if source == "ACTIONS_ID_TOKEN_REQUEST_TOKEN" {
			return OIDCRequest{}, errors.New("OIDC: request token source is not supported for an Azure DevOps service connection")
		}

		endpoint, err = pipelinesEndpoint(requestURL)
	case source == "SYSTEM_ACCESSTOKEN":
		return OIDCRequest{}, errors.New("OIDC: SYSTEM_ACCESSTOKEN requires an Azure DevOps service connection")
	case source == "ACTIONS_ID_TOKEN_REQUEST_TOKEN":
		endpoint, err = githubEndpoint(requestURL)
	default:
		endpoint, err = customEndpoint(requestURL, source)
	}

	if err != nil {
		return OIDCRequest{}, err
	}

	return OIDCRequest{endpoint: endpoint, bearer: bearer, serviceConnectionID: serviceConnectionID}, nil
}

func customEndpoint(requestURL *string, source string) (string, error) {
	var endpoint string
	if source == "" && requestURL != nil {
		endpoint = *requestURL
	}

	for _, prefix := range []string{"FABRIC_OIDC_REQUEST_", "ARM_OIDC_REQUEST_"} {
		value, hasURL := os.LookupEnv(prefix + "URL")
		_, hasToken := os.LookupEnv(prefix + "TOKEN")

		if source == prefix+"TOKEN" {
			if requestURL != nil {
				return "", errors.New("OIDC: oidc_request_url cannot be paired with an environment request token")
			}

			endpoint = strings.TrimSpace(value)
		} else if hasURL || hasToken {
			return "", errors.New("OIDC: configure a custom request URL and token together in exactly one source: provider, FABRIC_ or ARM_")
		}
	}

	if endpoint == "" {
		return "", errors.New("OIDC: missing request URL from the same source as the request token")
	}

	_, err := parseOIDCEndpoint(endpoint)

	return endpoint, err
}

func pipelinesEndpoint(requestURL *string) (string, error) {
	raw := os.Getenv("SYSTEM_OIDCREQUESTURI")

	runtimeURL, err := parseOIDCEndpoint(raw)
	if err != nil {
		return "", err
	}

	check := func(name, value string) error {
		candidate, err := parseOIDCEndpoint(value)
		if err != nil || !sameOIDCEndpoint(candidate, runtimeURL) {
			return fmt.Errorf("OIDC: %s must match SYSTEM_OIDCREQUESTURI for an Azure DevOps service connection", name)
		}

		return nil
	}

	if requestURL != nil {
		err := check("oidc_request_url", *requestURL)
		if err != nil {
			return "", err
		}
	}

	for _, name := range []string{"FABRIC_OIDC_REQUEST_URL", "ARM_OIDC_REQUEST_URL"} {
		if value, ok := os.LookupEnv(name); ok {
			err := check(name, value)
			if err != nil {
				return "", err
			}
		}
	}

	return raw, nil
}

func githubEndpoint(requestURL *string) (string, error) {
	raw := strings.TrimSpace(os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"))

	runtimeURL, err := parseOIDCEndpoint(raw)
	if err != nil {
		return "", err
	}

	legacyURL, legacy := os.LookupEnv("FABRIC_OIDC_REQUEST_URL")
	if _, arm := os.LookupEnv("ARM_OIDC_REQUEST_URL"); arm || (legacy && requestURL != nil) {
		return "", errors.New("OIDC: conflicting request URL sources for GitHub Actions")
	}

	if legacy {
		requestURL = &legacyURL
	}

	if requestURL == nil {
		return raw, nil
	}

	override, err := parseOIDCEndpoint(*requestURL)
	if err != nil {
		return "", err
	}

	// Copy only the audience. Compare everything else, then use the runner's URL.
	query := runtimeURL.Query()
	query.Del("audience")

	if values, ok := override.Query()["audience"]; ok {
		query["audience"] = values
	}

	runtimeURL.RawQuery = query.Encode()
	if !sameOIDCEndpoint(override, runtimeURL) {
		return "", errors.New("OIDC: GitHub Actions request token requires the GitHub Actions runtime URL")
	}

	return runtimeURL.String(), nil
}

func parseOIDCEndpoint(rawURL string) (*url.URL, error) {
	endpoint, err := url.Parse(rawURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || strings.Contains(rawURL, "#") || endpoint.Opaque != "" {
		return nil, errors.New("OIDC: request token endpoint must be an absolute HTTPS URL without userinfo or a fragment")
	}

	if port := endpoint.Port(); port != "" || strings.HasSuffix(endpoint.Host, ":") {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || strings.HasPrefix(port, "0") {
			return nil, errors.New("OIDC: endpoint port must be a decimal number from 1 to 65535 without leading zeros")
		}

		_, _, err = net.SplitHostPort(endpoint.Host)
		if err != nil {
			return nil, errors.New("OIDC: invalid endpoint host and port")
		}
	}

	if strings.Contains(endpoint.Path, `\`) || strings.IndexFunc(endpoint.Path, unicode.IsControl) >= 0 ||
		strings.Count(endpoint.Path, "/") != strings.Count(endpoint.EscapedPath(), "/") {
		return nil, errors.New("OIDC: invalid or ambiguous endpoint path")
	}

	for segment := range strings.SplitSeq(endpoint.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, errors.New("OIDC: endpoint path must not contain dot segments")
		}
	}

	query, err := url.ParseQuery(endpoint.RawQuery)
	if err != nil || len(query["audience"]) > 1 {
		return nil, errors.New("OIDC: malformed endpoint query or duplicate audience")
	}

	return endpoint, nil
}

func sameOIDCEndpoint(actual, expected *url.URL) bool {
	return actual.Scheme == expected.Scheme &&
		strings.EqualFold(actual.Hostname(), expected.Hostname()) &&
		cmp.Or(actual.Port(), "443") == cmp.Or(expected.Port(), "443") &&
		cmp.Or(actual.EscapedPath(), "/") == cmp.Or(expected.EscapedPath(), "/") &&
		actual.Query().Encode() == expected.Query().Encode()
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
