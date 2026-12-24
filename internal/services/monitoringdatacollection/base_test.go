// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection_test

import (
	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/services/monitoringdatacollection"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

var itemTypeInfo = monitoringdatacollection.ItemTypeInfo

var (
	testResourceItemFQN, testResourceItemHeader     = testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "test")
	testDataSourceItemFQN, testDataSourceItemHeader = testhelp.TFDataSource(common.ProviderTypeName, itemTypeInfo.Type, "test")
)

func monitoringResource(workspaceID string) (resourceHCL, resourceFQN string) {
	resourceHCL = at.JoinConfigs(
		at.CompileLocalsConfig(map[string]any{
			"path": testhelp.GetFixturesDirPath("monitoring"),
		}),
		at.CompileConfig(
			at.ResourceHeader(testhelp.TypeName(common.ProviderTypeName, "monitoring"), "test"),
			map[string]any{
				"workspace_id": workspaceID,
				"display_name": testhelp.RandomName(),
				"format":       "Default",
				"definition": map[string]any{
					`"MonitoringProperties.json"`: map[string]any{
						"source": "${local.path}/MonitoringProperties.json.tmpl",
						"tokens": map[string]any{
							"CustomEndpointEnabled": "false",
						},
					},
				},
			},
		),
	)

	resourceFQN = testhelp.ResourceFQN(common.ProviderTypeName, "monitoring", "test")

	return resourceHCL, resourceFQN
}
