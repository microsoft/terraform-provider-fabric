// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	schemaD "github.com/hashicorp/terraform-plugin-framework/datasource/schema" //revive:disable-line:import-alias-naming
	schemaR "github.com/hashicorp/terraform-plugin-framework/resource/schema"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	superschema "github.com/orange-cloudavenue/terraform-plugin-framework-superschema"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

const (
	resourceNotes = "\n\nThis resource activates a Policy Set on a capacity, which starts the enforcement of its policies. Only capacity scope is supported. The caller must be an admin of the capacity and must have read permission for the Policy Set." +
		"\n\n~> Destroying this resource deactivates the Policy Set, so its policies are no longer enforced and the capacity returns to the Fabric default behavior. The Policy Set itself is not deleted."
	capacityChangedDescription = "Replaces the resource when the capacity changes. A difference only in the casing of the ID is not a change."
	dataSourceNotes            = "\n\nThis data-source returns the Policy Set that is active on a capacity, and fails if there is none. The caller must be an admin of the capacity."
)

func itemSchema() superschema.Schema {
	// The API publishes no activation request for the tenant scope.
	supportedScopeTypes := utils.RemoveSlicesByValues(
		fabpolicyset.PossibleScopeTypeValues(),
		[]fabpolicyset.ScopeType{fabpolicyset.ScopeTypeTenant},
	)

	return superschema.Schema{
		Resource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewResourceMarkdownDescription(ItemTypeInfo, false) + resourceNotes,
		},
		DataSource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewDataSourceMarkdownDescription(ItemTypeInfo, false) + dataSourceNotes,
		},
		Attributes: superschema.Attributes{
			"workspace_id": superschema.SuperStringAttribute{
				Common: &schemaR.StringAttribute{
					MarkdownDescription: "The ID of the workspace that contains the Policy Set.",
					CustomType:          customtypes.UUIDType{},
				},
				Resource: &schemaR.StringAttribute{
					Required: true,
				},
				DataSource: &schemaD.StringAttribute{
					Computed: true,
				},
			},
			"policy_set_id": superschema.SuperStringAttribute{
				Common: &schemaR.StringAttribute{
					CustomType: customtypes.UUIDType{},
				},
				Resource: &schemaR.StringAttribute{
					MarkdownDescription: "The ID of the Policy Set to activate.",
					Required:            true,
				},
				DataSource: &schemaD.StringAttribute{
					MarkdownDescription: "The ID of the active Policy Set.",
					Computed:            true,
				},
			},
			"scope_type": superschema.StringAttribute{
				Resource: &schemaR.StringAttribute{
					MarkdownDescription: "The type of the scope to activate the Policy Set on.",
					Required:            true,
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.RequiresReplace(),
					},
					Validators: []validator.String{
						stringvalidator.OneOf(utils.ConvertEnumsToStringSlices(supportedScopeTypes, true)...),
					},
				},
			},
			"capacity_id": superschema.SuperStringAttribute{
				Common: &schemaR.StringAttribute{
					CustomType: customtypes.UUIDType{},
					Required:   true,
				},
				Resource: &schemaR.StringAttribute{
					MarkdownDescription: "The ID of the capacity to activate the Policy Set on.",
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.RequiresReplaceIf(
							capacityChanged,
							capacityChangedDescription,
							capacityChangedDescription,
						),
					},
				},
				DataSource: &schemaD.StringAttribute{
					MarkdownDescription: "The ID of the capacity to get the active Policy Set for.",
				},
			},
			"allow_replace": superschema.BoolAttribute{
				Resource: &schemaR.BoolAttribute{
					MarkdownDescription: "Whether to replace a Policy Set that this resource does not manage when it is active on the capacity. " +
						"When `false`, the activation fails if there is such a Policy Set. " +
						"The Policy Set that this resource activated can be replaced by changing `policy_set_id`, as long as it still exists.",
					Optional: true,
					Computed: true,
					Default:  booldefault.StaticBool(false),
				},
			},
			"display_name": superschema.StringAttribute{
				DataSource: &schemaD.StringAttribute{
					MarkdownDescription: "The display name of the active Policy Set.",
					Computed:            true,
				},
			},
			"description": superschema.StringAttribute{
				DataSource: &schemaD.StringAttribute{
					MarkdownDescription: "The description of the active Policy Set.",
					Computed:            true,
				},
			},
			"timeouts": superschema.TimeoutAttribute{
				Resource: &superschema.ResourceTimeoutAttribute{
					Create: true,
					Read:   true,
					Update: true,
					Delete: true,
				},
				DataSource: &superschema.DatasourceTimeoutAttribute{
					Read: true,
				},
			},
		},
	}
}

// capacityChanged ignores the casing, because a replacement would stop the enforcement for no reason.
func capacityChanged(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !strings.EqualFold(req.PlanValue.ValueString(), req.StateValue.ValueString())
}
