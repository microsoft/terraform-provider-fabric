// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoring

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"
)

type monitoringPropertiesModel struct {
	DataCollectionState types.String `tfsdk:"data_collection_state"`
}

func (to *monitoringPropertiesModel) set(from fabmonitoring.Properties) {
	to.DataCollectionState = types.StringPointerValue((*string)(from.DataCollectionState))
}
