// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package anomalydetector

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

const (
	FabricItemType = fabcore.ItemTypeAnomalyDetector

	ItemDefinitionEmpty       = `{}`
	ItemDefinitionPathDocsURL = "https://learn.microsoft.com/rest/api/fabric/articles/item-management/definitions/anomalydetector-definition"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:               "Anomaly Detector",
	Type:               "anomaly_detector",
	Names:              "Anomaly Detectors",
	Types:              "anomaly_detectors",
	DocsURL:            "https://learn.microsoft.com/fabric/real-time-intelligence/anomaly-detection",
	IsPreview:          true,
	IsSPNSupported:     false,
	DeprecationMessage: "Microsoft Fabric Anomaly Detection is deprecated (December 2026) and will be retired in January 2027. Creating detectors and reading or updating definitions are no longer supported. Remove it from your configuration before it is removed in a future major version of the provider.",
}

var itemDefinitionFormats = []fabricitem.DefinitionFormat{ //nolint:gochecknoglobals
	{
		Type:  fabricitem.DefinitionFormatDefault,
		API:   "",
		Paths: []string{"Configurations.json"},
	},
}
