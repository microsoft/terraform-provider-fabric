// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const (
	FabricItemType            = fabcore.ItemTypePolicySet
	ItemDefinitionPathDocsURL = "https://learn.microsoft.com/rest/api/fabric/articles/item-management/definitions/policyset-definition"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Policy Set",
	Type:           "policy_set",
	Names:          "Policy Sets",
	Types:          "policy_sets",
	DocsURL:        "https://learn.microsoft.com/fabric/governance/fabric-policies-overview",
	IsPreview:      true,
	IsSPNSupported: true,
}

// The API requires an explicit definition format, and fabricitem never sends one for DefinitionFormatDefault.
var itemDefinitionFormats = []fabricitem.DefinitionFormat{ //nolint:gochecknoglobals
	{
		Type:  "Beta",
		API:   "Beta",
		Paths: []string{"policySet.json"},
	},
}
