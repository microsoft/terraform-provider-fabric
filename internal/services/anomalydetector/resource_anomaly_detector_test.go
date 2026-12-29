// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package anomalydetector_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"testing"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/provider"
	"github.com/microsoft/terraform-provider-fabric/internal/services/anomalydetector"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testResourceItemFQN, testResourceItemHeader = testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "test")

var testHelperLocals = at.CompileLocalsConfig(map[string]any{
	"path": testhelp.GetFixturesDirPath("anomaly_detector"),
})

func TestUnit_AnomalyDetectorResource_Attributes(t *testing.T) {
	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - no attributes
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{},
				),
			),
			ExpectError: regexp.MustCompile(`Missing required argument`),
		},
		// error - workspace_id - invalid UUID
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": "invalid uuid",
						"display_name": "test",
					},
				),
			),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - unexpected attribute
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id":    "00000000-0000-0000-0000-000000000000",
						"unexpected_attr": "test",
					},
				),
			),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// error - no required attributes
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"display_name": "test",
					},
				),
			),
			ExpectError: regexp.MustCompile(`The argument "workspace_id" is required, but no definition was found.`),
		},
		// error - no required attributes
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": "00000000-0000-0000-0000-000000000000",
					},
				),
			),
			ExpectError: regexp.MustCompile(`The argument "display_name" is required, but no definition was found.`),
		},
	}))
}

func TestUnit_AnomalyDetectorResource_ImportState(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	entity := fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID)

	fakes.FakeServer.Upsert(fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID))
	fakes.FakeServer.Upsert(entity)
	fakes.FakeServer.Upsert(fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID))

	testCase := at.JoinConfigs(
		testHelperLocals,
		at.CompileConfig(
			testResourceItemHeader,
			map[string]any{
				"workspace_id": *entity.WorkspaceID,
				"display_name": *entity.DisplayName,
			},
		),
	)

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

				return nil
			},
		},
	}))
}

func TestUnit_AnomalyDetectorResource_CRUD(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	entityExist := fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID)
	entityBefore := fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID)
	entityAfter := fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID)

	fakes.FakeServer.Upsert(fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID))
	fakes.FakeServer.Upsert(entityExist)
	fakes.FakeServer.Upsert(entityAfter)
	fakes.FakeServer.Upsert(fakes.NewRandomItemWithWorkspace(fabricItemType, workspaceID))

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - create - existing entity
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": *entityExist.WorkspaceID,
						"display_name": *entityExist.DisplayName,
					},
				),
			),
			ExpectError: regexp.MustCompile(common.ErrorCreateHeader),
		},
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": *entityBefore.WorkspaceID,
						"display_name": *entityBefore.DisplayName,
						"folder_id":    *entityBefore.FolderID,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityBefore.DisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "folder_id", entityBefore.FolderID),
			),
		},
		// Update and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": *entityBefore.WorkspaceID,
						"display_name": *entityAfter.DisplayName,
						"description":  *entityAfter.Description,
						"folder_id":    *entityBefore.FolderID,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityAfter.DisplayName),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "description", entityAfter.Description),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "folder_id", entityBefore.FolderID),
			),
		},
		// Delete testing automatically occurs in TestCase
	}))
}

func TestUnit_AnomalyDetector_Deprecation(t *testing.T) {
	t.Parallel()

	var resourceSchema tfresource.SchemaResponse
	anomalydetector.NewResourceAnomalyDetector().Schema(t.Context(), tfresource.SchemaRequest{}, &resourceSchema)
	require.False(t, resourceSchema.Diagnostics.HasError())
	require.False(t, resourceSchema.Schema.ValidateImplementation(t.Context()).HasError())
	require.Equal(t, itemTypeInfo.DeprecationMessage, resourceSchema.Schema.DeprecationMessage)
	require.Contains(t, resourceSchema.Schema.MarkdownDescription, "**deprecated**")

	for _, factory := range []func() datasource.DataSource{
		anomalydetector.NewDataSourceAnomalyDetector,
		anomalydetector.NewDataSourceAnomalyDetectors,
	} {
		var dataSourceSchema datasource.SchemaResponse
		factory().Schema(t.Context(), datasource.SchemaRequest{}, &dataSourceSchema)
		require.False(t, dataSourceSchema.Diagnostics.HasError())
		require.False(t, dataSourceSchema.Schema.ValidateImplementation(t.Context()).HasError())
		require.Equal(t, itemTypeInfo.DeprecationMessage, dataSourceSchema.Schema.DeprecationMessage)
		require.Contains(t, dataSourceSchema.Schema.MarkdownDescription, "**deprecated**")
	}

	server := providerserver.NewProtocol6(provider.New("testUnit"))()

	resourceRaw, err := json.Marshal(map[string]any{
		"workspace_id": testhelp.RandomUUID(),
		"display_name": testhelp.RandomName(),
	})
	require.NoError(t, err)

	resourceResp, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
		TypeName: itemTypeInfo.FullTypeName(false),
		Config:   &tfprotov6.DynamicValue{JSON: resourceRaw},
	})
	require.NoError(t, err)

	resourceWarnings := 0

	for _, diagnostic := range resourceResp.Diagnostics {
		require.NotEqual(t, tfprotov6.DiagnosticSeverityError, diagnostic.Severity, "%s: %s", diagnostic.Summary, diagnostic.Detail)

		if diagnostic.Summary == "Deprecated" {
			resourceWarnings++

			require.Equal(t, tfprotov6.DiagnosticSeverityWarning, diagnostic.Severity)
			require.Equal(t, itemTypeInfo.DeprecationMessage, diagnostic.Detail)
		}
	}

	require.Equal(t, 1, resourceWarnings)

	for _, tc := range []struct {
		typeName string
		config   map[string]any
	}{
		{
			typeName: itemTypeInfo.FullTypeName(false),
			config: map[string]any{
				"workspace_id": testhelp.RandomUUID(),
				"id":           testhelp.RandomUUID(),
			},
		},
		{
			typeName: itemTypeInfo.FullTypeName(true),
			config: map[string]any{
				"workspace_id": testhelp.RandomUUID(),
			},
		},
	} {
		dataSourceRaw, err := json.Marshal(tc.config)
		require.NoError(t, err)

		dataSourceResp, err := server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{
			TypeName: tc.typeName,
			Config:   &tfprotov6.DynamicValue{JSON: dataSourceRaw},
		})
		require.NoError(t, err)

		dataSourceWarnings := 0

		for _, diagnostic := range dataSourceResp.Diagnostics {
			require.NotEqual(t, tfprotov6.DiagnosticSeverityError, diagnostic.Severity, "%s: %s", diagnostic.Summary, diagnostic.Detail)

			if diagnostic.Summary == "Deprecated" {
				dataSourceWarnings++

				require.Equal(t, tfprotov6.DiagnosticSeverityWarning, diagnostic.Severity)
				require.Equal(t, itemTypeInfo.DeprecationMessage, diagnostic.Detail)
			}
		}

		require.Equal(t, 1, dataSourceWarnings)
	}
}

func TestAcc_AnomalyDetectorResource_CRUD(t *testing.T) {
	t.Skip("Microsoft Fabric Anomaly Detector API is deprecated (December 2026) and retiring in January 2027")

	if testhelp.ShouldSkipTest(t) {
		t.Skip("No SPN support")
	}

	workspace := testhelp.WellKnown()["WorkspaceRS"].(map[string]any)
	workspaceID := workspace["id"].(string)
	folder1 := testhelp.WellKnown()["FolderRS1"].(map[string]any)
	folder1ID := folder1["id"].(string)
	folder2 := testhelp.WellKnown()["FolderRS2"].(map[string]any)
	folder2ID := folder2["id"].(string)

	entityCreateDisplayName := testhelp.RandomName()
	entityUpdateDisplayName := testhelp.RandomName()
	entityUpdateDescription := testhelp.RandomName()

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": workspaceID,
						"display_name": entityCreateDisplayName,
						"folder_id":    folder1ID,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityCreateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "folder_id", folder1ID),
			),
		},
		// Update and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": workspaceID,
						"display_name": entityUpdateDisplayName,
						"description":  entityUpdateDescription,
						"folder_id":    folder2ID,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityUpdateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", entityUpdateDescription),
				resource.TestCheckResourceAttr(testResourceItemFQN, "folder_id", folder2ID),
			),
		},
	},
	))
}

func TestAcc_AnomalyDetectorDefinitionResource_CRUD(t *testing.T) {
	t.Skip("Microsoft Fabric Anomaly Detector API is deprecated (December 2026) and retiring in January 2027")

	if testhelp.ShouldSkipTest(t) {
		t.Skip("No SPN support")
	}

	workspace := testhelp.WellKnown()["WorkspaceRS"].(map[string]any)
	workspaceID := workspace["id"].(string)
	entityCreateDisplayName := testhelp.RandomName()
	entityUpdateDisplayName := testhelp.RandomName()
	configurationID := testhelp.RandomUUID()

	eventhouseResourceHCL := at.CompileConfig(
		at.ResourceHeader(testhelp.TypeName("fabric", "eventhouse"), "test"),
		map[string]any{
			"display_name": testhelp.RandomName(),
			"workspace_id": workspaceID,
		},
	)
	eventhouseResourceFQN := testhelp.ResourceFQN("fabric", "eventhouse", "test")

	kqlDatabaseResourceHCL := at.CompileConfig(
		at.ResourceHeader(testhelp.TypeName("fabric", "kql_database"), "test"),
		map[string]any{
			"display_name": testhelp.RandomName(),
			"workspace_id": workspaceID,
			"configuration": map[string]any{
				"database_type": "ReadWrite",
				"eventhouse_id": testhelp.RefByFQN(eventhouseResourceFQN, "id"),
			},
		},
	)
	kqlDatabaseResourceFQN := testhelp.ResourceFQN("fabric", "kql_database", "test")

	testHelperDefinitionCreate := map[string]any{
		`"Configurations.json"`: map[string]any{
			"source": "${local.path}/Configurations.json.tmpl",
			"tokens": map[string]any{
				"WORKSPACE_ID":       workspaceID,
				"KQLDB_ID":           testhelp.RefByFQN(kqlDatabaseResourceFQN, "id"),
				"CONFIGURATION_ID":   configurationID,
				"CONFIGURATION_NAME": entityCreateDisplayName,
			},
		},
	}

	testHelperDefinitionUpdate := map[string]any{
		`"Configurations.json"`: map[string]any{
			"source": "${local.path}/Configurations.json.tmpl",
			"tokens": map[string]any{
				"WORKSPACE_ID":       workspaceID,
				"KQLDB_ID":           testhelp.RefByFQN(kqlDatabaseResourceFQN, "id"),
				"CONFIGURATION_ID":   configurationID,
				"CONFIGURATION_NAME": entityUpdateDisplayName,
			},
		},
	}

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				eventhouseResourceHCL,
				kqlDatabaseResourceHCL,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": workspaceID,
						"display_name": entityCreateDisplayName,
						"format":       "Default",
						"definition":   testHelperDefinitionCreate,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityCreateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "true"),
			),
		},
		// Update and Read
		{
			ResourceName: testResourceItemFQN,
			Config: at.JoinConfigs(
				testHelperLocals,
				eventhouseResourceHCL,
				kqlDatabaseResourceHCL,
				at.CompileConfig(
					testResourceItemHeader,
					map[string]any{
						"workspace_id": workspaceID,
						"display_name": entityUpdateDisplayName,
						"format":       "Default",
						"definition":   testHelperDefinitionUpdate,
					},
				),
			),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "workspace_id", workspaceID),
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityUpdateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "true"),
			),
		},
	},
	))
}
