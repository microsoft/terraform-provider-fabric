// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package onelakediagnosticsetting_test

import (
	"context"
	"io"
	"net/http"
	"strings"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp/fakes"
)

type oneLakeSettingsState struct {
	settings                     map[string]fabcore.OneLakeDiagnosticSettings
	omitDiagnostics              map[string]bool
	lifecycleWithBooleanStatus   map[string]bool
	removeWorkspaceOnModify      bool
	noPreviousSettingsErrorCount int
}

func newFakeOneLakeSettingsServer(settings map[string]fabcore.OneLakeDiagnosticSettings) (*fabfake.ServerFactory, *oneLakeSettingsState) {
	state := &oneLakeSettingsState{
		settings:                   settings,
		omitDiagnostics:            make(map[string]bool),
		lifecycleWithBooleanStatus: make(map[string]bool),
	}

	fakeServer := fakes.NewFakeServer()
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.GetSettings = fakeGetOneLakeSettings(state)
	fakeServer.ServerFactory.Core.OneLakeSettingsServer.BeginModifyDiagnostics = fakeModifyOneLakeDiagnostics(state)

	return fakeServer.ServerFactory, state
}

func fakeGetOneLakeSettings(
	state *oneLakeSettingsState,
) func(ctx context.Context, workspaceID string, options *fabcore.OneLakeSettingsClientGetSettingsOptions) (resp azfake.Responder[fabcore.OneLakeSettingsClientGetSettingsResponse], errResp azfake.ErrorResponder) {
	return func(_ context.Context, workspaceID string, _ *fabcore.OneLakeSettingsClientGetSettingsOptions) (resp azfake.Responder[fabcore.OneLakeSettingsClientGetSettingsResponse], errResp azfake.ErrorResponder) {
		resp = azfake.Responder[fabcore.OneLakeSettingsClientGetSettingsResponse]{}

		settings, ok := state.settings[workspaceID]
		if !ok {
			errResp.SetError(fabfake.SetResponseError(http.StatusNotFound, "WorkspaceNotFound", "Workspace not found"))
			resp.SetResponse(http.StatusNotFound, fabcore.OneLakeSettingsClientGetSettingsResponse{}, nil)

			return resp, errResp
		}

		if state.omitDiagnostics[workspaceID] {
			resp.SetResponse(http.StatusOK, fabcore.OneLakeSettingsClientGetSettingsResponse{}, nil)

			return resp, errResp
		}

		response := fabcore.GetOneLakeSettingsResponse{
			Diagnostics: &settings,
		}
		if state.lifecycleWithBooleanStatus[workspaceID] {
			response.Lifecycle = &fabcore.GetOneLakeSettingsResponseLifecycle{
				AccessTimeTracking: new(true),
			}
		}

		resp.SetResponse(http.StatusOK, fabcore.OneLakeSettingsClientGetSettingsResponse{
			GetOneLakeSettingsResponse: response,
		}, nil)

		return resp, errResp
	}
}

func fakeModifyOneLakeDiagnostics(
	state *oneLakeSettingsState,
) func(ctx context.Context, workspaceID string, options *fabcore.OneLakeSettingsClientBeginModifyDiagnosticsOptions) (resp azfake.PollerResponder[fabcore.OneLakeSettingsClientModifyDiagnosticsResponse], errResp azfake.ErrorResponder) {
	return func(_ context.Context, workspaceID string, options *fabcore.OneLakeSettingsClientBeginModifyDiagnosticsOptions) (resp azfake.PollerResponder[fabcore.OneLakeSettingsClientModifyDiagnosticsResponse], errResp azfake.ErrorResponder) {
		resp = azfake.PollerResponder[fabcore.OneLakeSettingsClientModifyDiagnosticsResponse]{}

		if state.removeWorkspaceOnModify {
			delete(state.settings, workspaceID)
		}

		if _, ok := state.settings[workspaceID]; !ok {
			errResp.SetError(fabfake.SetResponseError(http.StatusNotFound, "WorkspaceNotFound", "Workspace not found"))
			resp.SetTerminalResponse(http.StatusNotFound, fabcore.OneLakeSettingsClientModifyDiagnosticsResponse{}, nil)

			return resp, errResp
		}

		if options == nil || options.ModifyOneLakeDiagnosticSettingRequest == nil {
			errResp.SetError(fabfake.SetResponseError(http.StatusBadRequest, "BadRequest", "Diagnostics request is required"))
			resp.SetTerminalResponse(http.StatusBadRequest, fabcore.OneLakeSettingsClientModifyDiagnosticsResponse{}, nil)

			return resp, errResp
		}

		request := *options.ModifyOneLakeDiagnosticSettingRequest
		if isClearedSettings(request) && isClearedSettings(state.settings[workspaceID]) {
			state.noPreviousSettingsErrorCount++

			errResp.SetError(fakeNoPreviousSettingsError())
			resp.SetTerminalResponse(http.StatusBadRequest, fabcore.OneLakeSettingsClientModifyDiagnosticsResponse{}, nil)

			return resp, errResp
		}

		state.settings[workspaceID] = request

		resp.SetTerminalResponse(http.StatusOK, fabcore.OneLakeSettingsClientModifyDiagnosticsResponse{}, nil)

		return resp, errResp
	}
}

func newEnabledOneLakeDiagnosticSetting(destinationWorkspaceID, destinationItemID string) fabcore.OneLakeDiagnosticSettings {
	return fabcore.OneLakeDiagnosticSettings{
		Status: new("Enabled"),
		Destination: &fabcore.LakehouseOneLakeDiagnosticSettingsDestination{
			Type: new("Lakehouse"),
			Lakehouse: &fabcore.ItemReferenceByID{
				ReferenceType: to.Ptr(fabcore.ItemReferenceTypeByID),
				ItemID:        new(destinationItemID),
				WorkspaceID:   new(destinationWorkspaceID),
			},
		},
	}
}

func isClearedSettings(settings fabcore.OneLakeDiagnosticSettings) bool {
	if settings.Status == nil || *settings.Status != "Disabled" {
		return false
	}

	if settings.Destination == nil {
		return true
	}

	destination, ok := settings.Destination.(*fabcore.LakehouseOneLakeDiagnosticSettingsDestination)

	return ok && destination.Lakehouse == nil
}

func fakeNoPreviousSettingsError() error {
	const errorResponse = `{"errorCode":"BadRequest","message":"The request could not be processed due to missing or invalid information","moreDetails":[{"errorCode":"NoPreviousSettingsExist","message":"No previous OneLake diagnostic settings exist"}]}`

	return fabcore.NewResponseError(&http.Response{
		Status:     "400 Bad Request",
		StatusCode: http.StatusBadRequest,
		Header: http.Header{
			"x-ms-public-api-error-code": []string{"BadRequest"},
		},
		Body: io.NopCloser(strings.NewReader(errorResponse)),
	})
}
