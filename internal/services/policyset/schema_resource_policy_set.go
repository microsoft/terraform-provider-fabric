// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

func getResourcePolicySetPropertiesAttributes(ctx context.Context) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"scope": schema.SingleNestedAttribute{
			MarkdownDescription: "The Policy Set scope.",
			Computed:            true,
			CustomType:          supertypes.NewSingleNestedObjectTypeOf[policySetScopeModel](ctx),
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					MarkdownDescription: "The scope ID.",
					Computed:            true,
					CustomType:          customtypes.UUIDType{},
				},
				"type": schema.StringAttribute{
					MarkdownDescription: "The scope type. Possible values: " + utils.ConvertStringSlicesToString(fabpolicyset.PossibleScopeTypeValues(), true, true) + ".",
					Computed:            true,
				},
			},
		},
		"status": schema.StringAttribute{
			MarkdownDescription: "The Policy Set status. A Policy Set is not enforced until it is activated, and this resource does not activate it. Possible values: " + utils.ConvertStringSlicesToString(
				fabpolicyset.PossiblePolicyStatusValues(),
				true,
				true,
			) + ".",
			Computed: true,
		},
	}
}

func getResourcePolicySetConfigurationAttributes(ctx context.Context) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"scope": schema.SingleNestedAttribute{
			MarkdownDescription: "The Policy Set scope. The scope cannot be changed after creation, so changing it replaces the Policy Set.",
			Required:            true,
			CustomType:          supertypes.NewSingleNestedObjectTypeOf[policySetConfigurationScopeModel](ctx),
			Attributes: map[string]schema.Attribute{
				"type": schema.StringAttribute{
					MarkdownDescription: "The scope type. Accepted values: " + utils.ConvertStringSlicesToString(fabpolicyset.PossibleScopeTypeValues(), true, true) + ".",
					Required:            true,
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.RequiresReplace(),
					},
					Validators: []validator.String{
						stringvalidator.OneOf(utils.ConvertEnumsToStringSlices(fabpolicyset.PossibleScopeTypeValues(), true)...),
					},
				},
			},
		},
	}
}
