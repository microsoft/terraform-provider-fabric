// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"
)

type policySetConfigurationModel struct {
	Scope supertypes.SingleNestedObjectValueOf[policySetConfigurationScopeModel] `tfsdk:"scope"`
}

// policySetConfigurationScopeModel has no ID, because the scope ID is read-only in the API.
type policySetConfigurationScopeModel struct {
	Type types.String `tfsdk:"type"`
}
