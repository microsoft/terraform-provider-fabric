// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.ResourceWithConfigure   = (*resourceMonitoringDataCollection)(nil)
	_ resource.ResourceWithImportState = (*resourceMonitoringDataCollection)(nil)
)

type resourceMonitoringDataCollection struct {
	pConfigData *pconfig.ProviderData
	client      *fabmonitoring.DataCollectionClient
	itemsClient *fabmonitoring.ItemsClient
	TypeInfo    tftypeinfo.TFTypeInfo
}

func NewResourceMonitoringDataCollection() resource.Resource {
	return &resourceMonitoringDataCollection{
		TypeInfo: ItemTypeInfo,
	}
}

func (r *resourceMonitoringDataCollection) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = r.TypeInfo.FullTypeName(false)
}

func (r *resourceMonitoringDataCollection) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = itemSchema().GetResource(ctx)
}

func (r *resourceMonitoringDataCollection) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	clientFactory := fabmonitoring.NewClientFactoryWithClient(*pConfigData.FabricClient)
	r.client = clientFactory.NewDataCollectionClient()
	r.itemsClient = clientFactory.NewItemsClient()
}

func (r *resourceMonitoringDataCollection) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "CREATE", map[string]any{
		"action": "start",
	})

	var plan resourceMonitoringDataCollectionModel

	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Create(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if resp.Diagnostics.Append(r.setDataCollection(ctx, plan, utils.OperationCreate)...); resp.Diagnostics.HasError() {
		return
	}

	if resp.Diagnostics.Append(r.get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "CREATE", map[string]any{
		"action": "end",
	})
}

func (r *resourceMonitoringDataCollection) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "READ", map[string]any{
		"action": "start",
	})

	var state resourceMonitoringDataCollectionModel

	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := state.Timeouts.Read(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	diags = r.get(ctx, &state)
	if utils.IsErrNotFound(state.MonitoringID.ValueString(), &diags, fabcore.ErrCommon.EntityNotFound) {
		resp.State.RemoveResource(ctx)

		resp.Diagnostics.Append(diags...)

		return
	}

	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "READ", map[string]any{
		"action": "end",
	})
}

func (r *resourceMonitoringDataCollection) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "UPDATE", map[string]any{
		"action": "start",
	})

	var plan resourceMonitoringDataCollectionModel

	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Update(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if resp.Diagnostics.Append(r.setDataCollection(ctx, plan, utils.OperationUpdate)...); resp.Diagnostics.HasError() {
		return
	}

	if resp.Diagnostics.Append(r.get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "UPDATE", map[string]any{
		"action": "end",
	})
}

func (r *resourceMonitoringDataCollection) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "DELETE", map[string]any{
		"action": "start",
	})

	var state resourceMonitoringDataCollectionModel

	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := state.Timeouts.Delete(ctx, r.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	_, err := r.client.Disable(ctx, state.WorkspaceID.ValueString(), state.MonitoringID.ValueString(), nil)

	diags = utils.GetDiagsFromError(ctx, err, utils.OperationDelete, fabcore.ErrCommon.EntityNotFound)
	if diags.HasError() && !utils.IsErr(diags, fabcore.ErrCommon.EntityNotFound) {
		resp.Diagnostics.Append(diags...)

		return
	}

	tflog.Debug(ctx, "DELETE", map[string]any{
		"action": "end",
	})
}

func (r *resourceMonitoringDataCollection) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "IMPORT", map[string]any{
		"action": "start",
	})
	tflog.Trace(ctx, "IMPORT", map[string]any{
		"id": req.ID,
	})

	workspaceID, monitoringID, found := strings.Cut(req.ID, "/")
	if !found {
		resp.Diagnostics.AddError(
			common.ErrorImportIdentifierHeader,
			fmt.Sprintf(common.ErrorImportIdentifierDetails, "WorkspaceID/MonitoringID"),
		)

		return
	}

	uuidWorkspaceID, diags := customtypes.NewUUIDValueMust(workspaceID)
	resp.Diagnostics.Append(diags...)

	uuidMonitoringID, diags := customtypes.NewUUIDValueMust(monitoringID)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("workspace_id"), uuidWorkspaceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("monitoring_id"), uuidMonitoringID)...)

	tflog.Debug(ctx, "IMPORT", map[string]any{
		"action": "end",
	})
}

func (r *resourceMonitoringDataCollection) setDataCollection(ctx context.Context, model resourceMonitoringDataCollectionModel, operation utils.Operation) diag.Diagnostics {
	var err error

	if model.Enabled.ValueBool() {
		_, err = r.client.Enable(ctx, model.WorkspaceID.ValueString(), model.MonitoringID.ValueString(), nil)
	} else {
		_, err = r.client.Disable(ctx, model.WorkspaceID.ValueString(), model.MonitoringID.ValueString(), nil)
	}

	return utils.GetDiagsFromError(ctx, err, operation, nil)
}

func (r *resourceMonitoringDataCollection) get(ctx context.Context, model *resourceMonitoringDataCollectionModel) diag.Diagnostics {
	tflog.Trace(ctx, fmt.Sprintf("getting %s for Monitoring ID: %s in Workspace ID: %s", r.TypeInfo.Name, model.MonitoringID.ValueString(), model.WorkspaceID.ValueString()))

	respGet, err := r.itemsClient.GetMonitoring(ctx, model.WorkspaceID.ValueString(), model.MonitoringID.ValueString(), nil)
	if diags := utils.GetDiagsFromError(ctx, err, utils.OperationRead, fabcore.ErrCommon.EntityNotFound); diags.HasError() {
		return diags
	}

	if respGet.Properties == nil || respGet.Properties.DataCollectionState == nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic(common.ErrorReadHeader, "The Monitoring response omitted the data collection state."),
		}
	}

	model.set(*respGet.Properties.DataCollectionState)

	return nil
}
