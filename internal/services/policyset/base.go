// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const FabricItemType = fabcore.ItemTypePolicySet

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Policy Set",
	Type:           "policy_set",
	Names:          "Policy Sets",
	Types:          "policy_sets",
	DocsURL:        "https://learn.microsoft.com/fabric/governance/fabric-policies-overview",
	IsPreview:      true,
	IsSPNSupported: true,
}
