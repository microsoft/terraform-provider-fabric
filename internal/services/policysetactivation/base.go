// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package policysetactivation

import "github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Policy Set Activation",
	Type:           "policy_set_activation",
	DocsURL:        "https://learn.microsoft.com/fabric/governance/fabric-policies-get-started",
	IsPreview:      true,
	IsSPNSupported: true,
}
