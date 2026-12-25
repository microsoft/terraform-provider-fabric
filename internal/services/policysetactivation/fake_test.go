// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"

	azfake "github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	fabfake "github.com/microsoft/fabric-sdk-go/fabric/fake"
	fabpolicyset "github.com/microsoft/fabric-sdk-go/fabric/policyset"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

// fakeActivations models the documented rules: a capacity has at most one active policy set,
// and a policy set is active on at most one capacity. IDs are not case-sensitive.
// The error codes are the ones that the live API returns, which differ from the documented ones.
type fakeActivations struct {
	mu     sync.Mutex
	active map[string]fabpolicyset.ActivePolicySetResponse
	// orphaned holds the capacities whose active policy set was deleted.
	orphaned map[string]bool
	writes   []string

	getErr        error
	deactivateErr error
}

func newFakeActivations() *fakeActivations {
	return &fakeActivations{
		active:   make(map[string]fabpolicyset.ActivePolicySetResponse),
		orphaned: make(map[string]bool),
	}
}

func (f *fakeActivations) server() *fabfake.ServerFactory {
	server := &fabfake.ServerFactory{}
	f.configure(server)

	return server
}

func (f *fakeActivations) configure(server *fabfake.ServerFactory) {
	server.Policy.ActivationServer.Activate = f.activate
	server.Policy.ActivationServer.Deactivate = f.deactivate
	server.Policy.ActivationServer.GetActiveForCapacity = f.getActive
}

func (f *fakeActivations) setActive(capacityID string, policySet fabpolicyset.ActivePolicySetResponse) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.active[capacityID] = policySet
}

func (f *fakeActivations) clear(capacityID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.active, capacityID)
}

// deletePolicySet models the live behavior when Terraform deletes an active policy set:
// none is active afterwards, but the capacity still rejects an activation without allowReplace.
func (f *fakeActivations) deletePolicySet(policySetID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for capacityID, policySet := range f.active {
		if *policySet.ID == policySetID {
			delete(f.active, capacityID)
			f.orphaned[capacityID] = true
		}
	}
}

func (f *fakeActivations) activeID(capacityID string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	if policySet, ok := f.active[capacityID]; ok {
		return *policySet.ID
	}

	return ""
}

func (f *fakeActivations) record(write string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.writes = append(f.writes, write)
}

// takeWrites returns the write calls since the last time it was called.
func (f *fakeActivations) takeWrites() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	writes := f.writes
	f.writes = nil

	return writes
}

func activateCall(policySetID, capacityID string, allowReplace bool) string {
	return fmt.Sprintf("activate %s on %s, allowReplace=%t", policySetID, capacityID, allowReplace)
}

func deactivateCall(policySetID string) string {
	return "deactivate " + policySetID
}

func (f *fakeActivations) activate(
	_ context.Context,
	workspaceID, policySetID string,
	request fabpolicyset.ScopeActivationRequestClassification,
	options *fabpolicyset.ActivationClientActivateOptions,
) (resp azfake.Responder[fabpolicyset.ActivationClientActivateResponse], errResp azfake.ErrorResponder) {
	capacityRequest, ok := request.(*fabpolicyset.ActivateInCapacityScopeRequest)
	if !ok || *capacityRequest.ScopeType != fabpolicyset.ScopeTypeCapacity {
		errResp.SetError(fabfake.SetResponseError(http.StatusBadRequest, "InvalidActivationScope", "Invalid activation scope"))

		return resp, errResp
	}

	workspaceID, policySetID = strings.ToLower(workspaceID), strings.ToLower(policySetID)
	capacityID := strings.ToLower(*capacityRequest.CapacityID)
	allowReplace := options != nil && options.AllowReplace != nil && *options.AllowReplace

	f.record(activateCall(policySetID, capacityID, allowReplace))

	f.mu.Lock()
	defer f.mu.Unlock()

	for activeCapacityID, policySet := range f.active {
		if *policySet.ID != policySetID {
			continue
		}

		errorCode := "PolicySetAlreadyActive"
		if activeCapacityID != capacityID {
			errorCode = "PolicySetAlreadyActiveOnAnotherScope"
		}

		errResp.SetError(fabfake.SetResponseError(http.StatusBadRequest, errorCode, "The PolicySet is already active"))

		return resp, errResp
	}

	if _, taken := f.active[capacityID]; (taken || f.orphaned[capacityID]) && !allowReplace {
		errResp.SetError(fabfake.SetResponseError(http.StatusConflict, "EntityConflict", "Another PolicySet is already active"))

		return resp, errResp
	}

	delete(f.orphaned, capacityID)

	f.active[capacityID] = fabpolicyset.ActivePolicySetResponse{ID: &policySetID, WorkspaceID: &workspaceID}

	resp.SetResponse(http.StatusOK, fabpolicyset.ActivationClientActivateResponse{}, nil)

	return resp, errResp
}

func (f *fakeActivations) deactivate(
	_ context.Context,
	workspaceID, policySetID string,
	request fabpolicyset.ScopeDeactivationRequest,
	_ *fabpolicyset.ActivationClientDeactivateOptions,
) (resp azfake.Responder[fabpolicyset.ActivationClientDeactivateResponse], errResp azfake.ErrorResponder) {
	workspaceID, policySetID = strings.ToLower(workspaceID), strings.ToLower(policySetID)

	f.record(deactivateCall(policySetID))

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.deactivateErr != nil {
		errResp.SetError(f.deactivateErr)

		return resp, errResp
	}

	if request.ScopeType == nil || *request.ScopeType != fabpolicyset.ScopeTypeCapacity {
		errResp.SetError(fabfake.SetResponseError(http.StatusBadRequest, "InvalidActivationScope", "Invalid activation scope"))

		return resp, errResp
	}

	// The request has no capacity, so the policy set is deactivated wherever it is active.
	for capacityID, policySet := range f.active {
		if *policySet.ID == policySetID && *policySet.WorkspaceID == workspaceID {
			delete(f.active, capacityID)
			resp.SetResponse(http.StatusOK, fabpolicyset.ActivationClientDeactivateResponse{}, nil)

			return resp, errResp
		}
	}

	errResp.SetError(errNotActiveOnScope())

	return resp, errResp
}

func (f *fakeActivations) getActive(
	_ context.Context,
	capacityID string,
	_ *fabpolicyset.ActivationClientGetActiveForCapacityOptions,
) (resp azfake.Responder[fabpolicyset.ActivationClientGetActiveForCapacityResponse], errResp azfake.ErrorResponder) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.getErr != nil {
		errResp.SetError(f.getErr)

		return resp, errResp
	}

	if f.orphaned[strings.ToLower(capacityID)] {
		errResp.SetError(fabfake.SetResponseError(http.StatusNotFound, "EntityNotFound", "The entity could not be found"))

		return resp, errResp
	}

	policySet, ok := f.active[strings.ToLower(capacityID)]
	if !ok {
		// The live API returns NotFound here, not the documented ActivePolicySetNotFoundForCapacity.
		errResp.SetError(fabfake.SetResponseError(http.StatusNotFound, "NotFound", "No active PolicySet was found for Capacity"))

		return resp, errResp
	}

	resp.SetResponse(http.StatusOK, fabpolicyset.ActivationClientGetActiveForCapacityResponse{ActivePolicySetResponse: policySet}, nil)

	return resp, errResp
}

func errNotActiveOnScope() error {
	return fabfake.SetResponseError(http.StatusBadRequest, "PolicySetNotActiveOnScope", "The PolicySet is not active on the scope")
}

func errForbidden() error {
	return fabfake.SetResponseError(http.StatusForbidden, "Unauthorized", "The caller is not a capacity admin")
}

func newRandomActivePolicySet() fabpolicyset.ActivePolicySetResponse {
	return fabpolicyset.ActivePolicySetResponse{
		ID:          new(testhelp.RandomUUID()),
		WorkspaceID: new(testhelp.RandomUUID()),
		DisplayName: new(testhelp.RandomName()),
		Description: new(testhelp.RandomName()),
	}
}
