// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection_test

import (
	"regexp"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

func TestUnit_MonitoringDataCollectionDataSource(t *testing.T) {
	enabledEntity := fakes.NewRandomMonitoring()
	enabledEntity.Properties = &fabmonitoring.Properties{DataCollectionState: new(fabmonitoring.DataCollectionStateEnabled)}
	disabledEntity := fakes.NewRandomMonitoring()
	noStateEntity := fakes.NewRandomMonitoring()
	noStateEntity.Properties = nil
	serverFactory, _ := newFakeMonitoringServer(enabledEntity, disabledEntity, noStateEntity)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, serverFactory, nil, []resource.TestStep{
		// error - no attributes
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{},
			),
			ExpectError: regexp.MustCompile(`Missing required argument`),
		},
		// error - workspace_id - invalid UUID
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  "invalid uuid",
					"monitoring_id": testhelp.RandomUUID(),
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - monitoring_id - invalid UUID
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RandomUUID(),
					"monitoring_id": "invalid uuid",
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - unexpected attribute
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":    testhelp.RandomUUID(),
					"monitoring_id":   testhelp.RandomUUID(),
					"unexpected_attr": "test",
				},
			),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// read - enabled
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  *enabledEntity.WorkspaceID,
					"monitoring_id": *enabledEntity.ID,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "workspace_id", enabledEntity.WorkspaceID),
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "monitoring_id", enabledEntity.ID),
				resource.TestCheckResourceAttr(testDataSourceItemFQN, "enabled", "true"),
			),
		},
		// read - disabled
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  *disabledEntity.WorkspaceID,
					"monitoring_id": *disabledEntity.ID,
				},
			),
			Check: resource.TestCheckResourceAttr(testDataSourceItemFQN, "enabled", "false"),
		},
		// error - the response omits the data collection state
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  *noStateEntity.WorkspaceID,
					"monitoring_id": *noStateEntity.ID,
				},
			),
			ExpectError: regexp.MustCompile(`omitted the data collection state`),
		},
		// read - not found
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RandomUUID(),
					"monitoring_id": testhelp.RandomUUID(),
				},
			),
			ExpectError: regexp.MustCompile(common.ErrorReadHeader),
		},
	}))
}

func TestAcc_MonitoringDataCollectionDataSource(t *testing.T) {
	workspace := testhelp.WellKnown()["WorkspaceDS"].(map[string]any)
	workspaceID := workspace["id"].(string)

	entity := testhelp.WellKnown()["Monitoring"].(map[string]any)
	entityID := entity["id"].(string)

	resource.ParallelTest(t, testhelp.NewTestAccCase(t, nil, nil, []resource.TestStep{
		// read
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  workspaceID,
					"monitoring_id": entityID,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testDataSourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testDataSourceItemFQN, "monitoring_id", entityID),
				resource.TestCheckResourceAttrSet(testDataSourceItemFQN, "enabled"),
			),
		},
		// read - not found
		{
			Config: at.CompileConfig(
				testDataSourceItemHeader,
				map[string]any{
					"workspace_id":  workspaceID,
					"monitoring_id": testhelp.RandomUUID(),
				},
			),
			ExpectError: regexp.MustCompile(common.ErrorReadHeader),
		},
	}))
}
