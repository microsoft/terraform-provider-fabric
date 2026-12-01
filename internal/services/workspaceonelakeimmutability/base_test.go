// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability_test

import (
	"testing"

	"github.com/microsoft/terraform-provider-fabric/internal/services/workspaceonelakeimmutability"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

var itemTypeInfo = workspaceonelakeimmutability.ItemTypeInfo

func oneLakeImmutabilityPolicyFromWellKnown(t *testing.T) (workspaceID, scope string, retentionDays int64) {
	t.Helper()

	var policy map[string]any
	if testhelp.IsWellKnownDataAvailable() {
		policy, _ = testhelp.WellKnown()["OneLakeImmutabilityPolicy"].(map[string]any)
	}

	if policy == nil {
		t.Skip("OneLake immutability well-known data is unavailable; rerun Set-WellKnown after diagnostic events have propagated")

		return "", "", 0
	}

	workspaceID = policy["workspaceId"].(string)
	scope = policy["scope"].(string)
	retentionDays = int64(policy["retentionDays"].(float64))

	return workspaceID, scope, retentionDays
}
