// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fakes

import (
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"

	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

func NewRandomOneLakeDataAccessRole() fabcore.DataAccessRoleBase {
	return fabcore.DataAccessRoleBase{
		Name: new(testhelp.RandomName()),
		Kind: new(fabcore.DataAccessRoleKindPolicy),
		DecisionRules: []fabcore.DecisionRule{
			{
				Effect: new(fabcore.EffectPermit),
				Permission: []fabcore.PermissionScope{
					{
						AttributeName:            new(fabcore.AttributeNamePath),
						AttributeValueIncludedIn: []string{"*"},
					},
					{
						AttributeName:            new(fabcore.AttributeNameAction),
						AttributeValueIncludedIn: []string{"Read"},
					},
				},
			},
		},
		Members: &fabcore.Members{
			FabricItemMembers: []fabcore.FabricItemMember{
				{
					ItemAccess: []fabcore.ItemAccess{fabcore.ItemAccessReadAll},
					SourcePath: new(testhelp.RandomUUID() + "/" + testhelp.RandomUUID()),
				},
			},
		},
	}
}

func NewRandomOneLakeDataAccessRoleListItem() fabcore.DataAccessRoleListItem {
	role := NewRandomOneLakeDataAccessRole()

	return fabcore.DataAccessRoleListItem{
		ID:            new(testhelp.RandomUUID()),
		Name:          role.Name,
		Kind:          role.Kind,
		DecisionRules: role.DecisionRules,
		Members:       role.Members,
	}
}
