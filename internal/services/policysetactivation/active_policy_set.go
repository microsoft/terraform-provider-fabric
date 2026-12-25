// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

// Error codes that the Policy Set activation API documents and the SDK does not define.
var (
	errActivePolicySetNotFound   = errors.New("ActivePolicySetNotFoundForCapacity")
	errPolicySetNotActiveOnScope = errors.New("PolicySetNotActiveOnScope")
)

// getActivePolicySet returns the policy set that is active on the capacity, or nil when there is none.
func getActivePolicySet(
	ctx context.Context,
	client *fabpolicyset.ActivationClient,
	capacityID string,
	operation utils.Operation,
) (*fabpolicyset.ActivePolicySetResponse, diag.Diagnostics) {
	respGet, err := client.GetActiveForCapacity(ctx, capacityID, nil)

	diags := utils.GetDiagsFromError(ctx, err, operation, errActivePolicySetNotFound)
	if utils.IsErr(diags, errActivePolicySetNotFound) {
		return nil, nil
	}

	if diags.HasError() {
		return nil, diags
	}

	if respGet.ID == nil || respGet.WorkspaceID == nil {
		diags.AddError(
			"Invalid active Policy Set response",
			fmt.Sprintf("The API response for capacity %s is missing the Policy Set ID or the workspace ID.", capacityID),
		)

		return nil, diags
	}

	return &respGet.ActivePolicySetResponse, nil
}
