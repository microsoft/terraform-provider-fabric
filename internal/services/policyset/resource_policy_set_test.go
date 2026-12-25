// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policyset_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/params"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/transforms"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testResourceItemFQN, testResourceItemHeader = testhelp.TFResource(common.ProviderTypeName, itemTypeInfo.Type, "test")

var testHelperLocals = at.CompileLocalsConfig(map[string]any{
	"path": testhelp.GetFixturesDirPath("policy_set"),
})

func testHelperConfiguration(scopeType string) map[string]any {
	return map[string]any{
		"scope": map[string]any{
			"type": scopeType,
		},
	}
}

func testHelperDefinition(ruleName, itemType string) map[string]any {
	return map[string]any{
		`"policySet.json"`: map[string]any{
			"source": "${local.path}/policySet.json.tmpl",
			"tokens": map[string]any{
				"RULE_NAME": ruleName,
				"ITEM_TYPE": itemType,
			},
		},
	}
}

func testHelperConfig(attributes map[string]any) string {
	return at.JoinConfigs(testHelperLocals, at.CompileConfig(testResourceItemHeader, attributes))
}

func testHelperExpectAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(testResourceItemFQN, action),
		},
	}
}

// policySetDefinition and its nested types have every field of the published policySet.json schema 1.0.0 that the fixtures use.
type policySetDefinition struct {
	Schema      string                        `json:"$schema"`
	Properties  policySetDefinitionProperties `json:"properties"`
	PolicyRules []policySetDefinitionRule     `json:"policyRules"`
}

type policySetDefinitionProperties struct {
	Scope policySetDefinitionType `json:"scope"`
}

type policySetDefinitionRule struct {
	DisplayName string                         `json:"displayName"`
	Description string                         `json:"description"`
	Policy      string                         `json:"policy"`
	Conditions  []policySetDefinitionCondition `json:"conditions"`
	Effects     []policySetDefinitionType      `json:"effects"`
}

type policySetDefinitionCondition struct {
	Type           string                       `json:"type"`
	TargetProperty string                       `json:"targetProperty"`
	Predicate      policySetDefinitionPredicate `json:"predicate"`
}

type policySetDefinitionPredicate struct {
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// policySetDefinitionType is the shape of both the scope and the effects.
type policySetDefinitionType struct {
	Type string `json:"type"`
}

func TestUnit_PolicySetDefinitionTemplates(t *testing.T) {
	tokens := map[string]string{"RULE_NAME": "Allow warehouse items", "ITEM_TYPE": "Warehouse"}

	tests := []struct {
		name            string
		source          string
		processingMode  string
		tokens          map[string]string
		parameters      []*params.ParametersModel
		tokensDelimiter string
	}{
		{
			name:            "Go template",
			source:          "policySet.json.tmpl",
			processingMode:  transforms.ProcessingModeGoTemplate,
			tokens:          tokens,
			tokensDelimiter: transforms.TokensDelimiterCurlyBraces,
		},
		{
			name:            "custom Go template delimiter",
			source:          "policySet-custom-delimiter.json.tmpl",
			processingMode:  transforms.ProcessingModeGoTemplate,
			tokens:          tokens,
			tokensDelimiter: "<<>>",
		},
		{
			name:           "parameters",
			source:         "policySet.json",
			processingMode: transforms.ProcessingModeParameters,
			parameters: []*params.ParametersModel{
				{
					Type:  types.StringValue(transforms.ParameterTypeJSONPathReplace),
					Find:  types.StringValue("$.policyRules[0].displayName"),
					Value: types.StringValue("Allow warehouse items"),
				},
				{
					Type:  types.StringValue(transforms.ParameterTypeTextReplace),
					Find:  types.StringValue("Lakehouse"),
					Value: types.StringValue("Warehouse"),
				},
			},
			tokensDelimiter: transforms.TokensDelimiterCurlyBraces,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload, _, diags := transforms.SourceFileToPayload(
				testhelp.GetFixturesDirPath("policy_set", test.source),
				test.processingMode,
				test.tokens,
				test.parameters,
				test.tokensDelimiter,
			)
			if diags.HasError() {
				t.Fatalf("unexpected template processing diagnostics: %v", diags)
			}

			content, err := transforms.Base64Decode(payload)
			if err != nil {
				t.Fatalf("failed to decode definition payload: %v", err)
			}

			var definition policySetDefinition

			decoder := json.NewDecoder(strings.NewReader(content))
			decoder.DisallowUnknownFields()

			err = decoder.Decode(&definition)
			if err != nil {
				t.Fatalf("failed to decode Policy Set definition: %v", err)
			}

			if definition.Properties.Scope.Type != "Capacity" {
				t.Errorf("unexpected scope type: got %q, want %q", definition.Properties.Scope.Type, "Capacity")
			}

			if len(definition.PolicyRules) != 1 || len(definition.PolicyRules[0].Conditions) != 1 {
				t.Fatalf("expected one policy rule with one condition, got: %s", content)
			}

			rule := definition.PolicyRules[0]
			if rule.DisplayName != "Allow warehouse items" {
				t.Errorf("unexpected rule display name: got %q, want %q", rule.DisplayName, "Allow warehouse items")
			}

			if got := strings.Join(rule.Conditions[0].Predicate.Values, ","); got != "Notebook,Warehouse" {
				t.Errorf("unexpected predicate values: got %q, want %q", got, "Notebook,Warehouse")
			}
		})
	}
}

func TestUnit_PolicySetResource_Attributes(t *testing.T) {
	definition := testHelperDefinition("Allow engineering items", "Lakehouse")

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
		// error - neither configuration nor definition
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
			}),
			ExpectError: regexp.MustCompile(`Exactly one of these attributes must be configured:\s*\[configuration,definition\]`),
		},
		// error - both configuration and definition
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":  "00000000-0000-0000-0000-000000000000",
				"display_name":  "test",
				"configuration": testHelperConfiguration("Capacity"),
				"format":        "Beta",
				"definition":    definition,
			}),
			ExpectError: regexp.MustCompile(common.ErrorAttComboInvalid),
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
		// error - format - missing
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
				"definition":   definition,
			}),
			ExpectError: regexp.MustCompile(`Invalid configuration for attribute format`),
		},
		// error - format - invalid value
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
				"format":       "Default",
				"definition":   definition,
			}),
			ExpectError: regexp.MustCompile(`Attribute format value must be one of`),
		},
		// error - definition - invalid path key
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
				"format":       "Beta",
				"definition": map[string]any{
					`".platform"`: map[string]any{
						"source": "${local.path}/policySet.json",
					},
				},
			}),
			ExpectError: regexp.MustCompile(`Invalid value ".platform"`),
		},
		// error - definition - empty map
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": "00000000-0000-0000-0000-000000000000",
				"display_name": "test",
				"format":       "Beta",
				"definition":   map[string]any{},
			}),
			ExpectError: regexp.MustCompile(`Attribute definition map must contain at least 1 elements`),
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

// TestUnit_PolicySetResource_ImportState_Plan checks the documented plans for an imported policy set:
// adding `definition` updates it in place, and adding `configuration` replaces it.
func TestUnit_PolicySetResource_ImportState_Plan(t *testing.T) {
	tests := map[string]struct {
		attributes map[string]any
		action     plancheck.ResourceActionType
	}{
		"definition": {
			attributes: map[string]any{
				"format":     "Beta",
				"definition": testHelperDefinition("Allow engineering items", "Lakehouse"),
			},
			action: plancheck.ResourceActionUpdate,
		},
		"configuration": {
			attributes: map[string]any{
				"configuration": testHelperConfiguration("Capacity"),
			},
			action: plancheck.ResourceActionReplace,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			entity := fakes.NewRandomItem(fabricItemType)

			fakes.FakeServer.Upsert(entity)

			test.attributes["workspace_id"] = *entity.WorkspaceID
			test.attributes["display_name"] = *entity.DisplayName
			test.attributes["description"] = *entity.Description
			test.attributes["folder_id"] = *entity.FolderID
			config := testHelperConfig(test.attributes)

			resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
				{
					ResourceName:       testResourceItemFQN,
					Config:             config,
					ImportStateId:      fmt.Sprintf("%s/%s", *entity.WorkspaceID, *entity.ID),
					ImportState:        true,
					ImportStatePersist: true,
				},
				{
					ResourceName:     testResourceItemFQN,
					Config:           config,
					ConfigPlanChecks: testHelperExpectAction(test.action),
				},
			}))
		})
	}
}

func TestUnit_PolicySetResource_CRUD_Configuration(t *testing.T) {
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
		// Move from configuration to definition, which replaces the item, and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": *entityBefore.WorkspaceID,
				"display_name": *entityAfter.DisplayName,
				"description":  *entityAfter.Description,
				"folder_id":    *entityAfter.FolderID,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow engineering items", "Lakehouse"),
				"tags":         []string{tag2ID},
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionReplace),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(testResourceItemFQN, "configuration.scope.type"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
		// Delete testing automatically occurs in TestCase
	}))
}

func TestUnit_PolicySetResource_CRUD_Definition(t *testing.T) {
	workspaceID := testhelp.RandomUUID()
	entityBefore := fakes.NewRandomPolicySetWithWorkspace(workspaceID)
	entityAfter := fakes.NewRandomPolicySetWithWorkspace(workspaceID)

	var definitionUpdates []fabcore.ItemDefinition

	factory := fakes.NewFakeServer().ServerFactory
	items := &factory.Core.ItemsServer
	updateItemDefinition := items.BeginUpdateItemDefinition
	items.BeginUpdateItemDefinition = func(ctx context.Context, workspaceID, itemID string, req fabcore.UpdateItemDefinitionRequest, opts *fabcore.ItemsClientBeginUpdateItemDefinitionOptions) (azfake.PollerResponder[fabcore.ItemsClientUpdateItemDefinitionResponse], azfake.ErrorResponder) {
		definitionUpdates = append(definitionUpdates, *req.Definition)

		return updateItemDefinition(ctx, workspaceID, itemID, req, opts)
	}

	// checkDefinitionUpdates checks how many definition updates were sent, and what the last one contains.
	checkDefinitionUpdates := func(count int, contents ...string) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			if len(definitionUpdates) != count {
				return fmt.Errorf("unexpected number of definition updates: got %d, want %d", len(definitionUpdates), count)
			}

			if count == 0 {
				return nil
			}

			definition := definitionUpdates[count-1]
			if definition.Format == nil || *definition.Format != "Beta" {
				return errors.New("expected the definition update to have the Beta format")
			}

			if len(definition.Parts) != 1 || *definition.Parts[0].Path != "policySet.json" {
				return errors.New("expected the definition update to have only policySet.json")
			}

			payload, err := transforms.Base64Decode(*definition.Parts[0].Payload)
			if err != nil {
				return err
			}

			for _, content := range contents {
				if !strings.Contains(payload, content) {
					return fmt.Errorf("expected the definition update to contain %q, got: %s", content, payload)
				}
			}

			return nil
		}
	}

	resource.Test(t, testhelp.NewTestUnitCase(t, &testResourceItemFQN, factory, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": *entityBefore.WorkspaceID,
				"display_name": *entityBefore.DisplayName,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow engineering items", "Lakehouse"),
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityBefore.DisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "format", "Beta"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "true"),
				resource.TestCheckResourceAttrSet(testResourceItemFQN, "definition.policySet.json.source_content_sha256"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
				checkDefinitionUpdates(0),
			),
		},
		// Update definition content only and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": *entityBefore.WorkspaceID,
				"display_name": *entityBefore.DisplayName,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow warehouse items", "Warehouse"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityBefore.DisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				checkDefinitionUpdates(1, "Allow warehouse items", `"Warehouse"`),
			),
		},
		// Update display name and description only and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": *entityBefore.WorkspaceID,
				"display_name": *entityAfter.DisplayName,
				"description":  *entityAfter.Description,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow warehouse items", "Warehouse"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "display_name", entityAfter.DisplayName),
				resource.TestCheckResourceAttrPtr(testResourceItemFQN, "description", entityAfter.Description),
				checkDefinitionUpdates(1),
			),
		},
		// Change the scope in the definition content, which does not replace the item, and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": *entityBefore.WorkspaceID,
				"display_name": *entityAfter.DisplayName,
				"description":  *entityAfter.Description,
				"format":       "Beta",
				"definition": map[string]any{
					`"policySet.json"`: map[string]any{
						"source":          "${local.path}/policySet.json",
						"processing_mode": "Parameters",
						"parameters": []map[string]any{
							{
								"type":  "JsonPathReplace",
								"find":  "$.properties.scope.type",
								"value": "Tenant",
							},
						},
					},
				},
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check:            checkDefinitionUpdates(2, `"Tenant"`),
		},
		// Disable definition update, change definition content and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id":              *entityBefore.WorkspaceID,
				"display_name":              *entityAfter.DisplayName,
				"description":               *entityAfter.Description,
				"format":                    "Beta",
				"definition_update_enabled": false,
				"definition":                testHelperDefinition("Allow engineering items", "Lakehouse"),
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "false"),
				checkDefinitionUpdates(2),
			),
		},
		// Delete testing automatically occurs in TestCase
	}))
}

func TestAcc_PolicySetConfigurationResource_CRUD(t *testing.T) {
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
	},
	))
}

func TestAcc_PolicySetDefinitionResource_CRUD(t *testing.T) {
	workspace := testhelp.WellKnown()["WorkspaceRS"].(map[string]any)
	workspaceID := workspace["id"].(string)

	entityCreateDisplayName := testhelp.RandomName()
	entityUpdateDisplayName := testhelp.RandomName()
	entityUpdateDescription := testhelp.RandomName()

	resource.Test(t, testhelp.NewTestAccCase(t, &testResourceItemFQN, nil, []resource.TestStep{
		// Create and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": workspaceID,
				"display_name": entityCreateDisplayName,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow engineering items", "Lakehouse"),
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityCreateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", ""),
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "true"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.status", "Inactive"),
			),
		},
		// Update definition content only and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": workspaceID,
				"display_name": entityCreateDisplayName,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow warehouse items", "Warehouse"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityCreateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "definition_update_enabled", "true"),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
			),
		},
		// Update display name, description and Read
		{
			ResourceName: testResourceItemFQN,
			Config: testHelperConfig(map[string]any{
				"workspace_id": workspaceID,
				"display_name": entityUpdateDisplayName,
				"description":  entityUpdateDescription,
				"format":       "Beta",
				"definition":   testHelperDefinition("Allow warehouse items", "Warehouse"),
			}),
			ConfigPlanChecks: testHelperExpectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(testResourceItemFQN, "display_name", entityUpdateDisplayName),
				resource.TestCheckResourceAttr(testResourceItemFQN, "description", entityUpdateDescription),
				resource.TestCheckResourceAttr(testResourceItemFQN, "properties.scope.type", "Capacity"),
			),
		},
	},
	))
}
