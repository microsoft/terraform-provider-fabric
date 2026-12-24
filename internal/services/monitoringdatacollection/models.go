// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection

import (
	timeoutsd "github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	timeoutsr "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

/*
BASE MODEL
*/

type baseMonitoringDataCollectionModel struct {
	WorkspaceID  customtypes.UUID `tfsdk:"workspace_id"`
	MonitoringID customtypes.UUID `tfsdk:"monitoring_id"`
	Enabled      types.Bool       `tfsdk:"enabled"`
}

func (to *baseMonitoringDataCollectionModel) set(from fabmonitoring.DataCollectionState) {
	to.Enabled = types.BoolValue(from == fabmonitoring.DataCollectionStateEnabled)
}

/*
DATA SOURCE MODEL
*/

type dataSourceMonitoringDataCollectionModel struct {
	baseMonitoringDataCollectionModel

	Timeouts timeoutsd.Value `tfsdk:"timeouts"`
}

/*
RESOURCE MODEL
*/

type resourceMonitoringDataCollectionModel struct {
	baseMonitoringDataCollectionModel

	Timeouts timeoutsr.Value `tfsdk:"timeouts"`
}
