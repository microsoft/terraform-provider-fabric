// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package monitoringdatacollection_test

import (
	"context"
	"net/http"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabmonitoring "github.com/microsoft/fabric-sdk-go/fabric/monitoring"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

const errAlreadyEnabledInWorkspace = "WSMDataCollectionAlreadyEnabledInWorkspace"

type monitoringState struct {
	items               map[string]fabmonitoring.Monitoring
	removeItemOnDisable bool
}

func newFakeMonitoringServer(items ...fabmonitoring.Monitoring) (*fabfake.ServerFactory, *monitoringState) {
	state := &monitoringState{
		items: make(map[string]fabmonitoring.Monitoring),
	}

	for _, item := range items {
		state.items[*item.ID] = item
	}

	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Monitoring.ItemsServer.GetMonitoring = fakeGetMonitoring(state)
	fakeServer.ServerFactory.Monitoring.DataCollectionServer.Enable = fakeEnableDataCollection(state)
	fakeServer.ServerFactory.Monitoring.DataCollectionServer.Disable = fakeDisableDataCollection(state)

	return fakeServer.ServerFactory, state
}

func fakeGetMonitoring(
	state *monitoringState,
) func(ctx context.Context, workspaceID, monitoringID string, options *fabmonitoring.ItemsClientGetMonitoringOptions) (resp azfake.Responder[fabmonitoring.ItemsClientGetMonitoringResponse], errResp azfake.ErrorResponder) {
	return func(_ context.Context, _, monitoringID string, _ *fabmonitoring.ItemsClientGetMonitoringOptions) (resp azfake.Responder[fabmonitoring.ItemsClientGetMonitoringResponse], errResp azfake.ErrorResponder) {
		item, ok := state.items[monitoringID]
		if !ok {
			errResp.SetError(fakeItemNotFoundError())

			return resp, errResp
		}

		resp.SetResponse(http.StatusOK, fabmonitoring.ItemsClientGetMonitoringResponse{Monitoring: item}, nil)

		return resp, errResp
	}
}

func fakeEnableDataCollection(
	state *monitoringState,
) func(ctx context.Context, workspaceID, monitoringID string, options *fabmonitoring.DataCollectionClientEnableOptions) (resp azfake.Responder[fabmonitoring.DataCollectionClientEnableResponse], errResp azfake.ErrorResponder) {
	return func(_ context.Context, workspaceID, monitoringID string, _ *fabmonitoring.DataCollectionClientEnableOptions) (resp azfake.Responder[fabmonitoring.DataCollectionClientEnableResponse], errResp azfake.ErrorResponder) {
		if _, ok := state.items[monitoringID]; !ok {
			errResp.SetError(fakeItemNotFoundError())

			return resp, errResp
		}

		for id, item := range state.items {
			if id != monitoringID && *item.WorkspaceID == workspaceID && *item.Properties.DataCollectionState == fabmonitoring.DataCollectionStateEnabled {
				errResp.SetError(fabfake.SetResponseError(http.StatusConflict, errAlreadyEnabledInWorkspace, "Another Monitoring item in the workspace is already collecting data"))

				return resp, errResp
			}
		}

		state.set(monitoringID, fabmonitoring.DataCollectionStateEnabled)
		resp.SetResponse(http.StatusOK, fabmonitoring.DataCollectionClientEnableResponse{}, nil)

		return resp, errResp
	}
}

func fakeDisableDataCollection(
	state *monitoringState,
) func(ctx context.Context, workspaceID, monitoringID string, options *fabmonitoring.DataCollectionClientDisableOptions) (resp azfake.Responder[fabmonitoring.DataCollectionClientDisableResponse], errResp azfake.ErrorResponder) {
	return func(_ context.Context, _, monitoringID string, _ *fabmonitoring.DataCollectionClientDisableOptions) (resp azfake.Responder[fabmonitoring.DataCollectionClientDisableResponse], errResp azfake.ErrorResponder) {
		if state.removeItemOnDisable {
			delete(state.items, monitoringID)
		}

		if _, ok := state.items[monitoringID]; !ok {
			errResp.SetError(fakeItemNotFoundError())

			return resp, errResp
		}

		state.set(monitoringID, fabmonitoring.DataCollectionStateDisabled)
		resp.SetResponse(http.StatusOK, fabmonitoring.DataCollectionClientDisableResponse{}, nil)

		return resp, errResp
	}
}

func (s *monitoringState) set(monitoringID string, dataCollectionState fabmonitoring.DataCollectionState) {
	item := s.items[monitoringID]
	item.Properties = &fabmonitoring.Properties{DataCollectionState: new(dataCollectionState)}
	s.items[monitoringID] = item
}

func fakeItemNotFoundError() error {
	return fabfake.SetResponseError(http.StatusNotFound, "ItemNotFound", "The requested item was not found")
}
