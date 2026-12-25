// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fakes

import (
	"context"
	"encoding/json"
	"net/http"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

type operationsPolicySet struct {
	// createdProperties holds the properties of the policy sets created through the generic Items API, by item ID.
	// The fake server stores those as fabcore.Item, which has no properties.
	createdProperties map[string]*fabpolicyset.Properties
}

// ConvertItemToEntity implements itemConverter.
func (o *operationsPolicySet) ConvertItemToEntity(item fabcore.Item) fabpolicyset.PolicySet {
	properties, ok := o.createdProperties[*item.ID]
	if !ok {
		properties = NewRandomPolicySet().Properties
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

// CreateWithParentID implements concreteOperations.
func (o *operationsPolicySet) CreateWithParentID(parentID string, data fabpolicyset.CreatePolicySetRequest) fabpolicyset.PolicySet {
	entity := NewRandomPolicySetWithWorkspace(parentID)
	entity.DisplayName = data.DisplayName
	entity.Description = data.Description
	entity.FolderID = data.FolderID
	entity.Properties = newPolicySetProperties(data.CreationPayload)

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
		return policySetScopeRequired()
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

	var creationPayload *fabpolicyset.CreationPayload

	content, err := json.Marshal(data.CreationPayload)
	if err == nil {
		err = json.Unmarshal(content, &creationPayload)
	}

	if err != nil {
		panic("Unexpected policy set creation payload: " + err.Error()) // lintignore:R009
	}

	o.policySets.createdProperties[*entity.ID] = newPolicySetProperties(creationPayload)

	return entity
}

// Validate implements concreteOperations.
func (o *operationsPolicySetItem) Validate(newEntity fabcore.Item, existing []fabcore.Item) (int, error) {
	if o.policySets.createdProperties[*newEntity.ID] == nil {
		return policySetScopeRequired()
	}

	return o.operationsItem.Validate(newEntity, existing)
}

// newPolicySetProperties returns the properties of a new policy set, or nil when the payload has no scope type.
// As in the live API, a new policy set is inactive and has no scope ID.
func newPolicySetProperties(creationPayload *fabpolicyset.CreationPayload) *fabpolicyset.Properties {
	if creationPayload == nil || creationPayload.Scope == nil || creationPayload.Scope.Type == nil {
		return nil
	}

	return &fabpolicyset.Properties{
		Scope:  &fabpolicyset.PolicyScope{Type: creationPayload.Scope.Type},
		Status: new(fabpolicyset.PolicyStatusInactive),
	}
}

func policySetScopeRequired() (int, error) {
	return http.StatusBadRequest, fabfake.SetResponseError(http.StatusBadRequest, "InvalidInput", "PolicySet WorkloadPayload is required")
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

	operations := &operationsPolicySet{createdProperties: make(map[string]*fabpolicyset.Properties)}

	var entityOperations concreteEntityOperations = operations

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

	handleCreateLRO(newTypedHandler(server, operations), operations, operations, operations, &createPolicySetItem)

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
