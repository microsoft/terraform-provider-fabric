// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoring

import (
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/pkg/utils"
)

func getDataSourceMonitoringPropertiesAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"data_collection_state": schema.StringAttribute{
			MarkdownDescription: "The data collection state of the Monitoring item. Possible values: " + utils.ConvertStringSlicesToString(
				fabmonitoring.PossibleDataCollectionStateValues(),
				true,
				true,
			) + ".",
			Computed: true,
		},
	}
}
