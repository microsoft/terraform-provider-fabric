// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package semanticmodelconnectionbinding

import (
	"maps"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	schemaD "github.com/hashicorp/terraform-plugin-framework/datasource/schema" //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/path"
	schemaR "github.com/hashicorp/terraform-plugin-framework/resource/schema" //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabsemanticmodel "github.com/microsoft/fabric-sdk-go/fabric/semanticmodel"
	superschema "github.com/orange-cloudavenue/terraform-plugin-framework-superschema"
	superstringvalidator "github.com/orange-cloudavenue/terraform-plugin-framework-validators/stringvalidator"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

func itemSchema(isList bool) superschema.Schema { //revive:disable-line:flag-parameter
	attributes := superschema.Attributes{
		"workspace_id": superschema.SuperStringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The workspace ID that contains the semantic model.",
				CustomType:          customtypes.UUIDType{},
			},
			Resource: &schemaR.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			DataSource: &schemaD.StringAttribute{Required: true},
		},
		"semantic_model_id": superschema.SuperStringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The semantic model ID.",
				CustomType:          customtypes.UUIDType{},
			},
			Resource: &schemaR.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			DataSource: &schemaD.StringAttribute{Required: true},
		},
		"timeouts": superschema.TimeoutAttribute{
			Resource: &superschema.ResourceTimeoutAttribute{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			},
			DataSource: &superschema.DatasourceTimeoutAttribute{Read: true},
		},
	}

	if isList {
		attributes["values"] = superschema.SuperSetNestedAttributeOf[connectionBindingPropertiesModel]{
			DataSource: &schemaD.SetNestedAttribute{
				MarkdownDescription: "The set of connection bindings for the semantic model.",
				Computed:            true,
			},
			Attributes: bindingAttributes(true),
		}
	} else {
		maps.Copy(attributes, bindingAttributes(false))
	}

	return superschema.Schema{
		Resource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewResourceMarkdownDescription(ItemTypeInfo, false),
		},
		DataSource: superschema.SchemaDetails{
			MarkdownDescription: fabricitem.NewDataSourceMarkdownDescription(ItemTypeInfo, isList),
		},
		Attributes: attributes,
	}
}

func bindingAttributes(isList bool) superschema.Attributes { //revive:disable-line:flag-parameter
	possibleConnectivityTypeValues := utils.RemoveSlicesByValues(
		fabsemanticmodel.PossibleConnectivityTypeValues(),
		[]fabsemanticmodel.ConnectivityType{fabsemanticmodel.ConnectivityTypeNone},
	)
	connectionIDRequiredConnectivityTypeValues := utils.RemoveSlicesByValues(
		possibleConnectivityTypeValues,
		[]fabsemanticmodel.ConnectivityType{fabsemanticmodel.ConnectivityTypeAutomatic},
	)

	requiredConnectionTypes := make([]attr.Value, len(connectionIDRequiredConnectivityTypeValues))
	for i, connectivityType := range connectionIDRequiredConnectivityTypeValues {
		requiredConnectionTypes[i] = types.StringValue(string(connectivityType))
	}

	return superschema.Attributes{
		"id": superschema.StringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "A stable identifier for the binding, derived from the workspace ID, semantic model ID, and connection details.",
			},
			Resource: &schemaR.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			DataSource: &schemaD.StringAttribute{Computed: true},
		},
		"connection_id": superschema.SuperStringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The ID of the bound Fabric connection.",
				CustomType:          customtypes.UUIDType{},
			},
			Resource: &schemaR.StringAttribute{
				MarkdownDescription: "Omit this ID when `connectivity_type` is `Automatic`.",
				Optional:            true,
				Validators: []validator.String{
					superstringvalidator.RequireIfAttributeIsOneOf(
						path.MatchRoot("connectivity_type"),
						requiredConnectionTypes,
					),
					superstringvalidator.NullIfAttributeIsOneOf(
						path.MatchRoot("connectivity_type"),
						[]attr.Value{types.StringValue(string(fabsemanticmodel.ConnectivityTypeAutomatic))},
					),
				},
			},
			DataSource: &schemaD.StringAttribute{
				MarkdownDescription: "Null when `connectivity_type` is `Automatic` or `None` (unbound).",
				Computed:            true,
			},
		},
		"connectivity_type": superschema.StringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The connectivity type of the binding.",
			},
			Resource: &schemaR.StringAttribute{
				MarkdownDescription: "`None` cannot be configured; it is used to unbind the connection when the resource is deleted.",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(utils.ConvertEnumsToStringSlices(possibleConnectivityTypeValues, true)...),
				},
			},
			DataSource: &schemaD.StringAttribute{
				MarkdownDescription: "`None` means the data-source reference is unbound.",
				Computed:            true,
			},
		},
		"connection_details": superschema.SuperSingleNestedAttributeOf[connectionDetailsModel]{
			Common: &schemaR.SingleNestedAttribute{
				MarkdownDescription: "The semantic model data-source reference for the binding. When configured, its path and type must exactly match a reference returned by the List Item Connections API.",
			},
			Resource: &schemaR.SingleNestedAttribute{Required: true},
			DataSource: &schemaD.SingleNestedAttribute{
				Required: !isList,
				Computed: isList,
			},
			Attributes: superschema.Attributes{
				"path": superschema.StringAttribute{
					Common: &schemaR.StringAttribute{
						MarkdownDescription: "The path of the semantic model data-source reference.",
					},
					Resource: &schemaR.StringAttribute{
						Required: true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
					},
					DataSource: &schemaD.StringAttribute{
						Required: !isList,
						Computed: isList,
					},
				},
				"type": superschema.StringAttribute{
					Common: &schemaR.StringAttribute{
						MarkdownDescription: "The type of the semantic model data-source reference.",
					},
					Resource: &schemaR.StringAttribute{
						Required: true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
					},
					DataSource: &schemaD.StringAttribute{
						Required: !isList,
						Computed: isList,
					},
				},
			},
		},
		"display_name": superschema.StringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The display name of the bound Fabric connection.",
			},
			Resource:   &schemaR.StringAttribute{Computed: true},
			DataSource: &schemaD.StringAttribute{Computed: true},
		},
		"gateway_id": superschema.SuperStringAttribute{
			Common: &schemaR.StringAttribute{
				MarkdownDescription: "The ID of the gateway used by the bound connection.",
				CustomType:          customtypes.UUIDType{},
			},
			Resource:   &schemaR.StringAttribute{Computed: true},
			DataSource: &schemaD.StringAttribute{Computed: true},
		},
	}
}
