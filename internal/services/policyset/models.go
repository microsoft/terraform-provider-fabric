// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

type policySetConfigurationModel struct {
	Scope supertypes.SingleNestedObjectValueOf[policySetConfigurationScopeModel] `tfsdk:"scope"`
}

// policySetConfigurationScopeModel has no ID, because the scope ID is read-only in the API.
type policySetConfigurationScopeModel struct {
	Type types.String `tfsdk:"type"`
}

type policySetPropertiesModel struct {
	Scope  supertypes.SingleNestedObjectValueOf[policySetScopeModel] `tfsdk:"scope"`
	Status types.String                                              `tfsdk:"status"`
}

func (to *policySetPropertiesModel) set(ctx context.Context, from fabpolicyset.Properties) diag.Diagnostics {
	to.Status = types.StringPointerValue((*string)(from.Status))

	scope := supertypes.NewSingleNestedObjectValueOfNull[policySetScopeModel](ctx)

	if from.Scope != nil {
		scopeModel := &policySetScopeModel{}
		scopeModel.set(*from.Scope)

		if diags := scope.Set(ctx, scopeModel); diags.HasError() {
			return diags
		}
	}

	to.Scope = scope

	return nil
}

type policySetScopeModel struct {
	ID   customtypes.UUID `tfsdk:"id"`
	Type types.String     `tfsdk:"type"`
}

func (to *policySetScopeModel) set(from fabpolicyset.PolicyScope) {
	to.ID = customtypes.NewUUIDPointerValue(from.ID)
	to.Type = types.StringPointerValue((*string)(from.Type))
}
