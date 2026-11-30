// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package lakehouse_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/microsoft/fabric-sdk-go/fabric"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/provider/config"
	"github.com/microsoft/terraform-provider-fabric/internal/services/lakehouse"
)

type capacityNotActiveTransport struct {
	calls int
}

func (tr *capacityNotActiveTransport) Do(req *http.Request) (*http.Response, error) {
	tr.calls++

	return &http.Response{
		StatusCode: http.StatusNotFound,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(
			`{"requestId":"lakehouse-read","errorCode":"CapacityNotActive","message":"Capacity is not active","isRetriable":false}`,
		)),
		Request: req,
	}, nil
}

type lakehouseTestCredential struct{}

func (lakehouseTestCredential) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "test-token", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func TestUnit_LakehouseResource_Read_CapacityNotActive(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lakehouseResource := lakehouse.NewResourceLakehouse(ctx)

	transport := &capacityNotActiveTransport{}
	client, err := fabric.NewClient(lakehouseTestCredential{}, nil, &fabric.ClientOptions{
		Transport: transport,
		Retry:     policy.RetryOptions{MaxRetries: -1},
	})
	require.NoError(t, err)

	configurable, ok := lakehouseResource.(resource.ResourceWithConfigure)
	require.True(t, ok)

	var configureResponse resource.ConfigureResponse
	configurable.Configure(ctx, resource.ConfigureRequest{
		ProviderData: &config.ProviderData{FabricClient: client, Timeout: time.Minute},
	}, &configureResponse)
	require.False(t, configureResponse.Diagnostics.HasError(), "%v", configureResponse.Diagnostics)

	var schemaResponse resource.SchemaResponse
	lakehouseResource.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	require.False(t, schemaResponse.Diagnostics.HasError(), "%v", schemaResponse.Diagnostics)

	objectType, ok := schemaResponse.Schema.Type().TerraformType(ctx).(tftypes.Object)
	require.True(t, ok)

	values := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}

	values["id"] = tftypes.NewValue(tftypes.String, "11111111-1111-4111-8111-111111111111")
	values["workspace_id"] = tftypes.NewValue(tftypes.String, "22222222-2222-4222-8222-222222222222")
	values["display_name"] = tftypes.NewValue(tftypes.String, "existing-lakehouse")

	state := tfsdk.State{Schema: schemaResponse.Schema, Raw: tftypes.NewValue(objectType, values)}
	response := resource.ReadResponse{State: state}
	lakehouseResource.Read(ctx, resource.ReadRequest{State: state}, &response)

	require.Equal(t, 1, transport.calls)
	require.True(t, response.Diagnostics.HasError())
	require.Empty(t, response.Diagnostics.Warnings())
	require.Len(t, response.Diagnostics.Errors(), 1)
	require.Equal(t, common.ErrorReadHeader, response.Diagnostics.Errors()[0].Summary())
	require.Contains(t, response.Diagnostics.Errors()[0].Detail(), "CapacityNotActive")
	require.Contains(t, response.Diagnostics.Errors()[0].Detail(), "lakehouse-read")
	require.True(t, state.Raw.Equal(response.State.Raw), "failed reads must not remove the Lakehouse from state")
}
