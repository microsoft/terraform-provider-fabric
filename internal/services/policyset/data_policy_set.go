// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/microsoft/fabric-sdk-go/fabric"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
)

func NewDataSourcePolicySet(ctx context.Context) datasource.DataSource {
	propertiesSetter := func(ctx context.Context, from *fabpolicyset.Properties, to *fabricitem.DataSourceFabricItemDefinitionPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties]) diag.Diagnostics {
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

	itemGetter := func(ctx context.Context, fabricClient fabric.Client, model fabricitem.DataSourceFabricItemDefinitionPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties], fabricItem *fabricitem.FabricItemProperties[fabpolicyset.Properties]) error {
		client := fabpolicyset.NewClientFactoryWithClient(fabricClient).NewItemsClient()

		respGet, err := client.GetPolicySet(ctx, model.WorkspaceID.ValueString(), model.ID.ValueString(), nil)
		if err != nil {
			return err
		}

		fabricItem.Set(respGet.PolicySet)

		return nil
	}

	itemListGetter := func(ctx context.Context, fabricClient fabric.Client, model fabricitem.DataSourceFabricItemDefinitionPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties], errNotFound fabcore.ResponseError, fabricItem *fabricitem.FabricItemProperties[fabpolicyset.Properties]) error {
		client := fabpolicyset.NewClientFactoryWithClient(fabricClient).NewItemsClient()

		pager := client.NewListPolicySetsPager(model.WorkspaceID.ValueString(), nil)
		for pager.More() {
			page, err := pager.NextPage(ctx)
			if err != nil {
				return err
			}

			for _, entity := range page.Value {
				if *entity.DisplayName == model.DisplayName.ValueString() {
					fabricItem.Set(entity)

					return nil
				}
			}
		}

		return &errNotFound
	}

	config := fabricitem.DataSourceFabricItemDefinitionProperties[policySetPropertiesModel, fabpolicyset.Properties]{
		TypeInfo:             ItemTypeInfo,
		FabricItemType:       FabricItemType,
		IsDisplayNameUnique:  true,
		DefinitionFormats:    itemDefinitionFormats,
		PropertiesAttributes: getDataSourcePolicySetPropertiesAttributes(ctx),
		PropertiesSetter:     propertiesSetter,
		ItemGetter:           itemGetter,
		ItemListGetter:       itemListGetter,
	}

	return fabricitem.NewDataSourceFabricItemDefinitionProperties(config)
}
