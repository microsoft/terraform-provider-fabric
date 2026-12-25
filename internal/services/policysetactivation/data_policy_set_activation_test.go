// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation_test

import (
	"regexp"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

func TestUnit_PolicySetActivationDataSource(t *testing.T) {
	capacityID := testhelp.RandomUUID()
	active := newRandomActivePolicySet()

	fake := newFakeActivations()
	fake.setActive(capacityID, active)
	fake.setActive(testhelp.RandomUUID(), newRandomActivePolicySet())

	config := func(capacityID string) string {
		return at.CompileConfig(testDataSourceItemHeader, map[string]any{"capacity_id": capacityID})
	}

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fake.server(), nil, []resource.TestStep{
		// error - no attributes
		{
			Config:      at.CompileConfig(testDataSourceItemHeader, map[string]any{}),
			ExpectError: regexp.MustCompile(`The argument "capacity_id" is required, but no definition was found.`),
		},
		// error - capacity_id - invalid UUID
		{
			Config:      config("invalid uuid"),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - resource-only attribute
		{
			Config: at.CompileConfig(testDataSourceItemHeader, map[string]any{
				"capacity_id": capacityID,
				"scope_type":  "Capacity",
			}),
			ExpectError: regexp.MustCompile(`An argument named "scope_type" is not expected here`),
		},
		// read
		{
			Config: config(capacityID),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testDataSourceItemFQN, "capacity_id", capacityID),
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "workspace_id", active.WorkspaceID),
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "policy_set_id", active.ID),
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "display_name", active.DisplayName),
				resource.TestCheckResourceAttrPtr(testDataSourceItemFQN, "description", active.Description),
			),
		},
		// error - no active policy set
		{
			Config:      config(testhelp.RandomUUID()),
			ExpectError: regexp.MustCompile(`Active Policy Set not found`),
		},
		// error - permission error
		{
			PreConfig: func() {
				fake.getErr = errForbidden()
			},
			Config:      config(capacityID),
			ExpectError: regexp.MustCompile(`The caller is not a capacity admin`),
		},
	}))
}
