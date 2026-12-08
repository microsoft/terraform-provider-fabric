// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fakes

import (
	"reflect"

	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
)

var FakeServer = NewFakeServer()

// Server is a fake server that can be used to test the provider.
type fakeServer struct {
	ServerFactory *fabfake.ServerFactory
	elements      []any
	definitions   map[string]any
	types         []reflect.Type
}

// NewFakeServer creates a new fake server.
func NewFakeServer() *fakeServer { //revive:disable-line:unexported-return
	server := &fakeServer{
		ServerFactory: &fabfake.ServerFactory{},
		elements:      make([]any, 0),
		definitions:   make(map[string]any),
		types:         make([]reflect.Type, 0),
	}

	// Register entities.
	handleEntity(server, configureItem)
	handleEntity(server, configureCapacity)
	handleEntity(server, configureShareableCloudConnection)
	handleEntity(server, configureVirtualNetworkGatewayConnection)
	handleEntity(server, configurePersonalCloudConnection)
	handleEntity(server, configureOnPremisesGatewayConnection)
	handleEntity(server, configureOnPremisesGatewayPersonalConnection)
	handleEntity(server, configureStreamingVirtualNetworkGatewayConnection)
	handleEntity(server, configureBaseConnection)
	handleEntity(server, configureDataPipeline)
	handleEntity(server, configureDeploymentPipeline)
	handleEntity(server, configureDigitalTwinBuilderFlow)
	handleEntity(server, configureDomain)
	handleEntity(server, configureEventhouse)
	handleEntity(server, configureEnvironment)
	handleEntity(server, configureVariableLibrary)
	handleEntity(server, configureFolder)
	handleEntity(server, configureVirtualNetworkGateway)
	handleEntity(server, configureOnPremisesGateway)
	handleEntity(server, configureOnPremisesGatewayPersonal)
	handleEntity(server, configureStreamingVirtualNetworkGateway)
	handleEntity(server, configureKQLDatabase)
	handleEntity(server, configureLakehouse)
	handleEntity(server, configureMirroredCatalog)
	handleEntity(server, configureMirroredDatabase)
	handleEntity(server, configureMonitoring)
	handleEntity(server, configureNotebook)
	handleEntity(server, configureOperationsAgent)
	handleEntity(server, configureReport)
	handleEntity(server, configureSemanticModel)
	handleEntity(server, configureSnowflakeDatabase)
	handleEntity(server, configureSparkJobDefinition)
	handleEntity(server, configureSQLDatabase)
	handleEntity(server, configureUserDataFunction)
	handleEntity(server, configureWarehouse)
	handleEntity(server, configureWarehouseSnapshot)
	handleEntity(server, configureWorkspace)
	handleEntity(server, configureWorkspaceManagedPrivateEndpoint)
	handleEntity(server, configureMirroredAzureDatabricksCatalog)

	configureItemTags(server)

	return server
}

// HandleEntity registers an entity with the server.
// When the configureFunction is called, it is expected to register all the required handles and returns a sample of the entity.
func handleEntity[TEntity any](server *fakeServer, configureFunction func(server *fakeServer) TEntity) {
	sample := configureFunction(server)
	server.types = append(server.types, reflect.TypeOf(sample))
}

// Upsert inserts or updates an element in the server.
// It panics if the element type is not supported.
func (s *fakeServer) Upsert(element any) {
	elementType := reflect.TypeOf(element)
	// if elementType is a pointer, get the underlying type
	if elementType.Kind() == reflect.Pointer {
		elementType = elementType.Elem()
	}

	if !s.isSupportedType(elementType) {
		panic("Unsupported type: " + reflect.TypeOf(element).String() + ". Did you forget to call HandleEntity in NewFakeServer?") // lintignore:R009
	}

	for i, e := range s.elements {
		if reflect.DeepEqual(e, element) {
			s.elements[i] = element

			return
		}
	}

	s.elements = append(s.elements, element)
}

// SupportsType returns true if the server supports the given type.
func (s *fakeServer) isSupportedType(t reflect.Type) bool {
	for _, supportedType := range s.types {
		// if supportedType is an interface, check if t implements it
		if supportedType.Kind() == reflect.Interface {
			if t.Implements(supportedType) {
				return true
			}
		} else if supportedType == t {
			return true
		}
	}

	return false
}
