// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
)

var _ datasource.DataSourceWithConfigure = (*dataSourcePolicySetActivation)(nil)

type dataSourcePolicySetActivation struct {
	pConfigData *pconfig.ProviderData
	client      *fabpolicyset.ActivationClient
	TypeInfo    tftypeinfo.TFTypeInfo
}

func NewDataSourcePolicySetActivation() datasource.DataSource {
	return &dataSourcePolicySetActivation{
		TypeInfo: ItemTypeInfo,
	}
}

func (d *dataSourcePolicySetActivation) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = d.TypeInfo.FullTypeName(false)
}

func (d *dataSourcePolicySetActivation) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = itemSchema().GetDataSource(ctx)
}

func (d *dataSourcePolicySetActivation) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	pConfigData, ok := req.ProviderData.(*pconfig.ProviderData)
	if !ok {
		resp.Diagnostics.AddError(
			common.ErrorDataSourceConfigType,
			fmt.Sprintf(common.ErrorFabricClientType, req.ProviderData),
		)

		return
	}

	d.pConfigData = pConfigData

	if resp.Diagnostics.Append(fabricitem.IsPreviewMode(d.TypeInfo.Name, d.TypeInfo.IsPreview, d.pConfigData.Preview)...); resp.Diagnostics.HasError() {
		return
	}

	d.client = fabpolicyset.NewClientFactoryWithClient(*pConfigData.FabricClient).NewActivationClient()
}

func (d *dataSourcePolicySetActivation) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "READ", map[string]any{"action": "start"})

	var data dataSourcePolicySetActivationModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := data.Timeouts.Read(ctx, d.pConfigData.Timeout)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	active, diags := getActivePolicySet(ctx, d.client, data.CapacityID.ValueString(), utils.OperationRead)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	if active == nil {
		resp.Diagnostics.AddError(
			"Active Policy Set not found",
			fmt.Sprintf("No Policy Set is active on capacity %s.", data.CapacityID.ValueString()),
		)

		return
	}

	data.set(*active)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

	tflog.Debug(ctx, "READ", map[string]any{"action": "end"})
}
