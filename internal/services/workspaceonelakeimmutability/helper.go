// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

func getImmutabilityPolicy(
	ctx context.Context,
	client *fabcore.OneLakeSettingsClient,
	workspaceID, scope string,
	operation utils.Operation,
	errNotFound error,
) (fabcore.ImmutabilityPolicy, bool, diag.Diagnostics) {
	policies, diags := getImmutabilityPolicies(ctx, client, workspaceID, operation, errNotFound)
	if diags.HasError() {
		return fabcore.ImmutabilityPolicy{}, false, diags
	}

	policy, found := findImmutabilityPolicy(policies, scope)

	return policy, found, nil
}

func getImmutabilityPolicies(
	ctx context.Context,
	client *fabcore.OneLakeSettingsClient,
	workspaceID string,
	operation utils.Operation,
	errNotFound error,
) ([]fabcore.ImmutabilityPolicy, diag.Diagnostics) {
	response, err := client.GetSettings(ctx, workspaceID, nil)
	if diags := utils.GetDiagsFromError(ctx, err, operation, errNotFound); diags.HasError() {
		return nil, diags
	}

	return response.ImmutabilityPolicies, nil
}

func findImmutabilityPolicy(policies []fabcore.ImmutabilityPolicy, scope string) (fabcore.ImmutabilityPolicy, bool) {
	for _, policy := range policies {
		if policy.Scope != nil && string(*policy.Scope) == scope {
			return policy, true
		}
	}

	return fabcore.ImmutabilityPolicy{}, false
}
