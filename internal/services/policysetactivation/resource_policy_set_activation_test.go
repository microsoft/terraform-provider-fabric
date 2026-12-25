// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/microsoft/fabric-sdk-go/fabric"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
	"github.com/microsoft/terraform-provider-fabric/internal/services/policysetactivation"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

func testHelperConfig(workspaceID, policySetID, capacityID string, extra map[string]any) string {
	attributes := map[string]any{
		"workspace_id":  workspaceID,
		"policy_set_id": policySetID,
		"scope_type":    "Capacity",
		"capacity_id":   capacityID,
	}
	maps.Copy(attributes, extra)

	return at.CompileConfig(testResourceItemHeader, attributes)
}

func testHelperExpectAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(testResourceItemFQN, action),
		},
	}
}

func testHelperCheckWrites(fake *fakeActivations, expected ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if writes := fake.takeWrites(); strings.Join(writes, "\n") != strings.Join(expected, "\n") {
			return fmt.Errorf("expected write calls %q, got %q", expected, writes)
		}

		return nil
	}
}

func TestUnit_PolicySetActivationResource_Attributes(t *testing.T) {
	id := testhelp.RandomUUID()
	uuidError := regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader)

	required := []string{"workspace_id", "policy_set_id", "scope_type", "capacity_id"}
	steps := make([]resource.TestStep, 0, len(required)+5)

	// error - missing required attributes
	for _, name := range required {
		attributes := map[string]any{"workspace_id": id, "policy_set_id": id, "scope_type": "Capacity", "capacity_id": id}
		delete(attributes, name)

		steps = append(steps, resource.TestStep{
			Config:      at.CompileConfig(testResourceItemHeader, attributes),
			ExpectError: regexp.MustCompile(fmt.Sprintf(`The argument %q is required, but no definition was found.`, name)),
		})
	}

	steps = append(steps, []resource.TestStep{
		// error - unexpected attribute
		{
			Config:      testHelperConfig(id, id, id, map[string]any{"unexpected_attr": "test"}),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// error - invalid UUIDs
		{
			Config:      testHelperConfig("invalid uuid", id, id, nil),
			ExpectError: uuidError,
		},
		{
			Config:      testHelperConfig(id, "invalid uuid", id, nil),
			ExpectError: uuidError,
		},
		{
			Config:      testHelperConfig(id, id, "invalid uuid", nil),
			ExpectError: uuidError,
		},
		// error - unsupported scope type
		{
			Config:      testHelperConfig(id, id, id, map[string]any{"scope_type": "Tenant"}),
			ExpectError: regexp.MustCompile(`Attribute scope_type value must be one of: \["Capacity"\], got: "Tenant"`),
		},
	}...)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, newFakeActivations().server(), nil, steps))
}

func TestUnit_PolicySetActivationResource_CRUD(t *testing.T) {
	workspaceID, otherWorkspaceID := testhelp.RandomUUID(), testhelp.RandomUUID()
	policySetID, otherPolicySetID := testhelp.RandomUUID(), testhelp.RandomUUID()
	capacityID, otherCapacityID := testhelp.RandomUUID(), testhelp.RandomUUID()

	fake := newFakeActivations()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fake.server(), nil, []resource.TestStep{
		// Create and Read
		{
			Config: testHelperConfig(workspaceID, policySetID, capacityID, nil),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "policy_set_id", policySetID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "scope_type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "capacity_id", capacityID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "allow_replace", "false"),
				testHelperCheckWrites(fake, activateCall(policySetID, capacityID, false)),
			),
		},
		// Changing only allow_replace does not write to the API
		{
			Config:           testHelperConfig(workspaceID, policySetID, capacityID, map[string]any{"allow_replace": true}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "allow_replace", "true"),
				testHelperCheckWrites(fake),
			),
		},
		{
			Config:           testHelperConfig(workspaceID, policySetID, capacityID, nil),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "allow_replace", "false"),
				testHelperCheckWrites(fake),
			),
		},
		// Swapping the policy set replaces the managed one in place, although allow_replace is false
		{
			Config:           testHelperConfig(otherWorkspaceID, otherPolicySetID, capacityID, nil),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", otherWorkspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "policy_set_id", otherPolicySetID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "allow_replace", "false"),
				testHelperCheckWrites(fake, activateCall(otherPolicySetID, capacityID, true)),
			),
		},
		// Changing only the casing of the IDs does not write to the API
		{
			Config:           testHelperConfig(strings.ToUpper(otherWorkspaceID), strings.ToUpper(otherPolicySetID), strings.ToUpper(capacityID), nil),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check:            testHelperCheckWrites(fake),
		},
		// Changing the capacity deactivates before it activates
		{
			Config:           testHelperConfig(otherWorkspaceID, otherPolicySetID, otherCapacityID, nil),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionDestroyBeforeCreate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "capacity_id", otherCapacityID),
				testHelperCheckWrites(fake, deactivateCall(otherPolicySetID), activateCall(otherPolicySetID, otherCapacityID, false)),
			),
		},
	}))

	require.Equal(t, []string{deactivateCall(otherPolicySetID)}, fake.takeWrites())
	require.Empty(t, fake.active)
}

func TestUnit_PolicySetActivationResource_CreateConflict(t *testing.T) {
	workspaceID, policySetID, capacityID := testhelp.RandomUUID(), testhelp.RandomUUID(), testhelp.RandomUUID()
	foreign := newRandomActivePolicySet()

	fake := newFakeActivations()
	fake.setActive(capacityID, foreign)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fake.server(), nil, []resource.TestStep{
		// error - another policy set is active
		{
			Config:      testHelperConfig(workspaceID, policySetID, capacityID, nil),
			ExpectError: regexp.MustCompile(`EntityConflict`),
		},
		// allow_replace replaces it
		{
			PreConfig: func() {
				require.Equal(t, *foreign.ID, fake.activeID(capacityID))
				require.Equal(t, []string{activateCall(policySetID, capacityID, false)}, fake.takeWrites())
			},
			Config: testHelperConfig(workspaceID, policySetID, capacityID, map[string]any{"allow_replace": true}),
			Check:  testHelperCheckWrites(fake, activateCall(policySetID, capacityID, true)),
		},
	}))
}

func TestUnit_PolicySetActivationResource_Drift(t *testing.T) {
	workspaceID, policySetID, capacityID := testhelp.RandomUUID(), testhelp.RandomUUID(), testhelp.RandomUUID()
	foreign := newRandomActivePolicySet()

	fake := newFakeActivations()
	config := testHelperConfig(workspaceID, policySetID, capacityID, nil)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fake.server(), nil, []resource.TestStep{
		{
			Config: config,
		},
		// Deactivated outside of Terraform
		{
			PreConfig: func() {
				fake.clear(capacityID)
			},
			Config:           config,
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionCreate),
		},
		// Replaced outside of Terraform
		{
			PreConfig: func() {
				fake.setActive(capacityID, foreign)
			},
			Config:           config,
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionCreate),
			ExpectError:      regexp.MustCompile(`EntityConflict`),
		},
	}))

	require.Equal(t, *foreign.ID, fake.activeID(capacityID))
}

func TestUnit_PolicySetActivationResource_ImportState(t *testing.T) {
	active := newRandomActivePolicySet()
	capacityID := testhelp.RandomUUID()

	fake := newFakeActivations()
	fake.setActive(capacityID, active)

	config := testHelperConfig(*active.WorkspaceID, *active.ID, capacityID, nil)
	errorStep := func(id, expectError string) resource.TestStep {
		return resource.TestStep{
			ResourceName:  testResourceItemFQN,
			Config:        config,
			ImportState:   true,
			ImportStateId: id,
			ExpectError:   regexp.MustCompile(expectError),
		}
	}

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fake.server(), nil, []resource.TestStep{
		// error - invalid identifiers
		errorStep(fmt.Sprintf("%s/%s", *active.WorkspaceID, *active.ID), `WorkspaceID/PolicySetID/CapacityID`),
		errorStep(fmt.Sprintf("test/%s/%s", *active.ID, capacityID), customtypes.UUIDTypeErrorInvalidStringHeader),
		errorStep(fmt.Sprintf("%s/test/%s", *active.WorkspaceID, capacityID), customtypes.UUIDTypeErrorInvalidStringHeader),
		errorStep(fmt.Sprintf("%s/%s/test", *active.WorkspaceID, *active.ID), customtypes.UUIDTypeErrorInvalidStringHeader),
		// error - no active policy set
		errorStep(fmt.Sprintf("%s/%s/%s", *active.WorkspaceID, *active.ID, testhelp.RandomUUID()), `Policy Set is not active`),
		// error - another policy set is active
		errorStep(fmt.Sprintf("%s/%s/%s", *active.WorkspaceID, testhelp.RandomUUID(), capacityID), `Policy Set is not active`),
		// error - the policy set is in another workspace
		errorStep(fmt.Sprintf("%s/%s/%s", testhelp.RandomUUID(), *active.ID, capacityID), `Policy Set is not active`),
		// Import, then plan without changes
		{
			ResourceName:       testResourceItemFQN,
			Config:             config,
			ImportState:        true,
			ImportStateId:      fmt.Sprintf("%s/%s/%s", *active.WorkspaceID, *active.ID, capacityID),
			ImportStatePersist: true,
		},
		{
			Config:           config,
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionNoop),
			Check:            testHelperCheckWrites(fake),
		},
	}))
}

const deletePolicySetCall = "delete policy set"

// newPolicySetServer returns a fake server that supports fabric_policy_set and records its deletion.
// Tests that use it must not be parallel, because it writes to the shared FakeServer store, which has no locking.
func newPolicySetServer(fake *fakeActivations) *fabfake.ServerFactory {
	server := *fakes.FakeServer.ServerFactory
	fake.configure(&server)

	deleteItem := server.Core.ItemsServer.DeleteItem
	server.Core.ItemsServer.DeleteItem = func(
		ctx context.Context, workspaceID, itemID string, options *fabcore.ItemsClientDeleteItemOptions,
	) (azfake.Responder[fabcore.ItemsClientDeleteItemResponse], azfake.ErrorResponder) {
		fake.record(deletePolicySetCall)
		fake.deletePolicySet(itemID)

		return deleteItem(ctx, workspaceID, itemID, options)
	}

	return &server
}

// TestUnit_PolicySetActivationResource_PolicySetReplacement checks the documented behavior when an active fabric_policy_set is replaced.
func TestUnit_PolicySetActivationResource_PolicySetReplacement(t *testing.T) {
	capacityID := testhelp.RandomUUID()
	fake := newFakeActivations()

	config := func(workspaceID string, createBeforeDestroy, allowReplace bool) string {
		return fmt.Sprintf(`
resource "fabric_policy_set" "test" {
  display_name = "test_%[1]s"
  workspace_id = %[1]q
  configuration = {
    scope = {
      type = "Capacity"
    }
  }

  lifecycle {
    create_before_destroy = %[2]t
  }
}

resource "fabric_policy_set_activation" "test" {
  workspace_id  = fabric_policy_set.test.workspace_id
  policy_set_id = fabric_policy_set.test.id
  scope_type    = "Capacity"
  capacity_id   = %[3]q
  allow_replace = %[4]t
}
`, workspaceID, createBeforeDestroy, capacityID, allowReplace)
	}

	// checkActive checks that the policy set in the state is active and that these calls were made.
	checkActive := func(expected func(policySetID string) []string) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			policySetID := state.RootModule().Resources[testResourceItemFQN].Primary.Attributes["policy_set_id"]
			if fake.activeID(capacityID) != policySetID {
				return errors.New("the policy set in the state is not active")
			}

			return testHelperCheckWrites(fake, expected(policySetID)...)(state)
		}
	}

	firstWorkspaceID, secondWorkspaceID, thirdWorkspaceID := testhelp.RandomUUID(), testhelp.RandomUUID(), testhelp.RandomUUID()

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, newPolicySetServer(fake), nil, []resource.TestStep{
		{
			Config: config(firstWorkspaceID, true, false),
			Check: checkActive(func(policySetID string) []string {
				return []string{activateCall(policySetID, capacityID, false)}
			}),
		},
		// With create_before_destroy, the new policy set is activated before the old one is deleted
		{
			Config:           config(secondWorkspaceID, true, false),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: checkActive(func(policySetID string) []string {
				return []string{activateCall(policySetID, capacityID, true), deletePolicySetCall}
			}),
		},
		{
			Config: config(secondWorkspaceID, false, false),
			Check: checkActive(func(string) []string {
				return nil
			}),
		},
		// error - without it, the old policy set is deleted first and the activation is rejected
		{
			Config:      config(thirdWorkspaceID, false, false),
			ExpectError: regexp.MustCompile(`EntityConflict`),
		},
		// allow_replace recovers
		{
			PreConfig: func() {
				require.Equal(t, deletePolicySetCall, fake.takeWrites()[0])
				require.Empty(t, fake.activeID(capacityID))
			},
			Config:           config(thirdWorkspaceID, false, true),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionCreate),
			Check: checkActive(func(policySetID string) []string {
				return []string{activateCall(policySetID, capacityID, true)}
			}),
		},
	}))
}

// TestUnit_PolicySetActivationResource_PolicySetRemoval checks the documented behavior when the activation switches to
// another fabric_policy_set and the active one is removed.
func TestUnit_PolicySetActivationResource_PolicySetRemoval(t *testing.T) {
	workspaceID, capacityID := testhelp.RandomUUID(), testhelp.RandomUUID()
	fake := newFakeActivations()

	config := func(active string, policySets ...string) string {
		var result strings.Builder

		for _, name := range policySets {
			fmt.Fprintf(&result, `
resource "fabric_policy_set" %[1]q {
  display_name = "%[1]s_%[2]s"
  workspace_id = %[2]q
  configuration = {
    scope = {
      type = "Capacity"
    }
  }
}
`, name, workspaceID)
		}

		fmt.Fprintf(&result, `
resource "fabric_policy_set_activation" "test" {
  workspace_id  = %q
  policy_set_id = fabric_policy_set.%s.id
  scope_type    = "Capacity"
  capacity_id   = %q
}
`, workspaceID, active, capacityID)

		return result.String()
	}

	resource.Test(t, testhelp.NewTestUnitCase(t, nil, newPolicySetServer(fake), nil, []resource.TestStep{
		{
			Config: config("first", "first"),
		},
		// Switching first and removing the old policy set later works
		{
			Config: config("second", "first", "second"),
		},
		{
			Config: config("second", "second"),
		},
		// Created in its own step, because the FakeServer store does not support a create and a delete at the same time
		{
			Config: config("second", "second", "third"),
		},
		// error - removing the active policy set in the same apply deletes it before the switch
		{
			PreConfig: func() {
				require.NotEmpty(t, fake.activeID(capacityID))
				fake.takeWrites()
			},
			Config:      config("third", "third"),
			ExpectError: regexp.MustCompile(`EntityConflict`),
		},
	}))

	require.Equal(t, deletePolicySetCall, fake.takeWrites()[0])
}

// activationHarness calls the resource directly. Terraform refreshes the state before it applies,
// so the tests need this for changes that happen between the refresh and the write.
type activationHarness struct {
	resource fwresource.Resource
	schema   fwresource.SchemaResponse
}

type activationValues struct {
	workspaceID, policySetID, capacityID string
	allowReplace                         bool
}

func newRandomActivationValues() activationValues {
	return activationValues{workspaceID: testhelp.RandomUUID(), policySetID: testhelp.RandomUUID(), capacityID: testhelp.RandomUUID()}
}

func newActivationHarness(t *testing.T, fake *fakeActivations) activationHarness {
	t.Helper()

	client, err := fabric.NewClient(&azfake.TokenCredential{}, nil, &fabric.ClientOptions{Transport: fabfake.NewServerFactoryTransport(fake.server())})
	require.NoError(t, err)

	r, ok := policysetactivation.NewResourcePolicySetActivation().(fwresource.ResourceWithConfigure)
	require.True(t, ok)

	var configured fwresource.ConfigureResponse

	r.Configure(t.Context(), fwresource.ConfigureRequest{
		ProviderData: &pconfig.ProviderData{FabricClient: client, Timeout: time.Minute, Preview: true},
	}, &configured)
	require.False(t, configured.Diagnostics.HasError())

	harness := activationHarness{resource: r}
	r.Schema(t.Context(), fwresource.SchemaRequest{}, &harness.schema)
	require.Empty(t, harness.schema.Diagnostics)

	return harness
}

func (h activationHarness) state(t *testing.T, values activationValues) tfsdk.State {
	t.Helper()

	objectType, ok := h.schema.Schema.Type().TerraformType(t.Context()).(tftypes.Object)
	require.True(t, ok)

	return tfsdk.State{
		Schema: h.schema.Schema,
		Raw: tftypes.NewValue(objectType, map[string]tftypes.Value{
			"workspace_id":  tftypes.NewValue(tftypes.String, values.workspaceID),
			"policy_set_id": tftypes.NewValue(tftypes.String, values.policySetID),
			"scope_type":    tftypes.NewValue(tftypes.String, "Capacity"),
			"capacity_id":   tftypes.NewValue(tftypes.String, values.capacityID),
			"allow_replace": tftypes.NewValue(tftypes.Bool, values.allowReplace),
			"timeouts":      tftypes.NewValue(objectType.AttributeTypes["timeouts"], nil),
		}),
	}
}

func TestUnit_PolicySetActivationResource_UpdateDuringDrift(t *testing.T) {
	t.Parallel()

	foreign := newRandomActivePolicySet()

	testCases := map[string]struct {
		allowReplace  bool
		active        *fabpolicyset.ActivePolicySetResponse
		getErr        error
		expectNoWrite bool
		expectError   string
	}{
		"foreign set, allow_replace false": {active: &foreign, expectError: "EntityConflict"},
		"foreign set, allow_replace true":  {active: &foreign, allowReplace: true},
		"no active set":                    {},
		"permission error":                 {getErr: errForbidden(), expectNoWrite: true, expectError: "The caller is not a capacity admin"},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			old := newRandomActivationValues()
			planned := old
			planned.policySetID = testhelp.RandomUUID()
			planned.allowReplace = testCase.allowReplace

			fake := newFakeActivations()
			fake.getErr = testCase.getErr

			if testCase.active != nil {
				fake.setActive(old.capacityID, *testCase.active)
			}

			harness := newActivationHarness(t, fake)
			state := harness.state(t, old)
			plan := harness.state(t, planned)
			resp := fwresource.UpdateResponse{State: state}

			harness.resource.Update(t.Context(), fwresource.UpdateRequest{State: state, Plan: tfsdk.Plan(plan)}, &resp)

			if testCase.expectNoWrite {
				require.Empty(t, fake.takeWrites())
			} else {
				require.Equal(t, []string{activateCall(planned.policySetID, old.capacityID, testCase.allowReplace)}, fake.takeWrites())
			}

			if testCase.expectError != "" {
				require.Len(t, resp.Diagnostics.Errors(), 1)
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), testCase.expectError)
				require.True(t, resp.State.Raw.Equal(state.Raw))

				return
			}

			require.Empty(t, resp.Diagnostics)
			require.True(t, resp.State.Raw.Equal(plan.Raw))
		})
	}
}

func TestUnit_PolicySetActivationResource_Read(t *testing.T) {
	t.Parallel()

	values := newRandomActivationValues()
	foreign := newRandomActivePolicySet()

	testCases := map[string]struct {
		active        *fabpolicyset.ActivePolicySetResponse
		getErr        error
		expectRemoved bool
		expectError   string
	}{
		"managed set, different casing": {
			active: &fabpolicyset.ActivePolicySetResponse{
				ID:          new(strings.ToUpper(values.policySetID)),
				WorkspaceID: new(strings.ToUpper(values.workspaceID)),
			},
		},
		"foreign set": {
			active:        &foreign,
			expectRemoved: true,
		},
		"no active set": {
			expectRemoved: true,
		},
		"no active set, documented error code": {
			getErr:        fabfake.SetResponseError(http.StatusNotFound, "ActivePolicySetNotFoundForCapacity", "Not found"),
			expectRemoved: true,
		},
		"permission error": {
			getErr:      errForbidden(),
			expectError: "The caller is not a capacity admin",
		},
		"paused capacity": {
			getErr:      fabfake.SetResponseError(http.StatusNotFound, "CapacityNotActive", "The capacity is paused"),
			expectError: "The capacity is paused",
		},
		"response without IDs": {
			active:      &fabpolicyset.ActivePolicySetResponse{},
			expectError: "missing the Policy Set ID or the workspace ID",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeActivations()
			fake.getErr = testCase.getErr

			if testCase.active != nil {
				fake.setActive(values.capacityID, *testCase.active)
			}

			harness := newActivationHarness(t, fake)
			state := harness.state(t, values)
			resp := fwresource.ReadResponse{State: state}

			harness.resource.Read(t.Context(), fwresource.ReadRequest{State: state}, &resp)

			if testCase.expectError != "" {
				require.Len(t, resp.Diagnostics.Errors(), 1)
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), testCase.expectError)
			} else {
				require.Empty(t, resp.Diagnostics.Errors())
			}

			if testCase.expectRemoved {
				require.Len(t, resp.Diagnostics.Warnings(), 1)
				require.True(t, resp.State.Raw.IsNull())
			} else {
				require.Empty(t, resp.Diagnostics.Warnings())
				require.True(t, resp.State.Raw.Equal(state.Raw))
			}
		})
	}
}

func TestUnit_PolicySetActivationResource_Delete(t *testing.T) {
	t.Parallel()

	values := newRandomActivationValues()
	managed := fabpolicyset.ActivePolicySetResponse{ID: &values.policySetID, WorkspaceID: &values.workspaceID}
	foreign := newRandomActivePolicySet()
	otherCapacityID := testhelp.RandomUUID()

	testCases := map[string]struct {
		active           map[string]fabpolicyset.ActivePolicySetResponse
		getErr           error
		deactivateErr    error
		expectDeactivate bool
		expectWarning    bool
		expectError      string
	}{
		"already inactive": {
			expectWarning: true,
		},
		"active on another capacity": {
			active:        map[string]fabpolicyset.ActivePolicySetResponse{otherCapacityID: managed},
			expectWarning: true,
		},
		"active on another capacity, foreign set on this one": {
			active:        map[string]fabpolicyset.ActivePolicySetResponse{otherCapacityID: managed, values.capacityID: foreign},
			expectWarning: true,
		},
		"deactivated in the meantime": {
			active:           map[string]fabpolicyset.ActivePolicySetResponse{values.capacityID: managed},
			deactivateErr:    errNotActiveOnScope(),
			expectDeactivate: true,
			expectWarning:    true,
		},
		"deleted in the meantime": {
			active:           map[string]fabpolicyset.ActivePolicySetResponse{values.capacityID: managed},
			deactivateErr:    fabfake.SetResponseError(http.StatusNotFound, "ItemNotFound", "The PolicySet was not found"),
			expectDeactivate: true,
			expectWarning:    true,
		},
		"permission error on read": {
			active:      map[string]fabpolicyset.ActivePolicySetResponse{values.capacityID: managed},
			getErr:      errForbidden(),
			expectError: "The caller is not a capacity admin",
		},
		"permission error on deactivate": {
			active:           map[string]fabpolicyset.ActivePolicySetResponse{values.capacityID: managed},
			deactivateErr:    errForbidden(),
			expectDeactivate: true,
			expectError:      "The caller is not a capacity admin",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeActivations()
			fake.getErr = testCase.getErr
			fake.deactivateErr = testCase.deactivateErr

			for capacityID, policySet := range testCase.active {
				fake.setActive(capacityID, policySet)
			}

			harness := newActivationHarness(t, fake)
			state := harness.state(t, values)
			resp := fwresource.DeleteResponse{State: state}

			harness.resource.Delete(t.Context(), fwresource.DeleteRequest{State: state}, &resp)

			if testCase.expectDeactivate {
				require.Equal(t, []string{deactivateCall(values.policySetID)}, fake.takeWrites())
			} else {
				require.Empty(t, fake.takeWrites())
			}

			require.Equal(t, testCase.expectWarning, resp.Diagnostics.WarningsCount() == 1)

			if testCase.expectError != "" {
				require.Len(t, resp.Diagnostics.Errors(), 1)
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), testCase.expectError)
			} else {
				require.Empty(t, resp.Diagnostics.Errors())
			}
		})
	}
}
