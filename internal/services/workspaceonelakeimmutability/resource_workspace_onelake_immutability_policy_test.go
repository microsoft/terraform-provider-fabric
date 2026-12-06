// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testResourceItemFQN, testResourceItemHeader = testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "test")

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_Attributes(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	fakeServer := fakes.NewFakeServer()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config:       at.CompileConfig(testResourceItemHeader, map[string]any{}),
			ExpectError:  regexp.MustCompile(`Missing required argument`),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   "invalid-uuid",
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": 30,
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          "UnsupportedScope",
					"retention_days": 30,
				},
			),
			ExpectError: regexp.MustCompile(`Attribute scope value must be one of`),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": 0,
				},
			),
			ExpectError: regexp.MustCompile(`retention_days`),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": int(1 << 31),
				},
			),
			ExpectError: regexp.MustCompile(`must be between 1 and 2147483647`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_CRUD(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 7,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "scope", scope),
				resource.TestCheckResourceAttr(testResourceItemFQN, "retention_days", "7"),
			),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 9,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "scope", scope),
				resource.TestCheckResourceAttr(testResourceItemFQN, "retention_days", "9"),
			),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_RetentionCannotDecreaseAtPlan(t *testing.T) {
	policy := newOneLakeImmutabilityPolicy(30)
	store := &oneLakeImmutabilityPolicyStore{policy: &policy}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(testResourceItemHeader, map[string]any{
				"workspace_id":   testhelp.RandomUUID(),
				"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
				"retention_days": 7,
			}),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Retention period cannot be reduced`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_RetentionCannotDecreaseAtApply(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 7,
				},
			),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 8,
				},
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					setPolicyBeforeApply{store: store, retentionDays: 30},
					plancheck.ExpectResourceAction(testResourceItemFQN, plancheck.ResourceActionUpdate),
				},
			},
			ExpectError: regexp.MustCompile(`Retention period cannot be reduced`),
		},
	}))

	if store.modifyCalls != 1 {
		t.Fatalf("expected no modify request after the remote retention increased; got %d calls", store.modifyCalls)
	}
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_PlanDefersUnknownWorkspace(t *testing.T) {
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(&oneLakeImmutabilityPolicyStore{
		getErrorStatus: http.StatusNotFound,
		getErrorCode:   "WorkspaceNotFound",
	})

	config := fmt.Sprintf(`
resource "terraform_data" "workspace" {
  input = %q
}

%s {
  workspace_id   = terraform_data.workspace.output
  scope          = "DiagnosticLogs"
  retention_days = 7
}
`, testhelp.RandomUUID(), testResourceItemHeader)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName:       testResourceItemFQN,
			Config:             config,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_NilRetentionAtApply(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 7,
				},
			),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 8,
				},
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					setPolicyWithoutRetentionBeforeApply{store: store},
					plancheck.ExpectResourceAction(testResourceItemFQN, plancheck.ResourceActionUpdate),
				},
			},
			ExpectError: regexp.MustCompile(`The API response did not include the policy retention period`),
		},
	}))

	if store.modifyCalls != 1 {
		t.Fatalf("expected no modify request after the remote policy returned null retention; got %d calls", store.modifyCalls)
	}
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_PlanSettingsError(t *testing.T) {
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(&oneLakeImmutabilityPolicyStore{
		getErrorStatus: http.StatusNotFound,
		getErrorCode:   "WorkspaceNotFound",
	})

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(testResourceItemHeader, map[string]any{
				"workspace_id":   testhelp.RandomUUID(),
				"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
				"retention_days": 7,
			}),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?s)` + common.ErrorReadHeader + `.*The fake settings request failed.*WorkspaceNotFound`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_MissingRetentionAfterModify(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{omitRetention: true}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(testResourceItemHeader, map[string]any{
				"workspace_id":   testhelp.RandomUUID(),
				"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
				"retention_days": 7,
			}),
			ExpectError: regexp.MustCompile(`did not return the policy retention period`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_StaleRetentionAfterModify(t *testing.T) {
	previousPolicy := newOneLakeImmutabilityPolicy(7)
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(&oneLakeImmutabilityPolicyStore{policy: &previousPolicy})
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(&oneLakeImmutabilityPolicyStore{})

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(testResourceItemHeader, map[string]any{
				"workspace_id":   testhelp.RandomUUID(),
				"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
				"retention_days": 9,
			}),
			ExpectError: regexp.MustCompile(`returned 7 days instead of the\s+requested 9 days`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_ModifyError(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{modifyError: true}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   testhelp.RandomUUID(),
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": 7,
				},
			),
			ExpectError: regexp.MustCompile(common.ErrorCreateHeader),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_UpdateError(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{modifyErrorOnCall: 2}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 7,
				},
			),
		},
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": 8,
				},
			),
			ExpectError: regexp.MustCompile(common.ErrorUpdateHeader),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_ReadRemovesMissingPolicy(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)
	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":   workspaceID,
			"scope":          scope,
			"retention_days": 7,
		},
	)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config:       config,
		},
		{
			PreConfig: func() {
				store.policy = nil
			},
			ResourceName:       testResourceItemFQN,
			Config:             config,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_ReadRemovesMissingWorkspace(t *testing.T) {
	store := &oneLakeImmutabilityPolicyStore{}
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.ModifyImmutabilityPolicy = fakeModifyOneLakeImmutabilityPolicy(store)

	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)
	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":   workspaceID,
			"scope":          scope,
			"retention_days": 7,
		},
	)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config:       config,
		},
		{
			PreConfig: func() {
				store.getErrorStatus = 404
				store.getErrorCode = "WorkspaceNotFound"
				store.getErrorOnce = true
			},
			ResourceName: testResourceItemFQN,
			RefreshState: true,
			Check: func(state *terraform.State) error {
				if _, exists := state.RootModule().Resources[testResourceItemFQN]; exists {
					return fmt.Errorf("expected refresh to remove %s from state", testResourceItemFQN)
				}

				return nil
			},
			ExpectNonEmptyPlan: true,
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_ImportStateInvalid(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":   workspaceID,
			"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
			"retention_days": 30,
		},
	)
	fakeServer := fakes.NewFakeServer()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportState:   true,
			ImportStateId: "invalid",
			ExpectError:   regexp.MustCompile(common.ErrorImportIdentifierHeader),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportState:   true,
			ImportStateId: "invalid-uuid/DiagnosticLogs",
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportState:   true,
			ImportStateId: workspaceID + "/UnsupportedScope",
			ExpectError:   regexp.MustCompile(`Unsupported OneLake immutability policy scope`),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPolicyResource_ImportState(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	scope := string(fabcore.ImmutabilityScopeDiagnosticLogs)
	store := &oneLakeImmutabilityPolicyStore{policy: ptrPolicy(30)}

	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			ResourceName:       testResourceItemFQN,
			Config:             at.CompileConfig(testResourceItemHeader, map[string]any{"workspace_id": workspaceID, "scope": scope, "retention_days": 30}),
			ImportState:        true,
			ImportStateId:      workspaceID + "/" + scope,
			ImportStatePersist: true,
			ImportStateCheck:   checkImportedPolicyState(workspaceID, scope, 30),
		},
	}))
}

func TestAcc_WorkspaceOneLakeImmutabilityPolicyResource_CRUD(t *testing.T) {
	workspaceID, scope, retentionDays := oneLakeImmutabilityPolicyFromWellKnown(t)

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		{
			ResourceName: testResourceItemFQN,
			Config: at.CompileConfig(
				testResourceItemHeader,
				map[string]any{
					"workspace_id":   workspaceID,
					"scope":          scope,
					"retention_days": int(retentionDays),
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "scope", scope),
				resource.TestCheckResourceAttr(testResourceItemFQN, "retention_days", strconv.FormatInt(retentionDays, 10)),
			),
		},
	}))
}

func TestAcc_WorkspaceOneLakeImmutabilityPolicyResource_Import(t *testing.T) {
	workspaceID, scope, retentionDays := oneLakeImmutabilityPolicyFromWellKnown(t)
	config := at.CompileConfig(
		testResourceItemHeader,
		map[string]any{
			"workspace_id":   workspaceID,
			"scope":          scope,
			"retention_days": int(retentionDays),
		},
	)

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		{
			ResourceName:       testResourceItemFQN,
			Config:             config,
			ImportState:        true,
			ImportStateId:      workspaceID + "/" + scope,
			ImportStatePersist: true,
			ImportStateCheck:   checkImportedPolicyState(workspaceID, scope, retentionDays),
		},
	}))
}

func checkImportedPolicyState(workspaceID, scope string, retentionDays int64) func([]*terraform.InstanceState) error {
	return func(states []*terraform.InstanceState) error {
		if len(states) != 1 {
			return fmt.Errorf("expected one instance state, got %d", len(states))
		}

		attributes := states[0].Attributes
		if attributes["workspace_id"] != workspaceID {
			return fmt.Errorf("unexpected imported workspace_id %q", attributes["workspace_id"])
		}

		if attributes["scope"] != scope {
			return fmt.Errorf("unexpected imported scope %q", attributes["scope"])
		}

		if attributes["retention_days"] != strconv.FormatInt(retentionDays, 10) {
			return fmt.Errorf("unexpected imported retention_days %q", attributes["retention_days"])
		}

		return nil
	}
}

func ptrPolicy(retentionDays int32) *fabcore.ImmutabilityPolicy {
	policy := newOneLakeImmutabilityPolicy(retentionDays)

	return &policy
}
