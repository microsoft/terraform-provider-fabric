// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import (
	"strings"

	timeoutsD "github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts" //revive:disable-line:import-alias-naming
	timeoutsR "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

type resourcePolicySetActivationModel struct {
	WorkspaceID  customtypes.UUID `tfsdk:"workspace_id"`
	PolicySetID  customtypes.UUID `tfsdk:"policy_set_id"`
	ScopeType    types.String     `tfsdk:"scope_type"`
	CapacityID   customtypes.UUID `tfsdk:"capacity_id"`
	AllowReplace types.Bool       `tfsdk:"allow_replace"`
	Timeouts     timeoutsR.Value  `tfsdk:"timeouts"`
}

// manages reports whether the given policy set is the one this resource activated.
func (m *resourcePolicySetActivationModel) manages(workspaceID, policySetID string) bool {
	return strings.EqualFold(m.WorkspaceID.ValueString(), workspaceID) &&
		strings.EqualFold(m.PolicySetID.ValueString(), policySetID)
}

type dataSourcePolicySetActivationModel struct {
	CapacityID  customtypes.UUID `tfsdk:"capacity_id"`
	WorkspaceID customtypes.UUID `tfsdk:"workspace_id"`
	PolicySetID customtypes.UUID `tfsdk:"policy_set_id"`
	DisplayName types.String     `tfsdk:"display_name"`
	Description types.String     `tfsdk:"description"`
	Timeouts    timeoutsD.Value  `tfsdk:"timeouts"`
}

func (to *dataSourcePolicySetActivationModel) set(from fabpolicyset.ActivePolicySetResponse) {
	to.WorkspaceID = customtypes.NewUUIDPointerValue(from.WorkspaceID)
	to.PolicySetID = customtypes.NewUUIDPointerValue(from.ID)
	to.DisplayName = types.StringPointerValue(from.DisplayName)
	to.Description = types.StringPointerValue(from.Description)
}

type requestActivatePolicySet struct {
	fabpolicyset.ActivateInCapacityScopeRequest
}

func (to *requestActivatePolicySet) set(from resourcePolicySetActivationModel) {
	to.ScopeType = (*fabpolicyset.ScopeType)(from.ScopeType.ValueStringPointer())
	to.CapacityID = from.CapacityID.ValueStringPointer()
}

type requestDeactivatePolicySet struct {
	fabpolicyset.ScopeDeactivationRequest
}

func (to *requestDeactivatePolicySet) set(from resourcePolicySetActivationModel) {
	to.ScopeType = (*fabpolicyset.ScopeType)(from.ScopeType.ValueStringPointer())
}
