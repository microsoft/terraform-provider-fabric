// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspaceonelakeimmutability_test

import (
	"math"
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

	var workspaceIDOK, scopeOK, retentionDaysOK bool
	workspaceID, workspaceIDOK = policy["workspaceId"].(string)
	scope, scopeOK = policy["scope"].(string)

	retentionDaysValue, retentionDaysOK := policy["retentionDays"].(float64)
	if !workspaceIDOK || workspaceID == "" ||
		!scopeOK || scope == "" ||
		!retentionDaysOK || retentionDaysValue < 1 || retentionDaysValue > math.MaxInt32 || math.Trunc(retentionDaysValue) != retentionDaysValue {
		t.Fatalf("well-known OneLake immutability policy must include non-empty workspaceId and scope, and integer retentionDays between 1 and %d", math.MaxInt32)
	}

	return workspaceID, scope, int64(retentionDaysValue)
}
