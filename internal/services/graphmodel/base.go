// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package graphmodel

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const (
	FabricItemType            = fabcore.ItemTypeGraphModel
	ItemDefinitionEmpty       = `{}`
	ItemDefinitionPathDocsURL = "https://learn.microsoft.com/rest/api/fabric/articles/item-management/definitions/graph-model-definition"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Graph Model",
	Type:           "graph_model",
	Names:          "Graph Models",
	Types:          "graph_models",
	DocsURL:        "https://learn.microsoft.com/fabric/graph/overview",
	IsPreview:      true,
	IsSPNSupported: true,
}

var itemDefinitionFormats = []fabricitem.DefinitionFormat{ //nolint:gochecknoglobals
	{
		Type:  fabricitem.DefinitionFormatDefault,
		API:   "",
		Paths: []string{"dataSources.json", "graphDefinition.json", "graphType.json", "stylingConfiguration.json"},
	},
}
