// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package connection_test

import (
	"net/http"
	"regexp"
	"testing"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	at "github.com/dcarbone/terraform-plugin-framework-utils/v3/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

var testDataSourceItemsFQN, testDataSourceItemsHeader = testhelp.TFDataSource(common.ProviderTypeName, itemTypeInfo.Types, "test")

func TestUnit_ConnectionsDataSource(t *testing.T) {
	entity := fakes.NewRandomConnection()

	fakes.FakeServer.Upsert(fakes.NewRandomConnection())
	fakes.FakeServer.Upsert(entity)
	fakes.FakeServer.Upsert(fakes.NewRandomConnection())

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, fakes.FakeServer.ServerFactory, nil, []resource.TestStep{
		// error - unexpected_attr
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{
					"unexpected_attr": "test",
				},
			),
			ExpectError: regexp.MustCompile(`An argument named "unexpected_attr" is not expected here`),
		},
		// read
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{},
			),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(
					testDataSourceItemsFQN,
					tfjsonpath.New("values").AtSliceIndex(0).AtMapKey("id"),
					knownvalue.NotNull(),
				),
			},
		},
	}))
}

func TestUnit_ConnectionsDataSource_Classifications(t *testing.T) {
	gatewayID := testhelp.RandomUUID()
	shareable := fakes.NewRandomShareableCloudConnection()
	virtual := fakes.NewRandomVirtualNetworkGatewayConnection()
	onPremises := &fabcore.OnPremisesGatewayConnection{
		ID: new(testhelp.RandomUUID()), ConnectivityType: new(fabcore.ConnectivityTypeOnPremisesGateway), GatewayID: &gatewayID,
	}
	personalGateway := &fabcore.OnPremisesGatewayPersonalConnection{
		ID: new(testhelp.RandomUUID()), ConnectivityType: new(fabcore.ConnectivityTypeOnPremisesGatewayPersonal), GatewayID: &gatewayID,
	}
	streaming := &fabcore.StreamingVirtualNetworkGatewayConnection{
		ID: new(testhelp.RandomUUID()), ConnectivityType: new(fabcore.ConnectivityTypeStreamingVirtualNetworkGateway), GatewayID: &gatewayID,
	}
	personalCloud := &fabcore.PersonalCloudConnection{
		ID: new(testhelp.RandomUUID()), ConnectivityType: new(fabcore.ConnectivityTypePersonalCloud), AllowConnectionUsageInGateway: new(true),
	}
	unknown := &fabcore.Connection{
		ID: new(testhelp.RandomUUID()), ConnectivityType: new(fabcore.ConnectivityType("FutureType")), GatewayID: &gatewayID,
	}

	server := fakes.NewFakeServer()
	server.ServerFactory.Core.ConnectionsServer.NewListConnectionsPager = func(_ *fabcore.ConnectionsClientListConnectionsOptions) azfake.PagerResponder[fabcore.ConnectionsClientListConnectionsResponse] {
		var resp azfake.PagerResponder[fabcore.ConnectionsClientListConnectionsResponse]
		resp.AddPage(http.StatusOK, fabcore.ConnectionsClientListConnectionsResponse{
			ListConnectionsResponse: fabcore.ListConnectionsResponse{
				Value: []fabcore.ConnectionClassification{shareable, virtual, onPremises, personalGateway, streaming, personalCloud, unknown},
			},
		}, nil)

		return resp
	}

	resource.ParallelTest(t, testhelp.NewTestUnitCase(t, nil, server.ServerFactory, nil, []resource.TestStep{
		{
			Config: at.CompileConfig(testDataSourceItemsHeader, map[string]any{}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *shareable.ID, "connectivity_type": string(*shareable.ConnectivityType)}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *virtual.ID, "gateway_id": *virtual.GatewayID}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *onPremises.ID, "gateway_id": gatewayID}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *personalGateway.ID, "gateway_id": gatewayID}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *streaming.ID, "gateway_id": gatewayID}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *personalCloud.ID, "allow_connection_usage_in_gateway": "true"}),
				resource.TestCheckTypeSetElemNestedAttrs(testDataSourceItemsFQN, "values.*", map[string]string{"id": *unknown.ID, "connectivity_type": "FutureType", "gateway_id": gatewayID}),
			),
		},
	}))
}

func TestAcc_ConnectionsDataSource(t *testing.T) {
	resource.ParallelTest(t, testhelp.NewTestAccCase(t, nil, nil, []resource.TestStep{
		// read
		{
			Config: at.CompileConfig(
				testDataSourceItemsHeader,
				map[string]any{},
			),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(
					testDataSourceItemsFQN,
					tfjsonpath.New("values").AtSliceIndex(0).AtMapKey("id"),
					knownvalue.NotNull(),
				),
			},
		},
	},
	))
}
