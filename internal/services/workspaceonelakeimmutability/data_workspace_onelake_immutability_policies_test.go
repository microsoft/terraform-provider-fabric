// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability_test

import (
	"net/http"
	"regexp"
	"strconv"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testDataSourceItemsFQN, testDataSourceItemsHeader = testhelp.TFDataSource(common.ProviderTypeName, itemTypeInfo.Types, "test")

func TestUnit_WorkspaceOneLakeImmutabilityPoliciesDataSource(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	futureScope := fabcore.ImmutabilityScope("FutureScope")
	store := &oneLakeImmutabilityPolicyStore{
		policies: []fabcore.ImmutabilityPolicy{
			newOneLakeImmutabilityPolicy(30),
			{
				Scope:         &futureScope,
				RetentionDays: new(int32(45)),
			},
		},
	}

	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(store)

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			Config:      at.CompileConfig(testDataSourceItemsHeader, map[string]any{}),
			ExpectError: regexp.MustCompile(`Missing required argument`),
		},
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"workspace_id": "invalid-uuid",
				},
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"workspace_id": workspaceID,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testDataSourceItemsFQN, "workspace_id", workspaceID),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": "30",
				}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{
					"scope":          string(futureScope),
					"retention_days": "45",
				}),
			),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPoliciesDataSource_Empty(t *testing.T) {
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(&oneLakeImmutabilityPolicyStore{})

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"workspace_id": testhelp.RandomUUID(),
				},
			),
			Check: resource.TestCheckResourceAttr(testDataSourceItemsFQN, "values.#", "0"),
		},
	}))
}

func TestUnit_WorkspaceOneLakeImmutabilityPoliciesDataSource_GetError(t *testing.T) {
	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(&oneLakeImmutabilityPolicyStore{
		getErrorStatus: http.StatusNotFound,
		getErrorCode:   "WorkspaceNotFound",
	})

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fakeServer.ServerFactory, nil, []resource.TestStep{
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"workspace_id": testhelp.RandomUUID(),
				},
			),
			ExpectError: regexp.MustCompile(`(?s)` + common.ErrorReadHeader + `.*The fake settings request failed.*WorkspaceNotFound`),
		},
	}))
}

func TestAcc_WorkspaceOneLakeImmutabilityPoliciesDataSource(t *testing.T) {
	workspaceID, _, retentionDays := oneLakeImmutabilityPolicyFromWellKnown(t)

	resource.Test(t, testhelp.NewTestAccCase(t, nil, nil, []resource.TestStep{
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"workspace_id": workspaceID,
				},
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{
					"scope":          string(fabcore.ImmutabilityScopeDiagnosticLogs),
					"retention_days": strconv.FormatInt(retentionDays, 10),
				}),
			),
		},
	}))
}
