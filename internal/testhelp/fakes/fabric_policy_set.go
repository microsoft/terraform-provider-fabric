// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fakes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

type operationsPolicySet struct {
	// createdProperties holds the properties of the policy sets created through the generic Items API, by item ID.
	// The fake server stores those as fabcore.Item, which has no properties.
	createdProperties sync.Map
}

// ConvertItemToEntity implements itemConverter.
func (o *operationsPolicySet) ConvertItemToEntity(item fabcore.Item) fabpolicyset.PolicySet {
	properties := NewRandomPolicySet().Properties

	if created, ok := o.createdProperties.Load(*item.ID); ok {
		if createdProperties, ok := created.(*fabpolicyset.Properties); ok {
			properties = createdProperties
		}
	}

	return fabpolicyset.PolicySet{
		ID:          item.ID,
		DisplayName: item.DisplayName,
		Description: item.Description,
		WorkspaceID: item.WorkspaceID,
		FolderID:    item.FolderID,
		Type:        new(fabpolicyset.ItemTypePolicySet),
		Properties:  properties,
		Tags:        convertItemTags[fabpolicyset.ItemTag](item.Tags),
	}
}

// CreateDefinition implements concreteDefinitionOperations.
func (o *operationsPolicySet) CreateDefinition(data fabpolicyset.CreatePolicySetRequest) *fabpolicyset.Definition {
	return data.Definition
}

// TransformDefinition implements concreteDefinitionOperations.
func (o *operationsPolicySet) TransformDefinition(entity *fabpolicyset.Definition) fabpolicyset.ItemsClientGetPolicySetDefinitionResponse {
	return fabpolicyset.ItemsClientGetPolicySetDefinitionResponse{
		Definition: entity,
	}
}

// UpdateDefinition implements concreteDefinitionOperations.
func (o *operationsPolicySet) UpdateDefinition(_ *fabpolicyset.Definition, data fabpolicyset.UpdatePolicySetDefinitionRequest) *fabpolicyset.Definition {
	return data.Definition
}

// CreateWithParentID implements concreteOperations.
func (o *operationsPolicySet) CreateWithParentID(parentID string, data fabpolicyset.CreatePolicySetRequest) fabpolicyset.PolicySet {
	entity := NewRandomPolicySetWithWorkspace(parentID)
	entity.DisplayName = data.DisplayName
	entity.Description = data.Description
	entity.FolderID = data.FolderID
	entity.Properties = requestedPolicySetProperties(data)

	return entity
}

// Filter implements concreteOperations.
func (o *operationsPolicySet) Filter(entities []fabpolicyset.PolicySet, parentID string) []fabpolicyset.PolicySet {
	ret := make([]fabpolicyset.PolicySet, 0)

	for _, entity := range entities {
		if *entity.WorkspaceID == parentID {
			ret = append(ret, entity)
		}
	}

	return ret
}

// GetID implements concreteOperations.
func (o *operationsPolicySet) GetID(entity fabpolicyset.PolicySet) string {
	return generateID(*entity.WorkspaceID, *entity.ID)
}

// TransformCreate implements concreteOperations.
func (o *operationsPolicySet) TransformCreate(entity fabpolicyset.PolicySet) fabpolicyset.ItemsClientCreatePolicySetResponse {
	return fabpolicyset.ItemsClientCreatePolicySetResponse{
		PolicySet: entity,
	}
}

// TransformGet implements concreteOperations.
func (o *operationsPolicySet) TransformGet(entity fabpolicyset.PolicySet) fabpolicyset.ItemsClientGetPolicySetResponse {
	return fabpolicyset.ItemsClientGetPolicySetResponse{
		PolicySet: entity,
	}
}

// TransformList implements concreteOperations.
func (o *operationsPolicySet) TransformList(entities []fabpolicyset.PolicySet) fabpolicyset.ItemsClientListPolicySetsResponse {
	return fabpolicyset.ItemsClientListPolicySetsResponse{
		Value: entities,
	}
}

// TransformUpdate implements concreteOperations.
func (o *operationsPolicySet) TransformUpdate(entity fabpolicyset.PolicySet) fabpolicyset.ItemsClientUpdatePolicySetResponse {
	return fabpolicyset.ItemsClientUpdatePolicySetResponse{
		PolicySet: entity,
	}
}

// Update implements concreteOperations.
func (o *operationsPolicySet) Update(base fabpolicyset.PolicySet, data fabpolicyset.UpdatePolicySetRequest) fabpolicyset.PolicySet {
	base.Description = data.Description
	base.DisplayName = data.DisplayName

	return base
}

// Validate implements concreteOperations.
func (o *operationsPolicySet) Validate(newEntity fabpolicyset.PolicySet, existing []fabpolicyset.PolicySet) (int, error) {
	if newEntity.Properties == nil {
		return invalidPolicySetRequest()
	}

	for _, entity := range existing {
		if *entity.DisplayName == *newEntity.DisplayName {
			return http.StatusConflict, fabfake.SetResponseError(http.StatusConflict, fabcore.ErrItem.ItemDisplayNameAlreadyInUse.Error(), fabcore.ErrItem.ItemDisplayNameAlreadyInUse.Error())
		}
	}

	return http.StatusCreated, nil
}

// operationsPolicySetItem creates policy sets through the generic Items API, which is what the resource calls.
type operationsPolicySetItem struct {
	operationsItem

	policySets *operationsPolicySet
}

// CreateWithParentID implements concreteOperations.
func (o *operationsPolicySetItem) CreateWithParentID(parentID string, data fabcore.CreateItemRequest) fabcore.Item {
	entity := o.operationsItem.CreateWithParentID(parentID, data)

	content, err := json.Marshal(data)
	if err != nil {
		panic("Create item request cannot be encoded: " + err.Error()) // lintignore:R009
	}

	var request fabpolicyset.CreatePolicySetRequest

	err = json.Unmarshal(content, &request)
	if err != nil {
		panic("Create item request is not a policy set request: " + err.Error()) // lintignore:R009
	}

	if properties := requestedPolicySetProperties(request); properties != nil {
		o.policySets.createdProperties.Store(*entity.ID, properties)
	}

	return entity
}

// Validate implements concreteOperations.
func (o *operationsPolicySetItem) Validate(newEntity fabcore.Item, existing []fabcore.Item) (int, error) {
	if _, ok := o.policySets.createdProperties.Load(*newEntity.ID); !ok {
		return invalidPolicySetRequest()
	}

	return o.operationsItem.Validate(newEntity, existing)
}

// requestedPolicySetProperties returns the properties of a policy set created with the given request:
// the requested scope type, without a scope ID, and not active.
// It returns nil when the request has no scope, or when its definition is not in the Beta format.
func requestedPolicySetProperties(data fabpolicyset.CreatePolicySetRequest) *fabpolicyset.Properties {
	var scope *fabpolicyset.PolicyScope

	switch {
	case data.CreationPayload != nil:
		scope = data.CreationPayload.Scope
	case data.Definition != nil && data.Definition.Format != nil && *data.Definition.Format == fabpolicyset.DefinitionFormatBeta:
		scope = policySetDefinitionScope(*data.Definition)
	default:
		return nil
	}

	if scope == nil || scope.Type == nil {
		return nil
	}

	return &fabpolicyset.Properties{
		Scope:  &fabpolicyset.PolicyScope{Type: scope.Type},
		Status: new(fabpolicyset.PolicyStatusInactive),
	}
}

func policySetDefinitionScope(definition fabpolicyset.Definition) *fabpolicyset.PolicyScope {
	for _, part := range definition.Parts {
		if part.Path == nil || *part.Path != "policySet.json" || part.Payload == nil {
			continue
		}

		content, err := base64.StdEncoding.DecodeString(*part.Payload)
		if err != nil {
			return nil
		}

		var policySet struct {
			Properties fabpolicyset.Properties `json:"properties"`
		}

		err = json.Unmarshal(content, &policySet)
		if err != nil {
			return nil
		}

		return policySet.Properties.Scope
	}

	return nil
}

func invalidPolicySetRequest() (int, error) {
	return http.StatusBadRequest, fabfake.SetResponseError(
		http.StatusBadRequest,
		"InvalidInput",
		"A policy set needs a scope in creationPayload, or a definition in the Beta format with a scope",
	)
}

func configurePolicySet(server *fakeServer) fabpolicyset.PolicySet {
	type concreteEntityOperations interface {
		parentIDOperations[
			fabpolicyset.PolicySet,
			fabpolicyset.ItemsClientGetPolicySetResponse,
			fabpolicyset.ItemsClientUpdatePolicySetResponse,
			fabpolicyset.ItemsClientCreatePolicySetResponse,
			fabpolicyset.ItemsClientListPolicySetsResponse,
			fabpolicyset.CreatePolicySetRequest,
			fabpolicyset.UpdatePolicySetRequest]
	}

	type concreteDefinitionOperations interface {
		definitionOperations[
			fabpolicyset.Definition,
			fabpolicyset.CreatePolicySetRequest,
			fabpolicyset.UpdatePolicySetDefinitionRequest,
			fabpolicyset.ItemsClientGetPolicySetDefinitionResponse,
			fabpolicyset.ItemsClientUpdatePolicySetDefinitionResponse]
	}

	operations := &operationsPolicySet{}

	var entityOperations concreteEntityOperations = operations

	var definitionOperations concreteDefinitionOperations = operations

	var converter itemConverter[fabpolicyset.PolicySet] = operations

	handler := newTypedHandlerWithConverter(server, entityOperations, converter)

	configureEntityWithParentID(
		handler,
		entityOperations,
		&server.ServerFactory.Policy.ItemsServer.GetPolicySet,
		&server.ServerFactory.Policy.ItemsServer.UpdatePolicySet,
		&server.ServerFactory.Policy.ItemsServer.BeginCreatePolicySet,
		&server.ServerFactory.Policy.ItemsServer.NewListPolicySetsPager,
		&server.ServerFactory.Policy.ItemsServer.DeletePolicySet,
	)

	configureDefinitions(
		handler,
		entityOperations,
		definitionOperations,
		&server.ServerFactory.Policy.ItemsServer.BeginCreatePolicySet,
		&server.ServerFactory.Policy.ItemsServer.BeginGetPolicySetDefinition,
		&server.ServerFactory.Policy.ItemsServer.BeginUpdatePolicySetDefinition,
	)

	server.ServerFactory.Core.ItemsServer.BeginCreateItem = fakeCreatePolicySetItem(server, operations)

	return fabpolicyset.PolicySet{}
}

// fakeCreatePolicySetItem handles policy sets in the generic Items API and passes other item types to the current handler.
func fakeCreatePolicySetItem(
	server *fakeServer,
	policySets *operationsPolicySet,
) func(ctx context.Context, workspaceID string, createItemRequest fabcore.CreateItemRequest, options *fabcore.ItemsClientBeginCreateItemOptions) (resp azfake.PollerResponder[fabcore.ItemsClientCreateItemResponse], errResp azfake.ErrorResponder) {
	operations := &operationsPolicySetItem{policySets: policySets}
	createItem := server.ServerFactory.Core.ItemsServer.BeginCreateItem
	createPolicySetItem := createItem

	handleCreateLROWithDefinitions(
		newTypedHandler(server, operations),
		operations,
		operations,
		operations,
		operations,
		&createPolicySetItem,
	)

	return func(ctx context.Context, workspaceID string, createItemRequest fabcore.CreateItemRequest, options *fabcore.ItemsClientBeginCreateItemOptions) (azfake.PollerResponder[fabcore.ItemsClientCreateItemResponse], azfake.ErrorResponder) {
		if *createItemRequest.Type == fabcore.ItemTypePolicySet {
			return createPolicySetItem(ctx, workspaceID, createItemRequest, options)
		}

		return createItem(ctx, workspaceID, createItemRequest, options)
	}
}

func NewRandomPolicySet() fabpolicyset.PolicySet {
	return fabpolicyset.PolicySet{
		ID:          new(testhelp.RandomUUID()),
		DisplayName: new(testhelp.RandomName()),
		Description: new(testhelp.RandomName()),
		WorkspaceID: new(testhelp.RandomUUID()),
		FolderID:    new(testhelp.RandomUUID()),
		Type:        new(fabpolicyset.ItemTypePolicySet),
		Properties: &fabpolicyset.Properties{
			Scope: &fabpolicyset.PolicyScope{
				ID:   new(testhelp.RandomUUID()),
				Type: new(fabpolicyset.ScopeTypeCapacity),
			},
			Status: new(fabpolicyset.PolicyStatusActive),
		},
	}
}

func NewRandomPolicySetWithWorkspace(workspaceID string) fabpolicyset.PolicySet {
	result := NewRandomPolicySet()
	result.WorkspaceID = &workspaceID

	return result
}

func NewRandomPolicySetDefinition() fabpolicyset.Definition {
	defPart := fabpolicyset.DefinitionPart{
		PayloadType: new(fabpolicyset.PayloadTypeInlineBase64),
		Path:        new("policySet.json"),
		Payload: new(
			base64.StdEncoding.EncodeToString([]byte(
				`{"$schema":"https://developer.microsoft.com/json-schemas/fabric/item/policySet/definition/1.0.0/schema.json","properties":{"scope":{"type":"Capacity"}},"policyRules":[]}`,
			)),
		),
	}

	defParts := make([]fabpolicyset.DefinitionPart, 0, 1)

	defParts = append(defParts, defPart)

	return fabpolicyset.Definition{
		Format: new(fabpolicyset.DefinitionFormatBeta),
		Parts:  defParts,
	}
}
