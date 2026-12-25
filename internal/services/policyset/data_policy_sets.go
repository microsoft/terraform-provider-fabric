// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/microsoft/fabric-sdk-go/fabric"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
)

func NewDataSourcePolicySets(ctx context.Context) datasource.DataSource {
	propertiesSetter := func(ctx context.Context, from *fabpolicyset.Properties, to *fabricitem.FabricItemPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties]) diag.Diagnostics {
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

	itemListGetter := func(ctx context.Context, fabricClient fabric.Client, model fabricitem.DataSourceFabricItemsPropertiesModel[policySetPropertiesModel, fabpolicyset.Properties], fabricItems *[]fabricitem.FabricItemProperties[fabpolicyset.Properties]) error {
		client := fabpolicyset.NewClientFactoryWithClient(fabricClient).NewItemsClient()

		fabItems := make([]fabricitem.FabricItemProperties[fabpolicyset.Properties], 0)

		respList, err := client.ListPolicySets(ctx, model.WorkspaceID.ValueString(), nil)
		if err != nil {
			return err
		}

		for _, entity := range respList {
			var fabricItem fabricitem.FabricItemProperties[fabpolicyset.Properties]

			fabricItem.Set(entity)

			fabItems = append(fabItems, fabricItem)
		}

		*fabricItems = fabItems

		return nil
	}

	config := fabricitem.DataSourceFabricItemsProperties[policySetPropertiesModel, fabpolicyset.Properties]{
		TypeInfo:             ItemTypeInfo,
		FabricItemType:       FabricItemType,
		PropertiesAttributes: getDataSourcePolicySetPropertiesAttributes(ctx),
		PropertiesSetter:     propertiesSetter,
		ItemListGetter:       itemListGetter,
	}

	return fabricitem.NewDataSourceFabricItemsProperties(config)
}
