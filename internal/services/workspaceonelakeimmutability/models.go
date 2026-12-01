// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability

import (
	"context"

	timeoutsD "github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts" //revive:disable-line:import-alias-naming
	timeoutsR "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

type oneLakeImmutabilityPolicyModel struct {
	Scope         types.String `tfsdk:"scope"`
	RetentionDays types.Int64  `tfsdk:"retention_days"`
}

func (to *oneLakeImmutabilityPolicyModel) set(from fabcore.ImmutabilityPolicy) {
	to.Scope = types.StringPointerValue((*string)(from.Scope))

	var retentionDays *int64

	if from.RetentionDays != nil {
		value := int64(*from.RetentionDays)
		retentionDays = &value
	}

	to.RetentionDays = types.Int64PointerValue(retentionDays)
}

type baseWorkspaceOneLakeImmutabilityPolicyModel struct {
	WorkspaceID   customtypes.UUID `tfsdk:"workspace_id"`
	Scope         types.String     `tfsdk:"scope"`
	RetentionDays types.Int64      `tfsdk:"retention_days"`
}

func (to *baseWorkspaceOneLakeImmutabilityPolicyModel) set(workspaceID string, from fabcore.ImmutabilityPolicy) {
	to.WorkspaceID = customtypes.NewUUIDValue(workspaceID)
	to.Scope = types.StringPointerValue((*string)(from.Scope))
	to.RetentionDays = int32PointerToInt64Value(from.RetentionDays)
}

func int32PointerToInt64Value(value *int32) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(int64(*value))
}

/*
DATA-SOURCE
*/

type dataSourceWorkspaceOneLakeImmutabilityPolicyModel struct {
	baseWorkspaceOneLakeImmutabilityPolicyModel

	Timeouts timeoutsD.Value `tfsdk:"timeouts"`
}

type dataSourceWorkspaceOneLakeImmutabilityPoliciesModel struct {
	WorkspaceID customtypes.UUID                                                  `tfsdk:"workspace_id"`
	Values      supertypes.SetNestedObjectValueOf[oneLakeImmutabilityPolicyModel] `tfsdk:"values"`
	Timeouts    timeoutsD.Value                                                   `tfsdk:"timeouts"`
}

func (to *dataSourceWorkspaceOneLakeImmutabilityPoliciesModel) setValues(ctx context.Context, from []fabcore.ImmutabilityPolicy) diag.Diagnostics {
	values := make([]*oneLakeImmutabilityPolicyModel, 0, len(from))
	for _, policy := range from {
		var policyModel oneLakeImmutabilityPolicyModel
		policyModel.set(policy)
		values = append(values, &policyModel)
	}

	return to.Values.Set(ctx, values)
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
