// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection_test

import (
	"errors"
	"regexp"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

func TestUnit_MonitoringDataCollectionResource_Attributes(t *testing.T) {
	serverFactory, _ := newFakeMonitoringServer()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		// error - no attributes
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{},
			),
			ExpectError: regexp.MustCompile(`Missing required argument`),
		},
		// error - workspace_id - invalid UUID
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  "invalid uuid",
					"monitoring_id": testhelp.RandomUUID(),
					"enabled":       true,
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - monitoring_id - invalid UUID
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RandomUUID(),
					"monitoring_id": "invalid uuid",
					"enabled":       true,
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - unexpected attribute
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":    testhelp.RandomUUID(),
					"monitoring_id":   testhelp.RandomUUID(),
					"enabled":         true,
					"unexpected_attr": "test",
				},
			),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// error - missing enabled
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RandomUUID(),
					"monitoring_id": testhelp.RandomUUID(),
				},
			),
			ExpectError: regexp.MustCompile(`The argument "enabled" is required, but no definition was found.`),
		},
	}))
}

func TestUnit_MonitoringDataCollectionResource_CRUD(t *testing.T) {
	entity := fakes.NewRandomMonitoring()
	serverFactory, state := newFakeMonitoringServer(entity)

	config := func(enabled bool) string {
		return at.CompileConfig(
			testResourceItemHeader,
			map[string]any{
				"workspace_id":  *entity.WorkspaceID,
				"monitoring_id": *entity.ID,
				"enabled":       enabled,
			},
		)
	}

	testCase := testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config:       config(true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "workspace_id", entity.WorkspaceID),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "monitoring_id", entity.ID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "true"),
			),
		},
		// Import
		{
			ResourceName:                         testResourceItemFQN,
			ImportState:                          true,
			ImportStateId:                        *entity.WorkspaceID + "/" + *entity.ID,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "monitoring_id",
		},
		// Update and Read
		{
			ResourceName: testResourceItemFQN,
			Config:       config(false),
			Check:        resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "false"),
		},
		// Drift - collection enabled outside of Terraform is disabled again
		{
			ResourceName: testResourceItemFQN,
			PreConfig: func() {
				state.set(*entity.ID, fabmonitoring.DataCollectionStateEnabled)
			},
			Config: config(false),
			Check:  resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "false"),
		},
		// Leave collection enabled so that destroy has something to disable
		{
			ResourceName: testResourceItemFQN,
			Config:       config(true),
			Check:        resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "true"),
		},
	})

	testCase.CheckDestroy = func(_ *terraform.State) error {
		item, ok := state.items[*entity.ID]
		if !ok {
			return errors.New("expected destroy to keep the Monitoring item")
		}

		if *item.Properties.DataCollectionState != fabmonitoring.DataCollectionStateDisabled {
			return errors.New("expected destroy to disable data collection")
		}

		return nil
	}

	resource.ParallelTest(t, testCase)
}

func TestUnit_MonitoringDataCollectionResource_ImportState(t *testing.T) {
	entity := fakes.NewRandomMonitoring()
	serverFactory, _ := newFakeMonitoringServer(entity)

	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":  *entity.WorkspaceID,
			"monitoring_id": *entity.ID,
			"enabled":       false,
		},
	)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportStateId: "not-valid",
			ImportState:   true,
			ExpectError:   regexp.MustCompile("WorkspaceID/MonitoringID"),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportStateId: "test/" + *entity.ID,
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportStateId: *entity.WorkspaceID + "/test",
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
	}))
}

func TestUnit_MonitoringDataCollectionResource_CreateError(t *testing.T) {
	serverFactory, _ := newFakeMonitoringServer()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		// error - the Monitoring item does not exist
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RandomUUID(),
					"monitoring_id": testhelp.RandomUUID(),
					"enabled":       true,
				},
			),
			ExpectError: regexp.MustCompile(common.ErrorCreateHeader),
		},
	}))
}

func TestUnit_MonitoringDataCollectionResource_SingleActiveItemPerWorkspace(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	first := fakes.NewRandomMonitoringWithWorkspace(workspaceID)
	second := fakes.NewRandomMonitoringWithWorkspace(workspaceID)
	serverFactory, _ := newFakeMonitoringServer(first, second)

	secondFQN, secondHeader := testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "second")

	// The second resource references the first one, so Terraform always updates the first one before the second one.
	config := func(firstEnabled, secondEnabled bool) string {
		return at.JoinConfigs(
			at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  workspaceID,
					"monitoring_id": *first.ID,
					"enabled":       firstEnabled,
				},
			),
			at.CompileConfig(
				secondHeader,
				map[string]any{
					"workspace_id":  testhelp.RefByFQN(testResourceItemFQN, "workspace_id"),
					"monitoring_id": *second.ID,
					"enabled":       secondEnabled,
				},
			),
		)
	}

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, serverFactory, nil, []resource.TestStep{
		{
			Config: config(true, false),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "true"),
				resource.TestCheckResourceAttr(secondFQN, "enabled", "false"),
			),
		},
		// error - the first item is still collecting data
		{
			Config:      config(true, true),
			ExpectError: regexp.MustCompile(errAlreadyEnabledInWorkspace),
		},
		// Move data collection from the first item to the second one in a single apply
		{
			Config: config(false, true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "false"),
				resource.TestCheckResourceAttr(secondFQN, "enabled", "true"),
			),
		},
	}))
}

func TestUnit_MonitoringDataCollectionResource_ReadNotFound(t *testing.T) {
	entity := fakes.NewRandomMonitoring()
	serverFactory, state := newFakeMonitoringServer(entity)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  *entity.WorkspaceID,
					"monitoring_id": *entity.ID,
					"enabled":       true,
				},
			),
		},
		{
			ResourceName: testResourceItemFQN,
			PreConfig: func() {
				delete(state.items, *entity.ID)
			},
			RefreshState:       true,
			ExpectNonEmptyPlan: true,
			Check: func(state *terraform.State) error {
				if _, exists := state.RootModule().Resources[testResourceItemFQN]; exists {
					return errors.New("expected a deleted Monitoring item to remove the resource from state")
				}

				return nil
			},
		},
	}))
}

func TestUnit_MonitoringDataCollectionResource_DestroyMissingItem(t *testing.T) {
	entity := fakes.NewRandomMonitoring()
	serverFactory, state := newFakeMonitoringServer(entity)

	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":  *entity.WorkspaceID,
			"monitoring_id": *entity.ID,
			"enabled":       true,
		},
	)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, serverFactory, nil, []resource.TestStep{
		{
			Config: config,
		},
		{
			// Keep refresh working and simulate the item disappearing when Delete calls Disable.
			PreConfig: func() { state.removeItemOnDisable = true },
			Config:    config,
			Destroy:   true,
		},
	}))
}

func TestAcc_MonitoringDataCollectionResource_CRUD(t *testing.T) {
	capacity := testhelp.WellKnown()["Capacity"].(map[string]any)

	// Only one Monitoring item per workspace can collect data, so the test must not share its workspace.
	workspaceResourceHCL, workspaceResourceFQN := testhelp.TestAccWorkspaceResource(t, capacity["id"].(string))
	monitoringResourceHCL, monitoringResourceFQN := monitoringResource(testhelp.RefByFQN(workspaceResourceFQN, "id"))

	config := func(enabled bool) string {
		return at.JoinConfigs(
			workspaceResourceHCL,
			monitoringResourceHCL,
			at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":  testhelp.RefByFQN(workspaceResourceFQN, "id"),
					"monitoring_id": testhelp.RefByFQN(monitoringResourceFQN, "id"),
					"enabled":       enabled,
				},
			),
		)
	}

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config:       config(true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(testResourceItemFQN, "workspace_id", workspaceResourceFQN, "id"),
				resource.TestCheckResourceAttrPair(testResourceItemFQN, "monitoring_id", monitoringResourceFQN, "id"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "true"),
			),
		},
		// Import
		{
			ResourceName:                         testResourceItemFQN,
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "monitoring_id",
			ImportStateIdFunc: func(state *terraform.State) (string, error) {
				monitoring := state.RootModule().Resources[monitoringResourceFQN]
				if monitoring == nil || monitoring.Primary == nil {
					return "", errors.New("expected the Monitoring item in state")
				}

				return monitoring.Primary.Attributes["workspace_id"] + "/" + monitoring.Primary.ID, nil
			},
		},
		// Update and Read
		{
			ResourceName: testResourceItemFQN,
			Config:       config(false),
			Check:        resource.TestCheckResourceAttr(testResourceItemFQN, "enabled", "false"),
		},
	}))
}
