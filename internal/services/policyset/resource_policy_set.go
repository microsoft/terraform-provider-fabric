// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/microsoft/fabric-sdk-go/fabric"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
)

func NewResourcePolicySet(ctx context.Context) resource.Resource {
	creationPayloadSetter := func(ctx context.Context, from policySetConfigurationModel) (*fabpolicyset.CreationPayload, diag.Diagnostics) {
		scope, diags := from.Scope.Get(ctx)
		if diags.HasError() {
			return nil, diags
		}

		creationPayload := &fabpolicyset.CreationPayload{
			Scope: &fabpolicyset.PolicyScope{
				Type: (*fabpolicyset.ScopeType)(scope.Type.ValueStringPointer()),
			},
		}

		return creationPayload, nil
	}

	propertiesSetter := func(ctx context.Context, from *fabpolicyset.Properties, to *fabricitem.ResourceFabricItemConfigDefinitionPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties, policySetConfigurationModel, fabpolicyset.CreationPayload]) diag.Diagnostics {
		properties := supertypes.NewSingleNestedObjectValueOfNull[policySetPropertiesModel](ctx)

		if from != nil {
			propertiesModel := &policySetPropertiesModel{}

			if diags := propertiesModel.set(ctx, *from); diags.HasError() {
				return diags
			}

			if diags := properties.Set(ctx, propertiesModel); diags.HasError() {
				return diags
			}
		}

		to.Properties = properties

		return nil
	}

	itemGetter := func(ctx context.Context, fabricClient fabric.Client, model fabricitem.ResourceFabricItemConfigDefinitionPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties, policySetConfigurationModel, fabpolicyset.CreationPayload], fabricItem *fabricitem.FabricItemProperties[fabpolicyset.Properties]) error {
		client := fabpolicyset.NewClientFactoryWithClient(fabricClient).NewItemsClient()

		respGet, err := client.GetPolicySet(ctx, model.WorkspaceID.ValueString(), model.ID.ValueString(), nil)
		if err != nil {
			return err
		}

		fabricItem.Set(respGet.PolicySet)

		return nil
	}

	config := fabricitem.ResourceFabricItemConfigDefinitionProperties[policySetPropertiesModel, fabpolicyset.Properties, policySetConfigurationModel, fabpolicyset.CreationPayload]{
		TypeInfo:              ItemTypeInfo,
		FabricItemType:        FabricItemType,
		NameRenameAllowed:     true,
		DisplayNameMaxLength:  123,
		DescriptionMaxLength:  256,
		DefinitionPathDocsURL: ItemDefinitionPathDocsURL,
		DefinitionFormats:     itemDefinitionFormats,
		DefinitionPathKeysValidator: []validator.Map{
			mapvalidator.SizeAtLeast(1),
			mapvalidator.SizeAtMost(1),
			mapvalidator.KeysAre(fabricitem.DefinitionPathKeysValidator(itemDefinitionFormats)...),
		},
		DefinitionRequired:         false,
		DefinitionEmpty:            "",
		ConfigRequired:             false,
		ConfigOrDefinitionRequired: true,
		ConfigAttributes:           getResourcePolicySetConfigurationAttributes(ctx),
		CreationPayloadSetter:      creationPayloadSetter,
		PropertiesAttributes:       getResourcePolicySetPropertiesAttributes(ctx),
		PropertiesSetter:           propertiesSetter,
		ItemGetter:                 itemGetter,
	}

	return fabricitem.NewResourceFabricItemConfigDefinitionProperties(config)
}
