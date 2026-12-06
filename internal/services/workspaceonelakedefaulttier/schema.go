// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakedefaulttier

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	schemaD "github.com/hashicorp/terraform-plugin-framework/datasource/schema" //revive:disable-line:import-alias-naming
	schemaR "github.com/hashicorp/terraform-plugin-framework/resource/schema"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	superschema "github.com/orange-cloudavenue/terraform-plugin-framework-superschema"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

func itemSchema() superschema.Schema {
	return superschema.Schema{
		Resource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewResourceMarkdownDescription(
				ItemTypeInfo,
				false,
			) + "\n\nUse the [Modify Default Tier API](https://learn.microsoft.com/rest/api/fabric/core/onelake-settings/modify-default-tier) to set the tier. The caller must have the Admin role in the workspace. OneLake lifecycle settings are not supported in My Workspace." +
				"\n\nProvision OneLake storage in the workspace before setting the tier, for example by creating a Lakehouse. If Terraform creates the Lakehouse in the same configuration, make the tier resource depend on it." +
				"\n\nDestroying this resource removes it from Terraform state but leaves the remote tier unchanged; the Fabric API does not provide a reset operation." +
				"\n\nIf a successful Fabric response omits the default tier during refresh, Terraform reports an error and keeps the resource in state. Verify that the workspace has OneLake storage and a readable default tier before retrying. To stop managing the setting when refresh cannot succeed, remove the resource from Terraform configuration and use `terraform state rm` to remove it from state without changing the tier in Fabric.",
		},
		DataSource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewDataSourceMarkdownDescription(
				ItemTypeInfo,
				false,
			) + "\n\nThis data source reads `lifecycle.defaultTier` through the [Get Settings API](https://learn.microsoft.com/rest/api/fabric/core/onelake-settings/get-settings). The caller must have the Admin role in the workspace. The `default_tier` value is null when a successful response omits lifecycle default-tier settings.",
		},
		Attributes: map[string]superschema.Attribute{
			"workspace_id": superschema.SuperStringAttribute{
				Common: &schemaR.StringAttribute{
					MarkdownDescription: "The Workspace ID.",
					CustomType:          customtypes.UUIDType{},
				},
				Resource: &schemaR.StringAttribute{
					Required: true,
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.RequiresReplace(),
					},
				},
				DataSource: &schemaD.StringAttribute{
					Required: true,
				},
			},
			"default_tier": superschema.StringAttribute{
				Resource: &schemaR.StringAttribute{
					MarkdownDescription: "The workspace's default OneLake access tier. Changing the tier moves files without an explicitly set tier and may incur transaction charges. `Cool` and `Cold` have minimum storage periods of 30 and 60 days, respectively.",
					Required:            true,
					Validators: []validator.String{
						stringvalidator.OneOf(utils.ConvertEnumsToStringSlices(fabcore.PossibleOneLakeAccessTierValues(), true)...),
					},
				},
				DataSource: &schemaD.StringAttribute{
					MarkdownDescription: "The workspace's default OneLake access tier, when lifecycle settings are available.",
					Computed:            true,
				},
			},
			"timeouts": superschema.TimeoutAttribute{
				Resource: &superschema.ResourceTimeoutAttribute{
					Create: true,
					Read:   true,
					Update: true,
				},
				DataSource: &superschema.DatasourceTimeoutAttribute{
					Read: true,
				},
			},
		},
	}
}
