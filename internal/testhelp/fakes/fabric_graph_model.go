// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fakes

import (
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabgraphmodel "github.com/microsoft/fabric-sdk-go/fabric/graphmodel"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

type operationsGraphModel struct{}

// CreateDefinition implements concreteDefinitionOperations.
func (o *operationsGraphModel) CreateDefinition(data fabgraphmodel.CreateGraphModelRequest) *fabgraphmodel.PublicDefinition {
	return data.Definition
}

// TransformDefinition implements concreteDefinitionOperations.
func (o *operationsGraphModel) TransformDefinition(entity *fabgraphmodel.PublicDefinition) fabgraphmodel.ItemsClientGetGraphModelDefinitionResponse {
	return fabgraphmodel.ItemsClientGetGraphModelDefinitionResponse{
		Definition: entity,
	}
}

// UpdateDefinition implements concreteDefinitionOperations.
func (o *operationsGraphModel) UpdateDefinition(_ *fabgraphmodel.PublicDefinition, data fabgraphmodel.UpdateGraphModelDefinitionRequest) *fabgraphmodel.PublicDefinition {
	return data.Definition
}

// CreateWithParentID implements concreteOperations.
func (o *operationsGraphModel) CreateWithParentID(parentID string, data fabgraphmodel.CreateGraphModelRequest) fabgraphmodel.GraphModel {
	entity := NewRandomGraphModelWithWorkspace(parentID)
	entity.DisplayName = data.DisplayName
	entity.Description = data.Description
	entity.FolderID = data.FolderID

	return entity
}

// Filter implements concreteOperations.
func (o *operationsGraphModel) Filter(entities []fabgraphmodel.GraphModel, parentID string) []fabgraphmodel.GraphModel {
	ret := make([]fabgraphmodel.GraphModel, 0)

	for _, entity := range entities {
		if *entity.WorkspaceID == parentID {
			ret = append(ret, entity)
		}
	}

	return ret
}

// GetID implements concreteOperations.
func (o *operationsGraphModel) GetID(entity fabgraphmodel.GraphModel) string {
	return generateID(*entity.WorkspaceID, *entity.ID)
}

// TransformCreate implements concreteOperations.
func (o *operationsGraphModel) TransformCreate(entity fabgraphmodel.GraphModel) fabgraphmodel.ItemsClientCreateGraphModelResponse {
	return fabgraphmodel.ItemsClientCreateGraphModelResponse{
		GraphModel: entity,
	}
}

// TransformGet implements concreteOperations.
func (o *operationsGraphModel) TransformGet(entity fabgraphmodel.GraphModel) fabgraphmodel.ItemsClientGetGraphModelResponse {
	return fabgraphmodel.ItemsClientGetGraphModelResponse{
		GraphModel: entity,
	}
}

// TransformList implements concreteOperations.
func (o *operationsGraphModel) TransformList(entities []fabgraphmodel.GraphModel) fabgraphmodel.ItemsClientListGraphModelsResponse {
	return fabgraphmodel.ItemsClientListGraphModelsResponse{
		Value: entities,
	}
}

// TransformUpdate implements concreteOperations.
func (o *operationsGraphModel) TransformUpdate(entity fabgraphmodel.GraphModel) fabgraphmodel.ItemsClientUpdateGraphModelResponse {
	return fabgraphmodel.ItemsClientUpdateGraphModelResponse{
		GraphModel: entity,
	}
}

// Update implements concreteOperations.
func (o *operationsGraphModel) Update(base fabgraphmodel.GraphModel, data fabgraphmodel.UpdateGraphModelRequest) fabgraphmodel.GraphModel {
	base.Description = data.Description
	base.DisplayName = data.DisplayName

	return base
}

// Validate implements concreteOperations.
func (o *operationsGraphModel) Validate(newEntity fabgraphmodel.GraphModel, existing []fabgraphmodel.GraphModel) (int, error) {
	for _, entity := range existing {
		if *entity.DisplayName == *newEntity.DisplayName {
			return http.StatusConflict, fabfake.SetResponseError(http.StatusConflict, fabcore.ErrItem.ItemDisplayNameAlreadyInUse.Error(), fabcore.ErrItem.ItemDisplayNameAlreadyInUse.Error())
		}
	}

	return http.StatusCreated, nil
}

func configureGraphModel(server *fakeServer) fabgraphmodel.GraphModel {
	type concreteEntityOperations interface {
		parentIDOperations[
			fabgraphmodel.GraphModel,
			fabgraphmodel.ItemsClientGetGraphModelResponse,
			fabgraphmodel.ItemsClientUpdateGraphModelResponse,
			fabgraphmodel.ItemsClientCreateGraphModelResponse,
			fabgraphmodel.ItemsClientListGraphModelsResponse,
			fabgraphmodel.CreateGraphModelRequest,
			fabgraphmodel.UpdateGraphModelRequest]
	}
	type concreteDefinitionOperations interface {
		definitionOperations[
			fabgraphmodel.PublicDefinition,
			fabgraphmodel.CreateGraphModelRequest,
			fabgraphmodel.UpdateGraphModelDefinitionRequest,
			fabgraphmodel.ItemsClientGetGraphModelDefinitionResponse,
			fabgraphmodel.ItemsClientUpdateGraphModelDefinitionResponse]
	}

	var entityOperations concreteEntityOperations = &operationsGraphModel{}
	var definitionOperations concreteDefinitionOperations = &operationsGraphModel{}

	handler := newTypedHandler(server, entityOperations)

	configureEntityWithParentID(
		handler,
		entityOperations,
		&server.ServerFactory.GraphModel.ItemsServer.GetGraphModel,
		&server.ServerFactory.GraphModel.ItemsServer.UpdateGraphModel,
		&server.ServerFactory.GraphModel.ItemsServer.BeginCreateGraphModel,
		&server.ServerFactory.GraphModel.ItemsServer.NewListGraphModelsPager,
		&server.ServerFactory.GraphModel.ItemsServer.DeleteGraphModel,
	)
	configureDefinitions(
		handler,
		entityOperations,
		definitionOperations,
		&server.ServerFactory.GraphModel.ItemsServer.BeginCreateGraphModel,
		&server.ServerFactory.GraphModel.ItemsServer.BeginGetGraphModelDefinition,
		&server.ServerFactory.GraphModel.ItemsServer.BeginUpdateGraphModelDefinition,
	)

	return fabgraphmodel.GraphModel{}
}

func NewRandomGraphModel() fabgraphmodel.GraphModel {
	return fabgraphmodel.GraphModel{
		ID:          new(testhelp.RandomUUID()),
		DisplayName: new(testhelp.RandomName()),
		Description: new(testhelp.RandomName()),
		WorkspaceID: new(testhelp.RandomUUID()),
		FolderID:    new(testhelp.RandomUUID()),
		Type:        to.Ptr(fabgraphmodel.ItemTypeGraphModel),
	}
}

func NewRandomGraphModelWithWorkspace(workspaceID string) fabgraphmodel.GraphModel {
	result := NewRandomGraphModel()
	result.WorkspaceID = &workspaceID

	return result
}

func NewRandomGraphModelDefinition() fabgraphmodel.PublicDefinition {
	defPart := fabgraphmodel.PublicDefinitionPart{
		PayloadType: to.Ptr(fabgraphmodel.PayloadTypeInlineBase64),
		Path:        new("graphType.json"),
		Payload: new(
			"eyJjb250ZW50IjoiSGVsbG8gV29ybGQifQ==", // {"content":"Hello World"} in base64
		),
	}

	defParts := make([]fabgraphmodel.PublicDefinitionPart, 0, 1)

	defParts = append(defParts, defPart)

	return fabgraphmodel.PublicDefinition{
		Parts: defParts,
	}
}
