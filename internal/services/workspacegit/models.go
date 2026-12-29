// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package workspacegit

import (
	"context"
	"fmt"

	timeoutsD "github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts" //revive:disable-line:import-alias-naming
	timeoutsR "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"   //revive:disable-line:import-alias-naming
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	fabcore "github.com/microsoft/fabric-sdk-go/fabric/core"
	supertypes "github.com/orange-cloudavenue/terraform-plugin-framework-supertypes"

	"github.com/microsoft/terraform-provider-fabric/internal/framework/customtypes"
)

/*
BASE MODEL
*/

type baseWorkspaceGitModel struct {
	ID                    customtypes.UUID                                                 `tfsdk:"id"`
	WorkspaceID           customtypes.UUID                                                 `tfsdk:"workspace_id"`
	GitConnectionState    types.String                                                     `tfsdk:"git_connection_state"`
	GitConnectionSettings supertypes.SingleNestedObjectValueOf[gitConnectionSettingsModel] `tfsdk:"git_connection_settings"`
	GitSyncDetails        supertypes.SingleNestedObjectValueOf[gitSyncDetailsModel]        `tfsdk:"git_sync_details"`
	GitProviderDetails    supertypes.SingleNestedObjectValueOf[gitProviderDetailsModel]    `tfsdk:"git_provider_details"`
	GitCredentials        supertypes.SingleNestedObjectValueOf[gitCredentialsModel]        `tfsdk:"git_credentials"`
}

func (to *baseWorkspaceGitModel) set(ctx context.Context, from fabcore.GitConnection) diag.Diagnostics {
	to.GitConnectionState = types.StringPointerValue((*string)(from.GitConnectionState))

	syncDetails := supertypes.NewSingleNestedObjectValueOfNull[gitSyncDetailsModel](ctx)

	if from.GitSyncDetails != nil {
		syncDetailsModel := &gitSyncDetailsModel{}
		syncDetailsModel.set(*from.GitSyncDetails)

		if diags := syncDetails.Set(ctx, syncDetailsModel); diags.HasError() {
			return diags
		}
	}

	to.GitSyncDetails = syncDetails

	providerDetails := supertypes.NewSingleNestedObjectValueOfNull[gitProviderDetailsModel](ctx)

	if from.GitProviderDetails != nil {
		providerDetailsModel := &gitProviderDetailsModel{}
		if diags := providerDetailsModel.set(from.GitProviderDetails); diags.HasError() {
			return diags
		}

		if diags := providerDetails.Set(ctx, providerDetailsModel); diags.HasError() {
			return diags
		}
	}

	to.GitProviderDetails = providerDetails

	return nil
}

func (to *baseWorkspaceGitModel) setCredentials(ctx context.Context, from fabcore.GitCredentialsConfigurationResponseClassification) diag.Diagnostics {
	gitCredentials := supertypes.NewSingleNestedObjectValueOfNull[gitCredentialsModel](ctx)

	if from != nil {
		credentialsModel := &gitCredentialsModel{}
		if diags := credentialsModel.set(from); diags.HasError() {
			return diags
		}

		if diags := gitCredentials.Set(ctx, credentialsModel); diags.HasError() {
			return diags
		}
	}

	to.GitCredentials = gitCredentials

	return nil
}

/*
DATA-SOURCE
*/

type dataSourceWorkspaceGitModel struct {
	baseWorkspaceGitModel

	Timeouts timeoutsD.Value `tfsdk:"timeouts"`
}

/*
RESOURCE
*/

type resourceWorkspaceGitModel struct {
	baseWorkspaceGitModel

	InitializationStrategy types.String                                       `tfsdk:"initialization_strategy"`
	Options                supertypes.SingleNestedObjectValueOf[optionsModel] `tfsdk:"options"`
	Timeouts               timeoutsR.Value                                    `tfsdk:"timeouts"`
}

type optionsModel struct {
	AllowOverrideItems types.Bool `tfsdk:"allow_override_items"`
}

func (to resourceWorkspaceGitModel) plannedBranchChangingRoles(ctx context.Context) (*fabcore.GitAdditionalBranchChangingRoles, diag.Diagnostics) {
	settings, diags := to.GitConnectionSettings.Get(ctx)
	if diags.HasError() {
		return nil, diags
	}

	if settings == nil || settings.AdditionalRolesAuthorizedToChangeBranch.IsNull() || settings.AdditionalRolesAuthorizedToChangeBranch.IsUnknown() {
		diags.AddAttributeError(
			path.Root(gitConnectionSettingsAttribute),
			"Missing Git Connection Settings",
			"The roles allowed to change the Git branch must be known before applying Git connection settings.",
		)

		return nil, diags
	}

	return (*fabcore.GitAdditionalBranchChangingRoles)(settings.AdditionalRolesAuthorizedToChangeBranch.ValueStringPointer()), diags
}

type requestGitConnect struct {
	fabcore.GitConnectRequest
}

func (to *requestGitConnect) set(ctx context.Context, from resourceWorkspaceGitModel) diag.Diagnostics {
	gitProviderDetails, diags := from.GitProviderDetails.Get(ctx)
	if diags.HasError() {
		return diags
	}

	var reqGitProviderDetails fabcore.GitProviderDetailsClassification
	var reqGitCredentials fabcore.GitCredentialsClassification

	gitProviderType := fabcore.GitProviderType(gitProviderDetails.GitProviderType.ValueString())

	switch gitProviderType {
	case fabcore.GitProviderTypeAzureDevOps:
		reqGitProviderDetails = &fabcore.AzureDevOpsDetails{
			GitProviderType:  &gitProviderType,
			OrganizationName: gitProviderDetails.OrganizationName.ValueStringPointer(),
			ProjectName:      gitProviderDetails.ProjectName.ValueStringPointer(),
			RepositoryName:   gitProviderDetails.RepositoryName.ValueStringPointer(),
			BranchName:       gitProviderDetails.BranchName.ValueStringPointer(),
			DirectoryName:    gitProviderDetails.DirectoryName.ValueStringPointer(),
		}

		gitGitCredentials, diags := from.GitCredentials.Get(ctx)
		if diags.HasError() {
			return diags
		}

		// Default to Automatic if git_credentials or git_credentials.source are empty
		gitGitCredentialsSource := fabcore.GitCredentialsSourceAutomatic
		if gitGitCredentials != nil && !gitGitCredentials.Source.IsNull() && !gitGitCredentials.Source.IsUnknown() {
			gitGitCredentialsSource = fabcore.GitCredentialsSource(gitGitCredentials.Source.ValueString())
		}

		switch gitGitCredentialsSource {
		case fabcore.GitCredentialsSourceAutomatic:
			reqGitCredentials = &fabcore.AutomaticGitCredentials{
				Source: &gitGitCredentialsSource,
			}

		case fabcore.GitCredentialsSourceConfiguredConnection:
			reqGitCredentials = &fabcore.ConfiguredConnectionGitCredentials{
				Source:       &gitGitCredentialsSource,
				ConnectionID: gitGitCredentials.ConnectionID.ValueStringPointer(),
			}

		default:
			diags.AddError(
				"Unsupported Git credentials source type",
				fmt.Sprintf("The Git credentials source type '%T' is not supported.", gitGitCredentialsSource),
			)

			return diags
		}

	case fabcore.GitProviderTypeGitHub:
		reqGitProviderDetails = &fabcore.GitHubDetails{
			GitProviderType: &gitProviderType,
			OwnerName:       gitProviderDetails.OwnerName.ValueStringPointer(),
			RepositoryName:  gitProviderDetails.RepositoryName.ValueStringPointer(),
			BranchName:      gitProviderDetails.BranchName.ValueStringPointer(),
			DirectoryName:   gitProviderDetails.DirectoryName.ValueStringPointer(),
		}

		gitGitCredentials, diags := from.GitCredentials.Get(ctx)
		if diags.HasError() {
			return diags
		}

		reqGitCredentials = &fabcore.ConfiguredConnectionGitCredentials{
			Source:       new(fabcore.GitCredentialsSourceConfiguredConnection),
			ConnectionID: gitGitCredentials.ConnectionID.ValueStringPointer(),
		}

	default:
		diags.AddError(
			"Unsupported Git provider type",
			fmt.Sprintf("The Git provider type '%T' is not supported.", gitProviderType),
		)

		return diags
	}

	to.GitProviderDetails = reqGitProviderDetails
	to.MyGitCredentials = reqGitCredentials

	if !from.GitConnectionSettings.IsNull() {
		roles, diags := from.plannedBranchChangingRoles(ctx)
		if diags.HasError() {
			return diags
		}

		to.ConnectionSettings = &fabcore.GitConnectionSettings{
			AdditionalRolesAuthorizedToChangeBranch: roles,
		}
	}

	return nil
}

type requestGitCommitTo struct {
	fabcore.CommitToGitRequest
}

func (to *requestGitCommitTo) set(workspaceHead *string) {
	to.Mode = new(fabcore.CommitModeAll)
	to.WorkspaceHead = workspaceHead
}

type requestGitUpdateFrom struct {
	fabcore.UpdateFromGitRequest
}

func (to *requestGitUpdateFrom) set(ctx context.Context, from resourceWorkspaceGitModel, remoteCommitHash, conflictResolutionPolicy *string) diag.Diagnostics {
	policy := fabcore.ConflictResolutionPolicyPreferWorkspace
	if *conflictResolutionPolicy != "None" {
		policy = fabcore.ConflictResolutionPolicy(*conflictResolutionPolicy)
	}
	var allowOverrideItems *bool

	if !from.Options.IsNull() && !from.Options.IsUnknown() {
		options, diags := from.Options.Get(ctx)
		if diags.HasError() {
			return diags
		}

		if !options.AllowOverrideItems.IsNull() && !options.AllowOverrideItems.IsUnknown() {
			allowOverrideItems = options.AllowOverrideItems.ValueBoolPointer()
		}
	}

	to.RemoteCommitHash = remoteCommitHash
	to.Options = &fabcore.UpdateOptions{
		AllowOverrideItems: allowOverrideItems,
	}

	to.ConflictResolution = &fabcore.WorkspaceConflictResolution{
		ConflictResolutionPolicy: new(policy),
		ConflictResolutionType:   new(fabcore.ConflictResolutionTypeWorkspace),
	}

	return nil
}

type requestGitInitialize struct {
	fabcore.InitializeGitConnectionRequest
}

func (to *requestGitInitialize) set(from resourceWorkspaceGitModel) {
	to.InitializationStrategy = (*fabcore.InitializationStrategy)(from.InitializationStrategy.ValueStringPointer())
}

type requestUpdateGitCredentials struct {
	fabcore.UpdateGitCredentialsRequestClassification
}

func (to *requestUpdateGitCredentials) set(ctx context.Context, from resourceWorkspaceGitModel) diag.Diagnostics {
	gitCredentials, diags := from.GitCredentials.Get(ctx)
	if diags.HasError() {
		return diags
	}

	var reqUpdate fabcore.UpdateGitCredentialsRequestClassification

	gitCredentialsSource := fabcore.GitCredentialsSource(gitCredentials.Source.ValueString())

	switch gitCredentialsSource {
	case fabcore.GitCredentialsSourceAutomatic:
		reqUpdate = &fabcore.UpdateGitCredentialsToAutomaticRequest{
			Source: new(fabcore.GitCredentialsSourceAutomatic),
		}
	case fabcore.GitCredentialsSourceConfiguredConnection:
		reqUpdate = &fabcore.UpdateGitCredentialsToConfiguredConnectionRequest{
			Source:       new(fabcore.GitCredentialsSourceConfiguredConnection),
			ConnectionID: gitCredentials.ConnectionID.ValueStringPointer(),
		}
	case fabcore.GitCredentialsSourceNone:
		reqUpdate = &fabcore.UpdateGitCredentialsToNoneRequest{
			Source: new(fabcore.GitCredentialsSourceNone),
		}
	default:
		var diags diag.Diagnostics

		diags.AddError(
			"Unsupported Git credentials source",
			fmt.Sprintf("The Git credentials source '%s' is not supported.", gitCredentialsSource),
		)

		return diags
	}

	to.UpdateGitCredentialsRequestClassification = reqUpdate

	return nil
}

/*
HELPER MODELS
*/

type gitConnectionSettingsModel struct {
	AdditionalRolesAuthorizedToChangeBranch types.String `tfsdk:"additional_roles_authorized_to_change_branch"`
}

func (to *gitConnectionSettingsModel) set(from fabcore.GitConnectionSettings) {
	to.AdditionalRolesAuthorizedToChangeBranch = types.StringPointerValue((*string)(from.AdditionalRolesAuthorizedToChangeBranch))
}

type gitSyncDetailsModel struct {
	Head         types.String      `tfsdk:"head"`
	LastSyncTime timetypes.RFC3339 `tfsdk:"last_sync_time"`
}

func (to *gitSyncDetailsModel) set(from fabcore.GitSyncDetails) {
	to.Head = types.StringPointerValue(from.Head)
	to.LastSyncTime = timetypes.NewRFC3339TimePointerValue(from.LastSyncTime)
}

type gitCredentialsModel struct {
	Source       types.String     `tfsdk:"source"`
	ConnectionID customtypes.UUID `tfsdk:"connection_id"`
}

func (to *gitCredentialsModel) set(from fabcore.GitCredentialsConfigurationResponseClassification) diag.Diagnostics {
	switch gitCredentials := from.(type) {
	case *fabcore.AutomaticGitCredentialsResponse:
		to.Source = types.StringPointerValue((*string)(gitCredentials.Source))
		to.ConnectionID = customtypes.NewUUIDNull()

		return nil

	case *fabcore.ConfiguredConnectionGitCredentialsResponse:
		to.Source = types.StringPointerValue((*string)(gitCredentials.Source))
		to.ConnectionID = customtypes.NewUUIDPointerValue(gitCredentials.ConnectionID)

		return nil

	case *fabcore.NoneGitCredentialsResponse:
		to.Source = types.StringPointerValue((*string)(gitCredentials.Source))
		to.ConnectionID = customtypes.NewUUIDNull()

		return nil

	default:
		var diags diag.Diagnostics

		diags.AddError(
			"Unsupported Git credentials type",
			fmt.Sprintf("The Git credentials type '%T' is not supported.", gitCredentials),
		)

		return diags
	}
}

type gitProviderDetailsModel struct {
	GitProviderType  types.String                      `tfsdk:"git_provider_type"`
	OrganizationName customtypes.CaseInsensitiveString `tfsdk:"organization_name"`
	ProjectName      customtypes.CaseInsensitiveString `tfsdk:"project_name"`
	OwnerName        types.String                      `tfsdk:"owner_name"`
	RepositoryName   customtypes.CaseInsensitiveString `tfsdk:"repository_name"`
	BranchName       types.String                      `tfsdk:"branch_name"`
	DirectoryName    types.String                      `tfsdk:"directory_name"`
}

func (to *gitProviderDetailsModel) set(from fabcore.GitProviderDetailsClassification) diag.Diagnostics {
	switch gitProviderDetails := from.(type) {
	case *fabcore.AzureDevOpsDetails:
		// Azure DevOps does not have an owner name
		to.OwnerName = types.StringNull()

		to.GitProviderType = types.StringPointerValue((*string)(gitProviderDetails.GitProviderType))
		to.OrganizationName = customtypes.NewCaseInsensitiveStringPointerValue(gitProviderDetails.OrganizationName)
		to.ProjectName = customtypes.NewCaseInsensitiveStringPointerValue(gitProviderDetails.ProjectName)
		to.RepositoryName = customtypes.NewCaseInsensitiveStringPointerValue(gitProviderDetails.RepositoryName)
		to.BranchName = types.StringPointerValue(gitProviderDetails.BranchName)
		to.DirectoryName = types.StringPointerValue(gitProviderDetails.DirectoryName)

		return nil

	case *fabcore.GitHubDetails:
		// GitHub does not have an organization name or project name
		to.OrganizationName = customtypes.NewCaseInsensitiveStringNull()
		to.ProjectName = customtypes.NewCaseInsensitiveStringNull()

		to.GitProviderType = types.StringPointerValue((*string)(gitProviderDetails.GitProviderType))
		to.OwnerName = types.StringPointerValue(gitProviderDetails.OwnerName)
		to.RepositoryName = customtypes.NewCaseInsensitiveStringPointerValue(gitProviderDetails.RepositoryName)
		to.BranchName = types.StringPointerValue(gitProviderDetails.BranchName)
		to.DirectoryName = types.StringPointerValue(gitProviderDetails.DirectoryName)

		return nil

	default:
		var diags diag.Diagnostics

		diags.AddError(
			"Unsupported Git provider type",
			fmt.Sprintf("The Git provider type '%T' is not supported.", gitProviderDetails),
		)

		return diags
	}
}
