// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability

import (
	timeoutsD "github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts" //revive:disable-line:import-alias-naming
	timeoutsR "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

type baseWorkspaceOneLakeImmutabilityPolicyModel struct {
	WorkspaceID   customtypes.UUID `tfsdk:"workspace_id"`
	Scope         types.String     `tfsdk:"scope"`
	RetentionDays types.Int64      `tfsdk:"retention_days"`
}

func (to *baseWorkspaceOneLakeImmutabilityPolicyModel) set(workspaceID string, from fabcore.ImmutabilityPolicy) {
	to.WorkspaceID = customtypes.NewUUIDValue(workspaceID)

	to.Scope = types.StringPointerValue((*string)(from.Scope))

	var retentionDays *int64

	if from.RetentionDays != nil {
		value := int64(*from.RetentionDays)
		retentionDays = &value
	}

	to.RetentionDays = types.Int64PointerValue(retentionDays)
}

/*
DATA-SOURCE
*/

type dataSourceWorkspaceOneLakeImmutabilityPolicyModel struct {
	baseWorkspaceOneLakeImmutabilityPolicyModel

	Timeouts timeoutsD.Value `tfsdk:"timeouts"`
}

/*
RESOURCE
*/

type resourceWorkspaceOneLakeImmutabilityPolicyModel struct {
	baseWorkspaceOneLakeImmutabilityPolicyModel

	Timeouts timeoutsR.Value `tfsdk:"timeouts"`
}

type requestModifyWorkspaceOneLakeImmutabilityPolicy struct {
	fabcore.ImmutabilityPolicyRequest
}

func (to *requestModifyWorkspaceOneLakeImmutabilityPolicy) set(from resourceWorkspaceOneLakeImmutabilityPolicyModel) {
	scope := fabcore.ImmutabilityScope(from.Scope.ValueString())
	retentionDays := int32(from.RetentionDays.ValueInt64()) //nolint:gosec // The schema validator enforces the SDK int32 range.

	to.ImmutabilityPolicyRequest = fabcore.ImmutabilityPolicyRequest{
		Scope:         &scope,
		RetentionDays: &retentionDays,
	}
}
