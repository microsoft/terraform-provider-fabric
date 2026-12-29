// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package eventschemaset

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const (
	FabricItemType = fabcore.ItemTypeEventSchemaSet

	ItemDefinitionEmpty       = `{"eventTypes":[],"schemas":[]}`
	ItemDefinitionPathDocsURL = "https://learn.microsoft.com/rest/api/fabric/articles/item-management/definitions/eventschemaset-definition"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Event Schema Set",
	Type:           "event_schema_set",
	Names:          "Event Schema Sets",
	Types:          "event_schema_sets",
	DocsURL:        "https://learn.microsoft.com/rest/api/fabric/eventschemaset/items/create-event-schema-set",
	IsPreview:      true,
	IsSPNSupported: false,
}

var itemDefinitionFormats = []fabricitem.DefinitionFormat{ //nolint:gochecknoglobals
	{
		Type:  fabricitem.DefinitionFormatDefault,
		API:   "",
		Paths: []string{"EventSchemaSetDefinition.json"},
	},
}
