// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package semanticmodelconnectionbinding_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/microsoft/fabric-sdk-go/fabric"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	fabricprovider "github.com/microsoft/terraform-provider-fabric/internal/provider"
	pconfig "github.com/microsoft/terraform-provider-fabric/internal/provider/config"
	"github.com/microsoft/terraform-provider-fabric/internal/services/semanticmodelconnectionbinding"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testResourceFQN, testResourceHeader = testhelp.TFResource(
	common.ProviderTypeName,
	semanticmodelconnectionbinding.ItemTypeInfo.Type,
	"test",
)

func TestUnit_SemanticModelConnectionBindingResource_Attributes(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	semanticModelID := testhelp.RandomUUID()

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, &testResourceFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - no attributes
		{
			ResourceName: testResourceFQN,
			Config:       at.CompileConfig(testResourceHeader, map[string]any{}),
			ExpectError:  regexp.MustCompile(`Missing required argument`),
		},
		// error - invalid workspace UUID
		{
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      "invalid uuid",
				"semantic_model_id": semanticModelID,
				"connectivity_type": "ShareableCloud",
				"connection_id":     testhelp.RandomUUID(),
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
			}),
			ExpectError: regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - Automatic connectivity cannot use a connection ID
		{
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      workspaceID,
				"semantic_model_id": semanticModelID,
				"connectivity_type": "Automatic",
				"connection_id":     testhelp.RandomUUID(),
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
			}),
			ExpectError: regexp.MustCompile(
				`(?s)Invalid configuration for attribute connection_id.*If connectivity_type attribute is set and the value is "Automatic" this\s+attribute is NULL`,
			),
		},
		// error - missing connection_details.type
		{
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      workspaceID,
				"semantic_model_id": semanticModelID,
				"connectivity_type": "ShareableCloud",
				"connection_details": map[string]any{
					"path": "server;database",
				},
			}),
			ExpectError: regexp.MustCompile(`(?s)attribute "type" is\s+required`),
		},
	}))
}

func TestUnit_SemanticModelConnectionBindingResource_ImportState(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	semanticModelID := testhelp.RandomUUID()
	notFoundWorkspaceID := testhelp.RandomUUID()
	notFoundSemanticModelID := testhelp.RandomUUID()
	unboundWorkspaceID := testhelp.RandomUUID()
	unboundSemanticModelID := testhelp.RandomUUID()
	state := newSemanticModelConnectionBindingFakeState()
	state.add(unboundWorkspaceID, unboundSemanticModelID, newRandomItemConnection("", "server;database", "None"))
	state.configure()

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - invalid identifier format
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: "not-valid",
			ImportState:   true,
			ExpectError:   regexp.MustCompile("WorkspaceID/SemanticModelID/Base64URLPath/Base64URLType"),
		},
		// error - invalid base64url path
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: fmt.Sprintf("%s/%s/%%/U1FM", workspaceID, semanticModelID),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(`(?s)decode connection\s+path`),
		},
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: bindingImportID(workspaceID, semanticModelID, "", "SQL"),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(`type segments must not be empty`),
		},
		// error - invalid workspace UUID
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: bindingImportID("invalid", semanticModelID, "server;database", "SQL"),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(customtypes.UUIDTypeErrorInvalidStringHeader),
		},
		// error - binding not found
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: bindingImportID(notFoundWorkspaceID, notFoundSemanticModelID, "server;database", "SQL"),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(`No binding exists`),
		},
		// error - binding is explicitly unbound
		{
			ResourceName:  testResourceFQN,
			Config:        at.CompileConfig(testResourceHeader, map[string]any{}),
			ImportStateId: bindingImportID(unboundWorkspaceID, unboundSemanticModelID, "server;database", "SQL"),
			ImportState:   true,
			ExpectError:   regexp.MustCompile(`No binding exists or is currently unbound`),
		},
	}))
}

func TestUnit_SemanticModelConnectionBindingResource_CRUD(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	semanticModelID := testhelp.RandomUUID()
	connectionID := testhelp.RandomUUID()
	updatedConnectionID := testhelp.RandomUUID()
	connectionPath := "server;database"
	connectionType := "SQL"

	state := newSemanticModelConnectionBindingFakeState()
	state.configure()
	state.emptyListResponses = 1
	state.bindings[bindingKey(workspaceID, semanticModelID, "unrelated", "SQL")] = fabcore.ItemConnection{}

	config := func(connectivityType, connectionID string, includeConnectionID bool) string {
		attributes := map[string]any{
			"workspace_id":      workspaceID,
			"semantic_model_id": semanticModelID,
			"connectivity_type": connectivityType,
			"connection_details": map[string]any{
				"path": connectionPath,
				"type": connectionType,
			},
		}
		if includeConnectionID {
			attributes["connection_id"] = connectionID
		}

		return at.CompileConfig(testResourceHeader, attributes)
	}

	importID := bindingImportID(workspaceID, semanticModelID, connectionPath, connectionType)

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// create and read
		{
			ResourceName: testResourceFQN,
			Config:       config("ShareableCloud", connectionID, true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connection_id", connectionID),
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "ShareableCloud"),
				resource.TestCheckResourceAttr(testResourceFQN, "connection_details.path", connectionPath),
				resource.TestCheckResourceAttr(testResourceFQN, "connection_details.type", connectionType),
				resource.TestCheckResourceAttr(testResourceFQN, "display_name", "Test Connection"),
				resource.TestCheckNoResourceAttr(testResourceFQN, "gateway_id"),
				resource.TestCheckNoResourceAttr(testResourceFQN, "id"),
			),
		},
		// Remove the remote binding and verify Read removes the managed resource.
		{
			PreConfig: func() {
				state.unbind(workspaceID, semanticModelID, connectionPath, connectionType)
			},
			Config: at.CompileConfig(testDataSourceHeader, map[string]any{
				"workspace_id":      workspaceID,
				"semantic_model_id": semanticModelID,
				"connection_details": map[string]any{
					"path": connectionPath,
					"type": connectionType,
				},
			}),
			Check: func(state *terraform.State) error {
				if _, exists := state.RootModule().Resources[testResourceFQN]; exists {
					return errors.New("expected the unbound resource to be removed from state")
				}

				checkDataSource := resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testDataSourceFQN, "connectivity_type", "None"),
					resource.TestCheckNoResourceAttr(testDataSourceFQN, "connection_id"),
				)

				return checkDataSource(state)
			},
		},
		// Recreate the binding after refresh removed it from state.
		{
			ResourceName: testResourceFQN,
			Config:       config("ShareableCloud", connectionID, true),
			Check:        resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "ShareableCloud"),
		},
		// update connection ID and connectivity type
		{
			ResourceName: testResourceFQN,
			Config:       config("VirtualNetworkGateway", updatedConnectionID, true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connection_id", updatedConnectionID),
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "VirtualNetworkGateway"),
				resource.TestCheckResourceAttr(testResourceFQN, "display_name", "Test Connection"),
				resource.TestCheckResourceAttr(testResourceFQN, "gateway_id", fakeConnectionGatewayID),
			),
		},
		// update to automatic connectivity without a connection ID
		{
			ResourceName: testResourceFQN,
			Config:       config("Automatic", "", false),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "Automatic"),
				resource.TestCheckResourceAttr(testResourceFQN, "display_name", "Test Connection"),
				resource.TestCheckNoResourceAttr(testResourceFQN, "gateway_id"),
			),
		},
		// import the binding
		{
			ResourceName:                         testResourceFQN,
			Config:                               config("Automatic", "", false),
			ImportStateId:                        importID,
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "semantic_model_id",
		},
	}))

	binding, ok := state.bindings[bindingKey(workspaceID, semanticModelID, connectionPath, connectionType)]
	if !ok || binding.ConnectivityType == nil || *binding.ConnectivityType != fabcore.ConnectivityTypeNone ||
		binding.ID != nil || binding.DisplayName != nil || binding.GatewayID != nil {
		t.Fatal("expected delete to retain an unbound reference without connection metadata")
	}
}

func TestUnit_SemanticModelConnectionBindingResource_ErrorPaths(t *testing.T) {
	state := newSemanticModelConnectionBindingFakeState()
	state.configure()

	fakes.FakeServer.ServerFactory.SemanticModel.ItemsServer.BindSemanticModelConnection = fakeBindSemanticModelConnectionError()

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - None is reserved for Delete
		{
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      testhelp.RandomUUID(),
				"semantic_model_id": testhelp.RandomUUID(),
				"connectivity_type": "None",
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
			}),
			ExpectError: regexp.MustCompile(`value must be one of:`),
		},
		// error - BindSemanticModelConnection API error
		{
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      testhelp.RandomUUID(),
				"semantic_model_id": testhelp.RandomUUID(),
				"connectivity_type": "ShareableCloud",
				"connection_id":     testhelp.RandomUUID(),
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
			}),
			ExpectError: regexp.MustCompile(`Bind failed`),
		},
		// error - the binding succeeds but the post-write list call fails
		{
			PreConfig: func() {
				fakes.FakeServer.ServerFactory.SemanticModel.ItemsServer.BindSemanticModelConnection = state.bind
				fakes.FakeServer.ServerFactory.Core.ItemsServer.NewListItemConnectionsPager = fakeListItemConnectionsError()
			},
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      testhelp.RandomUUID(),
				"semantic_model_id": testhelp.RandomUUID(),
				"connectivity_type": "ShareableCloud",
				"connection_id":     testhelp.RandomUUID(),
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
			}),
			ExpectError: regexp.MustCompile(`list failed`),
		},
		// error - the new binding does not appear before the create timeout
		{
			PreConfig: func() {
				state.emptyListResponses = 1
				fakes.FakeServer.ServerFactory.SemanticModel.ItemsServer.BindSemanticModelConnection = state.bind
				fakes.FakeServer.ServerFactory.Core.ItemsServer.NewListItemConnectionsPager = state.list
			},
			ResourceName: testResourceFQN,
			Config: at.CompileConfig(testResourceHeader, map[string]any{
				"workspace_id":      testhelp.RandomUUID(),
				"semantic_model_id": testhelp.RandomUUID(),
				"connectivity_type": "ShareableCloud",
				"connection_id":     testhelp.RandomUUID(),
				"connection_details": map[string]any{
					"path": "server;database",
					"type": "SQL",
				},
				"timeouts": map[string]any{
					"create": "1s",
				},
			}),
			ExpectError: regexp.MustCompile(`context deadline exceeded`),
		},
	}))
}

func TestAcc_SemanticModelConnectionBindingResource_CRUD(t *testing.T) {
	const (
		webServer    = "example.com"
		modelAddress = "fabric_semantic_model.binding_test"
		sourcePath   = "https://" + webServer + "/"
		sourceType   = "Web"
	)

	workspaceID := testhelp.WellKnown()["WorkspaceRS"].(map[string]any)["id"].(string)
	shareableCloudConnection := testhelp.WellKnown()["ShareableCloudConnection"].(map[string]any)
	virtualNetworkGatewayConnection := testhelp.WellKnown()["VirtualNetworkGatewayConnection"].(map[string]any)
	modelDefinitionPath := testhelp.GetFixturesDirPath("semantic_model_connection_binding")
	semanticModelDefinitionPath := testhelp.GetFixturesDirPath("semantic_model_tmsl")
	modelDisplayName := testhelp.RandomName()

	modelConfig := fmt.Sprintf(`
resource "fabric_semantic_model" "binding_test" {
  display_name = %q
  workspace_id = %q
  format       = "TMSL"
  definition = {
    "model.bim" = {
      source           = %q
      tokens_delimiter = "<<>>"
      tokens           = { WEB_SERVER = %q }
    }
    "definition.pbism" = {
      source = %q
    }
  }
}
`, modelDisplayName, workspaceID, modelDefinitionPath+"/model.bim.tmpl", webServer, semanticModelDefinitionPath+"/definition.pbism")

	config := func(connectionID, connectivityType string) string {
		return modelConfig + fmt.Sprintf(`
resource "fabric_semantic_model_connection_binding" "test" {
  workspace_id      = %q
  semantic_model_id = fabric_semantic_model.binding_test.id
  connection_id     = %q
  connectivity_type = %q
  connection_details = {
    path = %q
    type = %q
  }
}
`, workspaceID, connectionID, connectivityType, sourcePath, sourceType)
	}

	modelID := func(state *terraform.State) (string, error) {
		model := state.RootModule().Resources[modelAddress]
		if model == nil || model.Primary == nil || model.Primary.Attributes["id"] == "" {
			return "", errors.New("semantic model ID is unavailable in Terraform state")
		}

		return model.Primary.Attributes["id"], nil
	}

	var client atomic.Pointer[fabric.Client]

	testCase := testhelp.NewTestAccCase(t, nil, nil, []resource.TestStep{
		{
			Config: modelConfig,
			Check: func(state *terraform.State) error {
				id, err := modelID(state)
				if err != nil {
					return err
				}

				configuredClient := client.Load()
				if configuredClient == nil {
					return errors.New("configured Fabric client is unavailable")
				}

				items := fabcore.NewClientFactoryWithClient(*configuredClient).NewItemsClient()
				start := time.Now()
				if err := waitForModelConnectionReference(t.Context(), items, workspaceID, id, sourcePath, sourceType); err != nil {
					return err
				}

				t.Logf("New semantic model connection reference is visible before bind after %s", time.Since(start).Round(time.Millisecond))

				return nil
			},
		},
		// Create and read the WorkspaceRS semantic model binding.
		{
			ResourceName: testResourceFQN,
			Config:       config(shareableCloudConnection["id"].(string), "ShareableCloud"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connection_id", shareableCloudConnection["id"].(string)),
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "ShareableCloud"),
				resource.TestCheckResourceAttr(testResourceFQN, "connection_details.path", sourcePath),
				resource.TestCheckResourceAttr(testResourceFQN, "connection_details.type", sourceType),
				resource.TestCheckResourceAttr(testResourceFQN, "display_name", shareableCloudConnection["displayName"].(string)),
				resource.TestCheckNoResourceAttr(testResourceFQN, "gateway_id"),
			),
		},
		// Update the source binding to the existing Virtual Network Gateway connection.
		{
			ResourceName: testResourceFQN,
			Config:       config(virtualNetworkGatewayConnection["id"].(string), "VirtualNetworkGateway"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connection_id", virtualNetworkGatewayConnection["id"].(string)),
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "VirtualNetworkGateway"),
				resource.TestCheckResourceAttr(testResourceFQN, "display_name", virtualNetworkGatewayConnection["displayName"].(string)),
				resource.TestCheckResourceAttr(testResourceFQN, "gateway_id", virtualNetworkGatewayConnection["gatewayId"].(string)),
			),
		},
		{
			ResourceName: testResourceFQN,
			Config:       config(shareableCloudConnection["id"].(string), "ShareableCloud"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceFQN, "connection_id", shareableCloudConnection["id"].(string)),
				resource.TestCheckResourceAttr(testResourceFQN, "connectivity_type", "ShareableCloud"),
				resource.TestCheckNoResourceAttr(testResourceFQN, "gateway_id"),
			),
		},
		// Import the binding using its natural key; final cleanup exercises unbind.
		{
			ResourceName: testResourceFQN,
			Config:       config(shareableCloudConnection["id"].(string), "ShareableCloud"),
			ImportStateIdFunc: func(state *terraform.State) (string, error) {
				id, err := modelID(state)
				if err != nil {
					return "", err
				}

				return bindingImportID(workspaceID, id, sourcePath, sourceType), nil
			},
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "semantic_model_id",
		},
	})
	testCase.ProtoV6ProviderFactories["fabric"] = func() (tfprotov6.ProviderServer, error) {
		return providerserver.NewProtocol6WithError(&bindingReadinessProvider{
			Provider: fabricprovider.New("testAcc"),
			client:   &client,
		})()
	}

	resource.ParallelTest(t, testCase)
}

type bindingReadinessProvider struct {
	provider.Provider

	client *atomic.Pointer[fabric.Client]
}

func (p *bindingReadinessProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	p.Provider.Configure(ctx, req, resp)

	if data, ok := resp.ResourceData.(*pconfig.ProviderData); ok && !resp.Diagnostics.HasError() {
		p.client.Store(data.FabricClient)
	}
}

func waitForModelConnectionReference(ctx context.Context, client *fabcore.ItemsClient, workspaceID, modelID, sourcePath, sourceType string) error {
	const timeout = time.Minute

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	var seen []string

	for {
		connections, err := client.ListItemConnections(ctx, workspaceID, modelID, nil)
		if err != nil {
			return fmt.Errorf("list connection references on new semantic model %s before bind: %w", modelID, err)
		}

		seen = seen[:0]

		for _, connection := range connections {
			details := connection.ConnectionDetails
			if details == nil || details.Path == nil || details.Type == nil {
				return fmt.Errorf("new semantic model %s returned a connection reference without a path or type", modelID)
			}

			if *details.Path == sourcePath && *details.Type == sourceType {
				return nil
			}

			seen = append(seen, fmt.Sprintf("type=%q path=%q", *details.Type, *details.Path))
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for connection reference with type=%q path=%q on new semantic model %s before bind (last listed: %v): %w",
				sourceType, sourcePath, modelID, seen, ctx.Err())
		case <-ticker.C:
		}
	}
}

func bindingImportID(workspaceID, semanticModelID, connectionPath, connectionType string) string {
	encodedPath := base64.RawURLEncoding.EncodeToString([]byte(connectionPath))
	encodedType := base64.RawURLEncoding.EncodeToString([]byte(connectionType))

	return fmt.Sprintf("%s/%s/%s/%s", workspaceID, semanticModelID, encodedPath, encodedType)
}
