// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
)

var (
	_ resource.ResourceWithConfigure   = (*resourcePolicySetActivation)(nil)
	_ resource.ResourceWithImportState = (*resourcePolicySetActivation)(nil)
)

type resourcePolicySetActivation struct {
	pConfigData *pconfig.ProviderData
	client      *fabpolicyset.ActivationClient
	TypeInfo    tftypeinfo.TFTypeInfo
}

func NewResourcePolicySetActivation() resource.Resource {
	return &resourcePolicySetActivation{
		TypeInfo: ItemTypeInfo,
	}
}

func (r *resourcePolicySetActivation) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = r.TypeInfo.FullTypeName(false)
}

func (r *resourcePolicySetActivation) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = itemSchema().GetResource(ctx)
}

func (r *resourcePolicySetActivation) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	pConfigData, ok := req.ProviderData.(*pconfig.ProviderData)
	if !ok {
		resp.Diagnostics.AddError(
			common.ErrorResourceConfigType,
			fmt.Sprintf(common.ErrorFabricClientType, req.ProviderData),
		)

		return
	}

	r.pConfigData = pConfigData

	if resp.Diagnostics.Append(fabricitem.IsPreviewMode(r.TypeInfo.Name, r.TypeInfo.IsPreview, r.pConfigData.Preview)...); resp.Diagnostics.HasError() {
		return
	}

	r.client = fabpolicyset.NewClientFactoryWithClient(*pConfigData.FabricClient).NewActivationClient()
}

func (r *resourcePolicySetActivation) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "CREATE", map[string]any{"action": "start"})

	var plan resourcePolicySetActivationModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Create(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if resp.Diagnostics.Append(r.activate(ctx, plan, plan.AllowReplace.ValueBool(), utils.OperationCreate)...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "CREATE", map[string]any{"action": "end"})
}

func (r *resourcePolicySetActivation) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "READ", map[string]any{"action": "start"})

	var state resourcePolicySetActivationModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := state.Timeouts.Read(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	active, diags := getActivePolicySet(ctx, r.client, state.CapacityID.ValueString(), utils.OperationRead)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	if active == nil || !state.manages(*active.WorkspaceID, *active.ID) {
		resp.Diagnostics.AddWarning(
			"Policy Set is no longer active",
			notActiveDetail(state, active)+" It may have been changed outside of Terraform. Removing object from state.",
		)
		resp.State.RemoveResource(ctx)

		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "READ", map[string]any{"action": "end"})
}

func (r *resourcePolicySetActivation) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "UPDATE", map[string]any{"action": "start"})

	var plan, state resourcePolicySetActivationModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Update(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if !state.manages(plan.WorkspaceID.ValueString(), plan.PolicySetID.ValueString()) {
		if resp.Diagnostics.Append(r.swap(ctx, plan, state)...); resp.Diagnostics.HasError() {
			return
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "UPDATE", map[string]any{"action": "end"})
}

func (r *resourcePolicySetActivation) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "DELETE", map[string]any{"action": "start"})

	var state resourcePolicySetActivationModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := state.Timeouts.Delete(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// The deactivation request has no capacity, so it would also deactivate a policy set
	// that was moved to another capacity outside of Terraform.
	active, diags := getActivePolicySet(ctx, r.client, state.CapacityID.ValueString(), utils.OperationDelete)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	if active == nil || !state.manages(*active.WorkspaceID, *active.ID) {
		resp.Diagnostics.AddWarning(
			"Policy Set was not deactivated",
			notActiveDetail(state, active)+" It may have been changed outside of Terraform. Nothing was deactivated.",
		)

		return
	}

	var reqDeactivate requestDeactivatePolicySet

	reqDeactivate.set(state)

	_, err := r.client.Deactivate(
		ctx,
		state.WorkspaceID.ValueString(),
		state.PolicySetID.ValueString(),
		reqDeactivate.ScopeDeactivationRequest,
		nil,
	)

	diags = utils.GetDiagsFromError(ctx, err, utils.OperationDelete, errPolicySetNotActiveOnScope)
	utils.IsErrNotFound(state.PolicySetID.ValueString(), &diags, errPolicySetNotActiveOnScope)

	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "DELETE", map[string]any{"action": "end"})
}

func (r *resourcePolicySetActivation) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "IMPORT", map[string]any{"action": "start"})
	tflog.Trace(ctx, "IMPORT", map[string]any{"id": req.ID})

	parts := strings.Split(req.ID, "/")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			common.ErrorImportIdentifierHeader,
			fmt.Sprintf(common.ErrorImportIdentifierDetails, "WorkspaceID/PolicySetID/CapacityID"),
		)

		return
	}

	workspaceID, diags := customtypes.NewUUIDValueMust(parts[0])
	resp.Diagnostics.Append(diags...)

	policySetID, diags := customtypes.NewUUIDValueMust(parts[1])
	resp.Diagnostics.Append(diags...)

	capacityID, diags := customtypes.NewUUIDValueMust(parts[2])
	resp.Diagnostics.Append(diags...)

	var timeout timeouts.Value

	resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root("timeouts"), &timeout)...)

	if resp.Diagnostics.HasError() {
		return
	}

	state := resourcePolicySetActivationModel{
		WorkspaceID:  workspaceID,
		PolicySetID:  policySetID,
		ScopeType:    types.StringValue(string(fabpolicyset.ScopeTypeCapacity)),
		CapacityID:   capacityID,
		AllowReplace: types.BoolValue(false),
		Timeouts:     timeout,
	}

	readTimeout, diags := timeout.Read(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	active, diags := getActivePolicySet(ctx, r.client, capacityID.ValueString(), utils.OperationImport)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	if active == nil || !state.manages(*active.WorkspaceID, *active.ID) {
		resp.Diagnostics.AddError(
			"Policy Set is not active",
			notActiveDetail(state, active)+" Only an active Policy Set can be imported.",
		)

		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "IMPORT", map[string]any{"action": "end"})
}

// swap activates the planned policy set over the one in the state, so that the enforcement has no gap.
// Unless allow_replace is set, it only replaces the policy set that this resource activated.
func (r *resourcePolicySetActivation) swap(ctx context.Context, plan, state resourcePolicySetActivationModel) diag.Diagnostics {
	allowReplace := plan.AllowReplace.ValueBool()

	if !allowReplace {
		active, diags := getActivePolicySet(ctx, r.client, state.CapacityID.ValueString(), utils.OperationUpdate)
		if diags.HasError() {
			return diags
		}

		allowReplace = active != nil && state.manages(*active.WorkspaceID, *active.ID)
	}

	return r.activate(ctx, plan, allowReplace, utils.OperationUpdate)
}

func (r *resourcePolicySetActivation) activate(
	ctx context.Context,
	model resourcePolicySetActivationModel,
	allowReplace bool, //revive:disable-line:flag-parameter
	operation utils.Operation,
) diag.Diagnostics {
	var reqActivate requestActivatePolicySet

	reqActivate.set(model)

	_, err := r.client.Activate(
		ctx,
		model.WorkspaceID.ValueString(),
		model.PolicySetID.ValueString(),
		&reqActivate.ActivateInCapacityScopeRequest,
		&fabpolicyset.ActivationClientActivateOptions{AllowReplace: &allowReplace},
	)

	return utils.GetDiagsFromError(ctx, err, operation, nil)
}

// notActiveDetail describes what is active on the capacity instead of the policy set in the model.
func notActiveDetail(model resourcePolicySetActivationModel, active *fabpolicyset.ActivePolicySetResponse) string {
	if active == nil {
		return fmt.Sprintf(
			"Policy Set %s in workspace %s is not active on capacity %s, and no other Policy Set is.",
			model.PolicySetID.ValueString(),
			model.WorkspaceID.ValueString(),
			model.CapacityID.ValueString(),
		)
	}

	return fmt.Sprintf(
		"Policy Set %s in workspace %s is not active on capacity %s. The active Policy Set is %s in workspace %s.",
		model.PolicySetID.ValueString(),
		model.WorkspaceID.ValueString(),
		model.CapacityID.ValueString(),
		*active.ID,
		*active.WorkspaceID,
	)
}
