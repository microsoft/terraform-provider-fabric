// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package graphqueryset

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const (
	FabricItemType = fabcore.ItemTypeGraphQuerySet
	// ItemDefinitionEmpty is the minimal exportedDefinition.json wrapper (empty Graph Query Set content).
	// A bare `{}` is accepted by the service but ignored (existing content is kept), so the wrapper is required to reset the definition.
	ItemDefinitionEmpty       = `{"dependencies":[],"indirectDependencies":[],"ArtifactContents":[{"ContentType":1,"Value":"{}","ContentId":null}],"ConfigurationCategories":[]}`
	ItemDefinitionPathDocsURL = "https://learn.microsoft.com/rest/api/fabric/articles/item-management/definitions/graph-queryset-definition"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Graph Query Set",
	Type:           "graph_query_set",
	Names:          "Graph Query Sets",
	Types:          "graph_query_sets",
	DocsURL:        "https://learn.microsoft.com/fabric/graph/overview",
	IsPreview:      false,
	IsSPNSupported: true,
}

var itemDefinitionFormats = []fabricitem.DefinitionFormat{ //nolint:gochecknoglobals
	{
		Type:  fabricitem.DefinitionFormatDefault,
		API:   "",
		Paths: []string{"exportedDefinition.json"},
	},
}
