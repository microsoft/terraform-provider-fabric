// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset_test

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testResourceItemFQN, testResourceItemHeader = testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "test")

func testHelperConfiguration(scopeType string) map[string]any {
	return map[string]any{
		"scope": map[string]any{
			"type": scopeType,
		},
	}
}

func testHelperConfig(attributes map[string]any) string {
	return at.CompileConfig(testResourceItemHeader, attributes)
}

// testHelperConfigIgnoreConfiguration returns the config with the documented remedy for imported policy sets.
func testHelperConfigIgnoreConfiguration(attributes map[string]any) string {
	config := strings.TrimSuffix(strings.TrimSpace(testHelperConfig(attributes)), "}")

	return config + "  lifecycle {\n    ignore_changes = [configuration]\n  }\n}\n"
}

func testHelperImportStateID(state *terraform.State) (string, error) {
	item, ok := state.RootModule().Resources[testResourceItemFQN]
	if !ok {
		return "", errors.New(testResourceItemFQN + ": not found in the state")
	}

	return item.Primary.Attributes["workspace_id"] + "/" + item.Primary.ID, nil
}

func testHelperExpectAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(testResourceItemFQN, action),
		},
	}
}

func TestUnit_PolicySetResource_Attributes(t *testing.T) {
	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - no attributes
		{
			ResourceName: testResourceItemFQN,
			Config:       testHelperConfig(map[string]any{}),
			ExpectError:  regexp.MustCompile(`Missing required argument`),
		},
		// error - workspace_id - invalid UUID
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  "invalid uuid",
				"display_name":  "test",
				"configuration": testHelperConfiguration("Capacity"),
			}),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - unexpected attribute
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":    "00000000-0000-0000-0000-000000000000",
				"display_name":    "test",
				"unexpected_attr": "test",
				"configuration":   testHelperConfiguration("Capacity"),
			}),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// error - no required attributes (workspace_id)
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"display_name":  "test",
				"configuration": testHelperConfiguration("Capacity"),
			}),
			ExpectError: regexp.MustCompile(`The argument "workspace_id" is required, but no definition was found.`),
		},
		// error - no required attributes (display_name)
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  "00000000-0000-0000-0000-000000000000",
				"configuration": testHelperConfiguration("Capacity"),
			}),
			ExpectError: regexp.MustCompile(`The argument "display_name" is required, but no definition was found.`),
		},
		// error - no required attributes (configuration)
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
			}),
			ExpectError: regexp.MustCompile(`The argument "configuration" is required, but no definition was found.`),
		},
		// error - configuration - missing scope
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  "00000000-0000-0000-0000-000000000000",
				"display_name":  "test",
				"configuration": map[string]any{},
			}),
			ExpectError: regexp.MustCompile(`Inappropriate value for attribute "configuration".`),
		},
		// error - configuration.scope.type - invalid value
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  "00000000-0000-0000-0000-000000000000",
				"display_name":  "test",
				"configuration": testHelperConfiguration("Workspace"),
			}),
			ExpectError: regexp.MustCompile(`Attribute configuration.scope.type value must be one of`),
		},
	}))
}

func TestUnit_PolicySetResource_ImportState(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	entity := fakes.NewRandomPolicySetWithWorkspace(workspaceID)

	fakes.FakeServer.Upsert(fakes.NewRandomPolicySetWithWorkspace(workspaceID))
	fakes.FakeServer.Upsert(entity)
	fakes.FakeServer.Upsert(fakes.NewRandomPolicySetWithWorkspace(workspaceID))

	testCase := testHelperConfig(map[string]any{
		"workspace_id":  *entity.WorkspaceID,
		"display_name":  *entity.DisplayName,
		"configuration": testHelperConfiguration("Capacity"),
	})

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName:  testResourceItemFQN,
			Config:        testCase,
			ImportStateId: "not-valid",
			ImportState:   true,
			ExpectError:   regexp.MustCompile(fmt.Sprintf(common.ErrorImportIdentifierDetails, fmt.Sprintf("WorkspaceID/%sID", string(fabricItemType)))),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        testCase,
			ImportStateId: "test/id",
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        testCase,
			ImportStateId: fmt.Sprintf("%s/%s", "test", *entity.ID),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        testCase,
			ImportStateId: fmt.Sprintf("%s/%s", *entity.WorkspaceID, "test"),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// Import state testing
		{
			ResourceName:       testResourceItemFQN,
			Config:             testCase,
			ImportStateId:      fmt.Sprintf("%s/%s", *entity.WorkspaceID, *entity.ID),
			ImportState:        true,
			ImportStatePersist: true,
			ImportStateCheck: func(is []*terraform.InstanceState) error {
				if len(is) != 1 {
					return errors.New("expected one instance state")
				}

				if is[0].ID != *entity.ID {
					return errors.New(testResourceItemFQN + ": unexpected ID")
				}

				if is[0].Attributes["properties.scope.type"] != string(*entity.Properties.Scope.Type) {
					return errors.New(testResourceItemFQN + ": unexpected scope type")
				}

				return nil
			},
		},
	}))
}

// TestUnit_PolicySetResource_ImportState_Configuration checks the documented plans for an imported policy set.
// The imported state has no configuration, so setting it replaces the policy set unless its changes are ignored.
func TestUnit_PolicySetResource_ImportState_Configuration(t *testing.T) {
	entity := fakes.NewRandomItem(fabricItemType)
	importStateID := fmt.Sprintf("%s/%s", *entity.WorkspaceID, *entity.ID)
	attributes := map[string]any{
		"workspace_id":  *entity.WorkspaceID,
		"display_name":  *entity.DisplayName,
		"description":   *entity.Description,
		"folder_id":     *entity.FolderID,
		"configuration": testHelperConfiguration("Capacity"),
	}
	attributesRenamed := testhelp.CopyMap(attributes)
	attributesRenamed["display_name"] = testhelp.RandomName()
	attributesTenant := testhelp.CopyMap(attributesRenamed)
	attributesTenant["configuration"] = testHelperConfiguration("Tenant")
	attributesMoved := testhelp.CopyMap(attributesTenant)
	attributesMoved["workspace_id"] = testhelp.RandomUUID()

	t.Run("replace", func(t *testing.T) {
		server := fakes.NewFakeServer()
		server.Upsert(entity)

		resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, server.ServerFactory, nil, []resource.TestStep{
			{
				ResourceName:       testResourceItemFQN,
				Config:             testHelperConfig(attributes),
				ImportStateId:      importStateID,
				ImportState:        true,
				ImportStatePersist: true,
			},
			{
				ResourceName:     testResourceItemFQN,
				Config:           testHelperConfig(attributes),
				ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionReplace),
			},
		}))
	})

	t.Run("ignore changes", func(t *testing.T) {
		server := fakes.NewFakeServer()
		server.Upsert(entity)

		resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, server.ServerFactory, nil, []resource.TestStep{
			// Import with an import block, which fails unless the plan has no changes
			{
				ResourceName:    testResourceItemFQN,
				Config:          testHelperConfigIgnoreConfiguration(attributes),
				ImportStateId:   importStateID,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
			},
			// Import with the command
			{
				ResourceName:       testResourceItemFQN,
				Config:             testHelperConfigIgnoreConfiguration(attributes),
				ImportStateId:      importStateID,
				ImportState:        true,
				ImportStatePersist: true,
			},
			// Apply without changes
			{
				ResourceName: testResourceItemFQN,
				Config:       testHelperConfigIgnoreConfiguration(attributes),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.TestCheckResourceAttrPtr(testResourceItemFQN, "id", entity.ID),
			},
			// Update the display name in place
			{
				ResourceName:     testResourceItemFQN,
				Config:           testHelperConfigIgnoreConfiguration(attributesRenamed),
				ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr(testResourceItemFQN, "id", entity.ID),
					resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", attributesRenamed["display_name"].(string)),
				),
			},
			// Change the scope, which is ignored
			{
				ResourceName: testResourceItemFQN,
				Config:       testHelperConfigIgnoreConfiguration(attributesTenant),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Replace for another reason, which creates the item with the configured scope
			{
				ResourceName:     testResourceItemFQN,
				Config:           testHelperConfigIgnoreConfiguration(attributesMoved),
				ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionReplace),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testResourceItemFQN, "configuration.scope.type", "Tenant"),
					resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Tenant"),
				),
			},
		}))
	})
}

func TestUnit_PolicySetResource_CRUD(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	entityExist := fakes.NewRandomPolicySetWithWorkspace(workspaceID)
	entityBefore := fakes.NewRandomPolicySetWithWorkspace(workspaceID)
	entityAfter := fakes.NewRandomPolicySetWithWorkspace(workspaceID)
	tag1ID := testhelp.RandomUUID()
	tag2ID := testhelp.RandomUUID()

	fakes.FakeServer.Upsert(fakes.NewRandomPolicySetWithWorkspace(workspaceID))
	fakes.FakeServer.Upsert(entityExist)
	fakes.FakeServer.Upsert(fakes.NewRandomPolicySetWithWorkspace(workspaceID))

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - create - existing entity
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  *entityExist.WorkspaceID,
				"display_name":  *entityExist.DisplayName,
				"configuration": testHelperConfiguration("Capacity"),
			}),
			ExpectError: regexp.MustCompile(common.ErrorCreateHeader),
		},
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  *entityBefore.WorkspaceID,
				"display_name":  *entityBefore.DisplayName,
				"folder_id":     *entityBefore.FolderID,
				"configuration": testHelperConfiguration("Capacity"),
				"tags":          []string{tag1ID},
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityBefore.DisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "folder_id", entityBefore.FolderID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "configuration.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckNoResourceAttr(testResourceItemFQN, "properties.scope.id"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "tags.#", "1"),
				resource.TestCheckTypeSetElemAttr(testResourceItemFQN, "tags.*", tag1ID),
			),
		},
		// Update, Move, change tags and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  *entityBefore.WorkspaceID,
				"display_name":  *entityAfter.DisplayName,
				"description":   *entityAfter.Description,
				"folder_id":     *entityAfter.FolderID,
				"configuration": testHelperConfiguration("Capacity"),
				"tags":          []string{tag2ID},
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityAfter.DisplayName),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "description", entityAfter.Description),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "folder_id", entityAfter.FolderID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "tags.#", "1"),
				resource.TestCheckTypeSetElemAttr(testResourceItemFQN, "tags.*", tag2ID),
			),
		},
		// Change the scope, which replaces the item, and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  *entityBefore.WorkspaceID,
				"display_name":  *entityAfter.DisplayName,
				"description":   *entityAfter.Description,
				"folder_id":     *entityAfter.FolderID,
				"configuration": testHelperConfiguration("Tenant"),
				"tags":          []string{tag2ID},
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionReplace),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "configuration.scope.type", "Tenant"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Tenant"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
		// Import and compare with the state
		{
			ResourceName:            testResourceItemFQN,
			ImportState:             true,
			ImportStateIdFunc:       testHelperImportStateID,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"configuration"},
		},
		// Delete testing automatically occurs in TestCase
	}))
}

func TestAcc_PolicySetResource_CRUD(t *testing.T) {
	workspace := testhelp.WellKnown()["WorkspaceRS"].(map[string]any)
	workspaceID := workspace["id"].(string)
	folder1 := testhelp.WellKnown()["FolderRS1"].(map[string]any)
	folder1ID := folder1["id"].(string)
	folder2 := testhelp.WellKnown()["FolderRS2"].(map[string]any)
	folder2ID := folder2["id"].(string)

	entityCreateDisplayName := testhelp.RandomName()
	entityUpdateDisplayName := testhelp.RandomName()
	entityReplaceDisplayName := testhelp.RandomName()
	entityUpdateDescription := testhelp.RandomName()

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  workspaceID,
				"display_name":  entityCreateDisplayName,
				"folder_id":     folder1ID,
				"configuration": testHelperConfiguration("Capacity"),
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityCreateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "folder_id", folder1ID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "configuration.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
		// Update, Move and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  workspaceID,
				"display_name":  entityUpdateDisplayName,
				"description":   entityUpdateDescription,
				"folder_id":     folder2ID,
				"configuration": testHelperConfiguration("Capacity"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityUpdateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", entityUpdateDescription),
				resource.TestCheckResourceAttr(testResourceItemFQN, "folder_id", folder2ID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
		// Import and compare with the state
		{
			ResourceName:            testResourceItemFQN,
			ImportState:             true,
			ImportStateIdFunc:       testHelperImportStateID,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"configuration"},
		},
		// Change the scope, which replaces the item, and Read
		// The new item has another display name, because Fabric can keep the name of a deleted item reserved for some time
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  workspaceID,
				"display_name":  entityReplaceDisplayName,
				"description":   entityUpdateDescription,
				"folder_id":     folder2ID,
				"configuration": testHelperConfiguration("Tenant"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionReplace),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityReplaceDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "folder_id", folder2ID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "configuration.scope.type", "Tenant"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Tenant"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
	},
	))
}
