$script:wellKnownWebServer = 'example.com'

function Write-Log {
  param (
    [Parameter(Mandatory = $true)]
    [string]$Message,

    [Parameter(Mandatory = $false)]
    [string]$Level = 'INFO',

    [Parameter(Mandatory = $false)]
    [bool]$Stop = $true
  )

  $color = switch ($Level) {
    'INFO' { 'Green' }
    'WARN' { 'Yellow' }
    'ERROR' { 'Red' }
    'DEBUG' { 'DarkMagenta' }
    default { 'Green' }
  }

  $prefix = switch ($Level) {
    'INFO' { '*' }
    'WARN' { '!' }
    'ERROR' { 'X' }
    'DEBUG' { 'D' }
    default { '*' }
  }

  Write-Host -ForegroundColor $color "[$prefix] $Message"

  if ($Stop -and $Level -eq 'ERROR') {
    exit 1
  }
}

function Install-ModuleIfNotInstalled {
  param (
    [Parameter(Mandatory = $true)]
    [string]$ModuleName
  )

  if (-not (Get-Module -Name $ModuleName -ListAvailable)) {
    try {
      Write-Log -Message "Installing module: $ModuleName" -Level 'DEBUG'
      Install-Module -Name $ModuleName -AllowClobber -Force -Scope CurrentUser -Repository PSGallery -Confirm:$false -SkipPublisherCheck -AcceptLicense
    }
    catch {
      Write-Error $_.Exception.Message
      Write-Log -Message "Unable to install module: $ModuleName" -Level 'ERROR'
    }
  }
}

function Import-ModuleIfNotImported {
  param (
    [Parameter(Mandatory = $true)]
    [string]$ModuleName
  )

  if (-not (Get-Module -Name $ModuleName)) {
    try {
      Write-Log -Message "Importing module: $ModuleName" -Level 'DEBUG'
      Import-Module -Name $ModuleName
    }
    catch {
      Write-Error $_.Exception.Message
      Write-Log -Message "Unable to import module: $ModuleName" -Level 'ERROR'
    }
  }
}

function Set-ExternalDataShare {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$ItemId,

    [Parameter(Mandatory = $true)]
    [string]$RecipientUserPrincipalName
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/externalDataShares"
  $result = $results.Response.value | Where-Object { $_.recipient.userPrincipalName -eq $RecipientUserPrincipalName } | Select-Object -First 1
  if (!$result) {
    Write-Log -Message "Creating External Data Share for Lakehouse: $ItemId" -Level 'WARN'
    $TABLES_PATH = "Tables"
    $payload = @{
      paths     = @(
        $TABLES_PATH + "/" + $wellKnown['Lakehouse'].tableName
      )
      recipient = @{
        userPrincipalName = $RecipientUserPrincipalName
      }
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/externalDataShares" -Payload $payload).Response
  }
  return $result
}

function Invoke-FabricRest {
  param (
    [Parameter(Mandatory = $false)]
    [string]$Method = 'GET',

    [Parameter(Mandatory = $true)]
    [string]$Endpoint,

    [Parameter(Mandatory = $false)]
    [object]$Payload,

    [Parameter(Mandatory = $false)]
    [int]$RetryCount = 3,

    [Parameter(Mandatory = $false)]
    [int]$RetryDelaySeconds = 30
  )

  try {
    # Retrieve the Fabric access token
    try {
      $secureAccessToken = (Get-AzAccessToken -WarningAction SilentlyContinue -AsSecureString -ResourceUrl 'https://api.fabric.microsoft.com').Token
    }
    catch {
      Write-Log -Message "Failed to retrieve access token." -Level 'ERROR'
    }

    $uri = "https://api.fabric.microsoft.com/v1/$Endpoint"
    $attempt = 0
    $response = $null
    $responseHeaders = $null
    $statusCode = $null

    while ($attempt -lt $RetryCount) {
      try {
        if ($Payload) {
          $body = $Payload | ConvertTo-Json -Depth 10 -Compress
          $response = Invoke-RestMethod -Authentication Bearer -Token $secureAccessToken -Uri $uri -Method $Method -ContentType 'application/json' -Body $body -ResponseHeadersVariable responseHeaders -StatusCodeVariable statusCode
        }
        else {
          $response = Invoke-RestMethod -Authentication Bearer -Token $secureAccessToken -Uri $uri -Method $Method -ResponseHeadersVariable responseHeaders -StatusCodeVariable statusCode
        }

        break
      }
      catch {
        $statusCode = $_.Exception.Response.StatusCode.value__

        if ($statusCode -eq 429) {
          $retryAfter = $_.Exception.Response.Headers.RetryAfter.Delta.TotalSeconds

          $retryDelaySeconds = $RetryDelaySeconds
          if ($retryAfter) {
            $retryDelaySeconds = $retryAfter
          }

          Write-Log -Message "Throttled. Waiting for $retryDelaySeconds seconds before retrying..." -Level 'DEBUG'
          Start-Sleep -Seconds $retryDelaySeconds

          $attempt++
        }
        else {
          throw $_
        }
      }
    }

    if ($attempt -ge $RetryCount) {
      Write-Log -Message "Maximum retry attempts reached. Request failed." -Level 'ERROR'
    }

    if ($statusCode -eq 200 -or $statusCode -eq 201) {
      return [PSCustomObject]@{
        Response = $response
        Headers  = $responseHeaders
      }
    }

    if ($statusCode -eq 202 -and $responseHeaders.Location -and $responseHeaders['x-ms-operation-id']) {
      $operationId = [string]$responseHeaders['x-ms-operation-id']
      Write-Log -Message "Long Running Operation initiated. Operation ID: $operationId" -Level 'DEBUG'
      $result = Get-LroResult -OperationId $operationId

      return [PSCustomObject]@{
        Response = $result.Response
        Headers  = $result.Headers
      }
    }
  }
  catch {
    Write-Log -Message $_.Exception.Message -Level 'ERROR'
  }
}

function Get-LroResult {
  param (
    [Parameter(Mandatory = $true)]
    [string]$OperationId
  )

  $operationStatus = $null
  while ($operationStatus -ne 'Succeeded') {
    $result = Invoke-FabricRest -Method 'GET' -Endpoint "operations/$OperationId"

    $operationStatus = $result.Response.status

    if ($operationStatus -eq 'Failed') {
      Write-Log -Message "Operation failed. Status: $operationStatus" -Level 'ERROR'
    }

    if ($operationStatus -ne "Succeeded") {
      $retryAfter = [int]$result.Headers['Retry-After'][0]
      Start-Sleep -Seconds $retryAfter
    }
  }

  return Invoke-FabricRest -Method 'GET' -Endpoint "operations/$OperationId/result"
}

function Set-FabricItem {
  param (
    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$Type,

    [Parameter(Mandatory = $false)]
    [object]$CreationPayload,

    [Parameter(Mandatory = $false)]
    [object]$Definition,

    [Parameter(Mandatory = $false)]
    [object]$SensitivityLabelSettings
  )

  switch ($Type) {
    'AnomalyDetector' {
      $itemEndpoint = 'anomalyDetectors'
    }
    'ApacheAirflowJob' {
      $itemEndpoint = 'apacheAirflowJobs'
    }
    'CopyJob' {
      $itemEndpoint = 'copyJobs'
    }
    'CosmosDB' {
      $itemEndpoint = 'cosmosDbDatabases'
    }
    'DataAgent' {
      $itemEndpoint = 'dataAgents'
    }
    'Dataflow' {
      $itemEndpoint = 'dataflows'
    }
    'DataPipeline' {
      $itemEndpoint = 'dataPipelines'
    }
    'DeploymentPlan' {
      $itemEndpoint = 'deploymentPlans'
    }
    'DigitalTwinBuilder' {
      $itemEndpoint = 'digitalTwinBuilders'
    }
    'DigitalTwinBuilderFlow' {
      $itemEndpoint = 'digitalTwinBuilderFlows'
    }
    'Environment' {
      $itemEndpoint = 'environments'
    }
    'Eventhouse' {
      $itemEndpoint = 'eventhouses'
    }
    'EventSchemaSet' {
      $itemEndpoint = 'eventSchemaSets'
    }
    'Eventstream' {
      $itemEndpoint = 'eventstreams'
    }
    'GraphModel' {
      $itemEndpoint = 'graphModels'
    }
    'GraphQLApi' {
      $itemEndpoint = 'GraphQLApis'
    }
    'KQLDashboard' {
      $itemEndpoint = 'kqlDashboards'
    }
    'KQLDatabase' {
      $itemEndpoint = 'kqlDatabases'
    }
    'KQLQueryset' {
      $itemEndpoint = 'kqlQuerysets'
    }
    'Lakehouse' {
      $itemEndpoint = 'lakehouses'
    }
    'Map' {
      $itemEndpoint = 'maps'
    }
    'MirroredDatabase' {
      $itemEndpoint = 'mirroredDatabases'
    }
    'MLExperiment' {
      $itemEndpoint = 'mlExperiments'
    }
    'MLModel' {
      $itemEndpoint = 'mlModels'
    }
    'MountedDataFactory' {
      $itemEndpoint = 'mountedDataFactories'
    }
    'Notebook' {
      $itemEndpoint = 'notebooks'
    }
    'Ontology' {
      $itemEndpoint = 'ontologies'
    }
    'OperationsAgent' {
      $itemEndpoint = 'operationsAgents'
    }
    'OrgApp' {
      $itemEndpoint = 'orgApps'
    }
    'OrgAppAudience' {
      $itemEndpoint = 'orgAppAudiences'
    }
    'PaginatedReport' {
      $itemEndpoint = 'paginatedReports'
    }
    'Plan' {
      $itemEndpoint = 'plans'
    }
    'Reflex' {
      $itemEndpoint = 'reflexes'
    }
    'Report' {
      $itemEndpoint = 'reports'
    }
    'SemanticModel' {
      $itemEndpoint = 'semanticModels'
    }
    'SparkJobDefinition' {
      $itemEndpoint = 'sparkJobDefinitions'
    }
    'SQLDatabase' {
      $itemEndpoint = 'sqlDatabases'
    }
    'UserDataFunction' {
      $itemEndpoint = 'userDataFunctions'
    }
    'VariableLibrary' {
      $itemEndpoint = 'variableLibraries'
    }
    'Warehouse' {
      $itemEndpoint = 'warehouses'
    }
    'WarehouseSnapshot' {
      $itemEndpoint = 'warehousesnapshots'
    }
    default {
      $itemEndpoint = 'items'
    }
  }

  If ($CreationPayload -and $Definition) {
    Write-Log -Message 'Only one of CreationPayload or Definition is allowed at time.' -Level 'ERROR'
  }

  $definitionRequired = @('Report', 'SemanticModel', 'MirroredDatabase', 'MountedDataFactory', 'Eventstream', 'PaginatedReport', 'OrgAppAudience')
  if ($Type -in $definitionRequired -and !$Definition) {
    Write-Log -Message "Definition is required for Type: $Type" -Level 'ERROR'
  }

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/$itemEndpoint"
  $result = $results.Response.value | Where-Object { $_.displayName -eq $DisplayName }
  if (!$result) {
    Write-Log -Message "Creating ${Type}: $DisplayName" -Level 'WARN'
    $payload = @{
      displayName = $DisplayName
      description = $DisplayName
    }

    if ($itemEndpoint -eq 'items') {
      $payload['type'] = $Type
    }

    if ($CreationPayload) {
      $payload['creationPayload'] = $CreationPayload
    }

    if ($Definition) {
      $payload['definition'] = $Definition
    }

    if ($SensitivityLabelSettings) {
      $payload['sensitivityLabelSettings'] = $SensitivityLabelSettings
    }

    $resultPost = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/$itemEndpoint" -Payload $payload)
    $result = $resultPost.Response
  }

  if ($SensitivityLabelSettings) {
    $result = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/items/$($result.id)").Response
    if ($result.sensitivityLabel.id -ne $SensitivityLabelSettings.labelId) {
      Write-Log -Message "Applying sensitivity label to existing ${Type}: $DisplayName" -Level 'WARN'
      $labelPayload = @{
        items   = @(@{
            id   = $result.id
            type = $result.type
          })
        labelId = $SensitivityLabelSettings.labelId
      }
      $labelResult = (Invoke-FabricRest -Method 'POST' -Endpoint 'admin/items/bulkSetLabels' -Payload $labelPayload).Response
      $labelStatus = @($labelResult.itemsChangeLabelStatus | Where-Object { $_.id -eq $result.id -and $_.type -eq $result.type })
      if ($labelStatus.Count -ne 1 -or $labelStatus[0].status -ne 'Succeeded') {
        Write-Log -Message "Failed to apply sensitivity label to ${Type}: $DisplayName. Result: $($labelResult | ConvertTo-Json -Depth 10 -Compress)" -Level 'ERROR'
      }

      $result = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/items/$($result.id)").Response
      if ($result.sensitivityLabel.id -ne $SensitivityLabelSettings.labelId) {
        Write-Log -Message "Sensitivity label verification failed for ${Type}: $DisplayName. Expected $($SensitivityLabelSettings.labelId), got $($result.sensitivityLabel.id)." -Level 'ERROR'
      }
    }
  }

  Write-Log -Message "${Type} - Name: $($result.displayName) / ID: $($result.id)"

  return $result
}

function Get-DefinitionPartBase64 {
  param (
    [Parameter(Mandatory = $true)]
    [string]$Path,

    [Parameter(Mandatory = $false)]
    [object]$Values
  )

  if (-not (Test-Path -Path $Path)) {
    Write-Log -Message "File not found: $Path" -Level 'ERROR'
  }

  $content = (Get-Content -Path $Path -Raw).Trim().ToString()

  if ($Values) {
    foreach ($value in $Values) {
      $content = $content.Replace($value.key, $value.value)
    }
  }

  return [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($content))
}

function Set-DeploymentPipeline {
  param(
    [Parameter(Mandatory = $true)]
    [string]$DisplayName
  )
  $results = Invoke-FabricRest -Method 'GET' -Endpoint "deploymentPipelines"
  $result = $results.Response.value | Where-Object { $_.displayName -eq $DisplayName }
  if (!$result) {
    Write-Log -Message "Creating Deployment Pipeline: $DisplayName" -Level 'WARN'
    $payload = @{
      displayName = $DisplayName
      description = $DisplayName
      stages      = @(
        @{
          displayName = "Development"
          description = "Development stage description"
          isPublic    = $false
        },
        @{
          displayName = "Test"
          description = "Test stage description"
          isPublic    = $false
        },
        @{
          displayName = "Production"
          description = "Production stage description"
          isPublic    = $true
        }
      )
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "deploymentPipelines" -Payload $payload).Response
  }
  else {
    $result = Invoke-FabricRest -Method 'GET' -Endpoint "deploymentPipelines/$($result.id)"
    $result = $result.Response
  }
  Write-Log -Message "Deployment Pipeline - Name: $($result.displayName) / ID: $($result.id)"

  return $result
}

function Get-TenantSettings {
  param(
    [Parameter(Mandatory = $false)]
    [string]$TenantSettingName = "DiscoverDatasetsSettingsPromoted"
  )
  $results = Invoke-FabricRest -Method 'GET' -Endpoint 'admin/tenantSettings'
  return $results.Response.value | Where-Object { $_.settingName -eq $TenantSettingName }
}

function Set-DeploymentPipelineRoleAssignment {
  param(
    [Parameter(Mandatory = $true)]
    [string]$DeploymentPipelineID,

    [Parameter(Mandatory = $true)]
    [string]$PrincipalId,

    [Parameter(Mandatory = $true)]
    [ValidateSet('User', 'Group', 'ServicePrincipal')]
    [string]$PrincipalType,

    [Parameter(Mandatory = $true)]
    [ValidateSet('Admin')]
    [string]$Role
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "deploymentPipelines/$DeploymentPipelineID/roleAssignments"
  $result = $results.Response.value | Where-Object { $_.id -eq $PrincipalId }
  if (!$result) {
    Write-Log -Message "Assigning Principal ($PrincipalType / $PrincipalId) to DeploymentPipeline: $($DeploymentPipelineID)" -Level 'WARN'
    $payload = @{
      principal = @{
        id   = $PrincipalId
        type = $PrincipalType
      }
      role      = $Role
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "deploymentPipelines/$DeploymentPipelineID/roleAssignments" -Payload $payload).Response
  }
}

function Set-FabricDomain {
  param (
    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $false)]
    [string]$ParentDomainId
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "admin/domains"
  $result = $results.Response.domains | Where-Object { $_.displayName -eq $DisplayName }
  if (!$result) {
    Write-Log -Message "Creating Domain: $DisplayName" -Level 'WARN'
    $payload = @{
      displayName = $DisplayName
      description = $DisplayName
    }

    if ($ParentDomainId) {
      $payload['parentDomainId'] = $ParentDomainId
    }

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "admin/domains" -Payload $payload).Response
  }

  if ($ParentDomainId) {
    Write-Log -Message "Child Domain - Name: $($result.displayName) / ID: $($result.id)"
  }
  else {
    Write-Log -Message "Parent Domain - Name: $($result.displayName) / ID: $($result.id)"
  }

  return $result
}

function Get-BaseName {
  param (
    [Parameter(Mandatory = $false)]
    [int]$Length = 10
  )

  $base = $Env:FABRIC_TESTACC_WELLKNOWN_NAME_BASE

  if (!$base) {
    $base = -join ((65..90) + (97..122) | Get-Random -Count $Length | ForEach-Object { [char]$_ })
  }

  return $base
}

function Get-DisplayName {
  param (
    [Parameter(Mandatory = $true)]
    [string]$Base,

    [Parameter(Mandatory = $false)]
    [string]$Prefix = $Env:FABRIC_TESTACC_WELLKNOWN_NAME_PREFIX,

    [Parameter(Mandatory = $false)]
    [string]$Suffix = $Env:FABRIC_TESTACC_WELLKNOWN_NAME_SUFFIX,

    [Parameter(Mandatory = $false)]
    [string]$Separator = '_'
  )

  $result = $Base

  # add prefix and suffix
  if ($Prefix) {
    $result = "${Prefix}${Separator}${result}"
  }

  if ($Suffix) {
    $result = "${result}${Separator}${Suffix}"
  }

  return $result
}

function Set-FabricWorkspace {
  param (
    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $true)]
    [string]$CapacityId
  )

  $workspaces = Invoke-FabricRest -Method 'GET' -Endpoint 'workspaces'
  $workspace = $workspaces.Response.value | Where-Object { $_.displayName -eq $DisplayName }
  if (!$workspace) {
    Write-Log -Message "Creating Workspace: $DisplayName" -Level 'WARN'
    $payload = @{
      displayName = $DisplayName
      description = $DisplayName
      capacityId  = $CapacityId
    }
    $workspace = (Invoke-FabricRest -Method 'POST' -Endpoint 'workspaces' -Payload $payload).Response
  }

  return $workspace
}

function Set-FabricWorkspaceCapacity {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$CapacityId
  )

  $workspace = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId"
  if ($workspace.Response.capacityId -ne $CapacityId) {
    Write-Log -Message "Assigning Workspace to Capacity ID: $CapacityId" -Level 'WARN'
    $payload = @{
      capacityId = $CapacityId
    }
    _ = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/assignToCapacity" -Payload $payload).Response
    $workspace.Response.capacityId = $CapacityId
  }

  return $workspace.Response
}

function Set-OneLakeDiagnostic {
  param (
    [Parameter(Mandatory = $true)]
    [string]$SourceWorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$DestinationWorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$DestinationLakehouseId
  )

  $settings = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$SourceWorkspaceId/onelake/settings").Response
  $diagnostics = $settings.diagnostics
  $currentLakehouse = $null

  if ($diagnostics -and $diagnostics.destination -and $diagnostics.destination.type -eq 'Lakehouse') {
    $currentLakehouse = $diagnostics.destination.lakehouse
  }

  if (
    $diagnostics -and
    $diagnostics.status -eq 'Enabled' -and
    $currentLakehouse -and
    $currentLakehouse.workspaceId -eq $DestinationWorkspaceId -and
    $currentLakehouse.itemId -eq $DestinationLakehouseId
  ) {
    Write-Log -Message "OneLake diagnostics already point to the dedicated Lakehouse: $DestinationLakehouseId"
    return
  }

  Write-Log -Message "Enabling OneLake diagnostics for Workspace ID: $SourceWorkspaceId" -Level 'WARN'
  $payload = @{
    status      = 'Enabled'
    destination = @{
      type      = 'Lakehouse'
      lakehouse = @{
        referenceType = 'ById'
        itemId        = $DestinationLakehouseId
        workspaceId   = $DestinationWorkspaceId
      }
    }
  }

  Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$SourceWorkspaceId/onelake/settings/modifyDiagnostics" -Payload $payload | Out-Null

  $updatedSettings = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$SourceWorkspaceId/onelake/settings").Response
  $updatedDiagnostics = $updatedSettings.diagnostics
  $updatedLakehouse = $null

  if ($updatedDiagnostics -and $updatedDiagnostics.destination -and $updatedDiagnostics.destination.type -eq 'Lakehouse') {
    $updatedLakehouse = $updatedDiagnostics.destination.lakehouse
  }

  if (
    -not $updatedDiagnostics -or
    $updatedDiagnostics.status -ne 'Enabled' -or
    -not $updatedLakehouse -or
    $updatedLakehouse.workspaceId -ne $DestinationWorkspaceId -or
    $updatedLakehouse.itemId -ne $DestinationLakehouseId
  ) {
    Write-Log -Message "OneLake diagnostics did not become enabled with the dedicated Lakehouse destination for Workspace ID: $SourceWorkspaceId" -Level 'ERROR'
  }
}

function Set-OneLakeImmutabilityPolicy {
  param (
    [Parameter(Mandatory = $true)]
    [string]$DestinationWorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$SourceWorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$SourceLakehouseId
  )

  $settingsEndpoint = "workspaces/$DestinationWorkspaceId/onelake/settings"
  $settings = (Invoke-FabricRest -Method 'GET' -Endpoint $settingsEndpoint).Response
  $policy = @($settings.immutabilityPolicies) | Where-Object { $_.scope -eq 'DiagnosticLogs' } | Select-Object -First 1

  if (-not $policy) {
    # Generate an event in the source workspace before seeding the destination policy.
    $oneLakeToken = (Get-AzAccessToken -WarningAction SilentlyContinue -AsSecureString -ResourceUrl 'https://storage.azure.com/').Token
    $oneLakeFilesUri = "https://onelake.dfs.fabric.microsoft.com/${SourceWorkspaceId}?resource=filesystem&directory=${SourceLakehouseId}/Files&recursive=false&maxResults=1"
    Invoke-RestMethod -Authentication Bearer -Token $oneLakeToken -Uri $oneLakeFilesUri -Method 'GET' -Headers @{ 'x-ms-version' = '2023-11-03' } -ErrorAction Stop | Out-Null

    Write-Log -Message "OneLake diagnostics can take up to one hour to start flowing. If policy setup reports WorkspaceNotSupported, rerun after diagnostic events arrive." -Level 'WARN'
    Write-Log -Message "Applying the minimum 1-day immutability policy to the dedicated OneLake diagnostics workspace." -Level 'WARN'
    $payload = @{
      scope         = 'DiagnosticLogs'
      retentionDays = 1
    }
    Invoke-FabricRest -Method 'POST' -Endpoint "$settingsEndpoint/modifyImmutabilityPolicy" -Payload $payload | Out-Null

    $settings = (Invoke-FabricRest -Method 'GET' -Endpoint $settingsEndpoint).Response
    $policy = @($settings.immutabilityPolicies) | Where-Object { $_.scope -eq 'DiagnosticLogs' } | Select-Object -First 1
  }

  if (-not $policy) {
    Write-Log -Message "OneLake immutability policy was not returned for Workspace ID: $DestinationWorkspaceId" -Level 'ERROR'
  }

  if ($null -eq $policy.retentionDays -or $policy.retentionDays -lt 1) {
    Write-Log -Message "OneLake immutability policy has an invalid retention period for Workspace ID: $DestinationWorkspaceId" -Level 'ERROR'
  }

  return $policy
}

function Set-FabricWorkspaceRoleAssignment {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [object]$SG
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/roleAssignments"
  $result = $results.Response.value | Where-Object { $_.id -eq $SG.Id }
  if (!$result) {
    Write-Log -Message "Assigning SG to Workspace: $($SG.DisplayName)" -Level 'WARN'
    $payload = @{
      principal = @{
        id   = $SG.Id
        type = 'Group'
      }
      role      = 'Admin'
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/roleAssignments" -Payload $payload).Response
  }
}

function Set-OutboundNetworkPolicy {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId
  )

  $result = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/networking/communicationPolicy"
  if ($result.Response.outbound.publicAccessRules.defaultAction -eq 'Allow') {
    Write-Log -Message "Setting Outbound Network Policy to Deny for Workspace ID: $WorkspaceId" -Level 'WARN'
    $payload = @{
      outbound = @{
        publicAccessRules = @{
          defaultAction = 'Deny'
        }
      }
    }

    $outboundNetworkTenantSettings = Get-TenantSettings -TenantSettingName 'WorkspaceBlockOutboundAccess'

    if ($outboundNetworkTenantSettings.enabled -eq $false) {
      Write-Log -Message "Configure workspace-level outbound network rules tenant setting is disabled. Please enable the 'Configure workspace-level outbound network rules' tenant setting manually in the Fabric Admin Portal." -Level 'WARN'
    }
    else {
      $result = (Invoke-FabricRest -Method 'PUT' -Endpoint "workspaces/$WorkspaceId/networking/communicationPolicy" -Payload $payload).Response
    }
  }
}

function Set-FabricGatewayVirtualNetwork {
  [CmdletBinding()]
  param(
    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $true)]
    [string]$CapacityId,

    # Inactivity time (in minutes) before the gateway goes to auto-sleep.
    # Allowed values: 30, 60, 90, 120, 150, 240, 360, 480, 720, 1440.
    [Parameter(Mandatory = $true)]
    [ValidateSet(30, 60, 90, 120, 150, 240, 360, 480, 720, 1440)]
    [int]$InactivityMinutesBeforeSleep,

    # Number of member gateways (between 1 and 7).
    [Parameter(Mandatory = $true)]
    [ValidateRange(1, 7)]
    [int]$NumberOfMemberGateways,

    # Azure virtual network details:
    [Parameter(Mandatory = $true)]
    [string]$SubscriptionId,

    [Parameter(Mandatory = $true)]
    [string]$ResourceGroupName,

    [Parameter(Mandatory = $true)]
    [string]$VirtualNetworkName,

    [Parameter(Mandatory = $true)]
    [string]$SubnetName
  )

  # Attempt to check for an existing gateway with the same display name.
  $existingGateways = Invoke-FabricRest -Method 'GET' -Endpoint "gateways"
  $result = $existingGateways.Response.value | Where-Object { $_.displayName -eq $DisplayName }
  if (!$result) {
    # Construct the payload for creating a Virtual Network gateway.
    # Refer to the API documentation for details on the request format and the Virtual Network Azure Resource.
    $payload = @{
      type                         = "VirtualNetwork"
      displayName                  = $DisplayName
      capacityId                   = $CapacityId
      inactivityMinutesBeforeSleep = $InactivityMinutesBeforeSleep
      numberOfMemberGateways       = $NumberOfMemberGateways
      virtualNetworkAzureResource  = @{
        subscriptionId     = $SubscriptionId
        resourceGroupName  = $ResourceGroupName
        virtualNetworkName = $VirtualNetworkName
        subnetName         = $SubnetName
      }
    }

    Write-Log -Message "Creating Virtual Network Gateway: $DisplayName" -Level 'WARN'
    $newGateway = Invoke-FabricRest -Method 'POST' -Endpoint "gateways" -Payload $payload
    $result = $newGateway.Response
  }

  Write-Log -Message "Gateway Virtual Network - Name: $($result.displayName) / ID: $($result.id)"
  return $result
}

function Set-FabricGatewayRoleAssignment {
  param (
    [Parameter(Mandatory = $true)]
    [string]$GatewayId,

    [Parameter(Mandatory = $true)]
    [string]$PrincipalId,

    [Parameter(Mandatory = $true)]
    [ValidateSet('User', 'Group', 'ServicePrincipal')]
    [string]$PrincipalType,

    [Parameter(Mandatory = $true)]
    [ValidateSet('Admin', 'ConnectionCreator', 'ConnectionCreatorWithResharing')]
    [string]$Role
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "gateways/$GatewayId/roleAssignments"
  $result = $results.Response.value | Where-Object { $_.id -eq $PrincipalId }
  if (!$result) {
    Write-Log -Message "Assigning Principal ($PrincipalType / $PrincipalId) to Gateway: $($GatewayId)" -Level 'WARN'
    $payload = @{
      principal = @{
        id   = $PrincipalId
        type = $PrincipalType
      }
      role      = $Role
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "gateways/$GatewayId/roleAssignments" -Payload $payload).Response
  }
}

function Set-FabricConnection {
  param(
    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $true)]
    [ValidateSet("ShareableCloud", "VirtualNetworkGateway")]
    [string]$ConnectivityType,

    [Parameter(Mandatory = $false)]
    [string]$GatewayId
  )

  # Check if connection already exists
  $connections = Invoke-FabricRest -Method 'GET' -Endpoint 'connections'
  $result = $connections.Response.value | Where-Object { $_.displayName -eq $DisplayName }

  if (!$result) {
    Write-Log -Message "Creating $ConnectivityType Web Connection: $DisplayName" -Level 'WARN'

    # Create the base Web connection payload
    $payload = @{
      connectivityType  = $ConnectivityType
      displayName       = $DisplayName
      connectionDetails = @{
        type           = "Web"
        creationMethod = "Web"
        parameters     = @(
          @{
            dataType = "Text"
            name     = "url"
            value    = 'https://example.com/'
          }
        )
      }
      privacyLevel      = "Organizational"
      credentialDetails = @{
        singleSignOnType     = "None"
        connectionEncryption = "NotEncrypted"
        skipTestConnection   = $false
        credentials          = @{
          credentialType = "Anonymous"
        }
      }
    }

    # Add gatewayId for VirtualNetworkGateway connections
    if ($ConnectivityType -eq "VirtualNetworkGateway") {
      if (!$GatewayId) {
        Write-Log -Message "GatewayId is required for VirtualNetworkGateway connections" -Level 'ERROR'
        return
      }
      $payload['gatewayId'] = $GatewayId
    }

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint 'connections' -Payload $payload).Response
  }

  Write-Log -Message "$ConnectivityType Connection - Name: $($result.displayName) / ID: $($result.id)"
  return $result
}

function Set-WellKnownSemanticModelConnectionBinding {
  param(
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$SemanticModelId,

    [Parameter(Mandatory = $true)]
    [object]$Definition,

    [Parameter(Mandatory = $true)]
    [object]$Connection
  )

  if (-not $Connection.connectionDetails.type) {
    Write-Log -Message "Connection $($Connection.id) is missing its connection type." -Level 'ERROR'
  }

  $connectionsEndpoint = "workspaces/$WorkspaceId/items/$SemanticModelId/connections"
  $connectionReferences = (Invoke-FabricRest -Method 'GET' -Endpoint $connectionsEndpoint).Response.value
  $matchingReferences = @(
    $connectionReferences | Where-Object {
      $_.connectionDetails.type -eq $Connection.connectionDetails.type -and
      $_.connectionDetails.path -like "*$script:wellKnownWebServer*"
    }
  )

  if ($matchingReferences.Count -eq 0) {
    Write-Log -Message "Updating semantic model $SemanticModelId with its Web data-source reference." -Level 'WARN'
    Invoke-FabricRest `
      -Method 'POST' `
      -Endpoint "workspaces/$WorkspaceId/semanticModels/$SemanticModelId/updateDefinition" `
      -Payload @{ definition = $Definition } | Out-Null

    $connectionReferences = (Invoke-FabricRest -Method 'GET' -Endpoint $connectionsEndpoint).Response.value
    $matchingReferences = @(
      $connectionReferences | Where-Object {
        $_.connectionDetails.type -eq $Connection.connectionDetails.type -and
        $_.connectionDetails.path -like "*$script:wellKnownWebServer*"
      }
    )
  }

  if ($matchingReferences.Count -ne 1) {
    Write-Log -Message "Expected one Web data-source reference on semantic model $SemanticModelId; found $($matchingReferences.Count)." -Level 'ERROR'
  }

  $connectionDetails = $matchingReferences[0].connectionDetails
  $binding = $matchingReferences[0]

  if ($binding.id -ne $Connection.id -or $binding.connectivityType -ne 'ShareableCloud') {
    $payload = @{
      connectionBinding = @{
        id                = $Connection.id
        connectivityType  = 'ShareableCloud'
        connectionDetails = @{
          path = $connectionDetails.path
          type = $connectionDetails.type
        }
      }
    }

    Invoke-FabricRest `
      -Method 'POST' `
      -Endpoint "workspaces/$WorkspaceId/semanticModels/$SemanticModelId/bindConnection" `
      -Payload $payload | Out-Null

    $connectionReferences = (Invoke-FabricRest -Method 'GET' -Endpoint $connectionsEndpoint).Response.value
    $binding = $connectionReferences | Where-Object {
      $_.connectionDetails.path -eq $connectionDetails.path -and
      $_.connectionDetails.type -eq $connectionDetails.type
    } | Select-Object -First 1
  }

  if (-not $binding -or $binding.id -ne $Connection.id -or $binding.connectivityType -ne 'ShareableCloud') {
    Write-Log -Message "Failed to bind semantic model $SemanticModelId to Shareable Cloud connection $($Connection.id)." -Level 'ERROR'
  }

  return @{
    path = $connectionDetails.path
    type = $connectionDetails.type
  }
}

function Set-FabricConnectionRoleAssignment {
  param (
    [Parameter(Mandatory = $true)]
    [string]$ConnectionId,

    [Parameter(Mandatory = $true)]
    [string]$PrincipalId,

    [Parameter(Mandatory = $true)]
    [ValidateSet('User', 'Group', 'ServicePrincipal')]
    [string]$PrincipalType,

    [Parameter(Mandatory = $true)]
    [ValidateSet('Owner')]
    [string]$Role
  )

  $results = Invoke-FabricRest -Method 'GET' -Endpoint "connections/$ConnectionId/roleAssignments"
  $result = $results.Response.value | Where-Object { $_.id -eq $PrincipalId }
  if (!$result) {
    Write-Log -Message "Assigning Principal ($PrincipalType / $PrincipalId) to Connection: $($ConnectionId)" -Level 'WARN'
    $payload = @{
      principal = @{
        id   = $PrincipalId
        type = $PrincipalType
      }
      role      = $Role
    }
    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "connections/$ConnectionId/roleAssignments" -Payload $payload).Response
  }
  return $result
}

function Set-AzureVirtualNetwork {
  param(
    [Parameter(Mandatory = $true)]
    [string]$ResourceGroupName,

    [Parameter(Mandatory = $true)]
    [string]$VNetName,

    [Parameter(Mandatory = $true)]
    [string]$Location,

    [Parameter(Mandatory = $true)]
    [string[]]$AddressPrefixes,

    [Parameter(Mandatory = $true)]
    [string]$SubnetName,

    [Parameter(Mandatory = $true)]
    [string[]]$SubnetAddressPrefixes,

    [Parameter(Mandatory = $true)]
    [object]$SG
  )

  # Attempt to get the existing Virtual Network
  try {
    $vnet = Get-AzVirtualNetwork -Name $VNetName -ResourceGroupName $ResourceGroupName -ErrorAction Stop
  }
  catch {
    # VNet does not exist, so create it
    Write-Log -Message "Creating Azure VNet: $VNetName in Resource Group: $ResourceGroupName" -Level 'WARN'
    $subnetConfig = New-AzVirtualNetworkSubnetConfig `
      -Name $SubnetName `
      -AddressPrefix $SubnetAddressPrefixes `

    $subnetConfig = Add-AzDelegation `
      -Name 'PowerPlatformVnetAccess' `
      -ServiceName 'Microsoft.PowerPlatform/vnetaccesslinks' `
      -Subnet $subnetConfig

    $vnet = New-AzVirtualNetwork `
      -Name $VNetName `
      -ResourceGroupName $ResourceGroupName `
      -Location $Location `
      -AddressPrefix $AddressPrefixes `
      -Subnet $subnetConfig

    # Commit creation
    $vnet = $vnet | Set-AzVirtualNetwork
    Write-Log -Message "Created Azure VNet: $VNetName" -Level 'INFO'
  }

  # If the VNet already exists, check for the subnet
  $subnet = $vnet.Subnets | Where-Object { $_.Name -eq $SubnetName }
  if (-not $subnet) {
    # Subnet does not exist; add one with the delegation
    Write-Log -Message "Adding subnet '$SubnetName' with delegation 'Microsoft.PowerPlatform/vnetaccesslinks' to VNet '$VNetName'." -Level 'WARN'
    $subnetConfig = New-AzVirtualNetworkSubnetConfig `
      -Name $SubnetName `
      -AddressPrefix $SubnetAddressPrefixes `

    $subnetConfig = Add-AzDelegation `
      -Name 'PowerPlatformVnetAccess' `
      -ServiceName 'Microsoft.PowerPlatform/vnetaccesslinks' `
      -Subnet $subnetConfig

    $vnet = $vnet | Set-AzVirtualNetwork
  }
  else {
    # Subnet exists; ensure it has the correct delegation
    $existingDelegation = $subnet.Delegations | Where-Object { $_.ServiceName -eq 'Microsoft.PowerPlatform/vnetaccesslinks' }
    if (-not $existingDelegation) {
      Write-Log -Message "Subnet '$SubnetName' found but missing delegation to 'Microsoft.PowerPlatform/vnetaccesslinks'. Adding Microsoft.PowerPlatform/vnetaccesslinks delegation..." -Level 'WARN'

      $subnetConfig = Add-AzDelegation `
        -Name 'PowerPlatformVnetAccess' `
        -ServiceName 'Microsoft.PowerPlatform/vnetaccesslinks' `
        -Subnet $subnet

      $vnet = $vnet | Set-AzVirtualNetwork
      Write-Log -Message "Added missing delegation to subnet '$SubnetName'." -Level 'INFO'
    }
  }
  Write-Log -Message "Az Virtual Network - Name: $($vnet.Name)"

  $userPrincipalName = $azContext.Account.Id
  $principal = Get-AzADUser -UserPrincipalName $userPrincipalName

  # Check if the principal already has the Network Contributor role on the VNet, if not then assign it.
  $existingAssignment = Get-AzRoleAssignment -Scope $vnet.Id -ObjectId $principal.Id -ErrorAction SilentlyContinue | Where-Object {
    $_.RoleDefinitionName -eq "Network Contributor"
  }
  Write-Log "Assigning Network Contributor role to the principal on the virtual network $($VNetName)"
  if (!$existingAssignment) {
    New-AzRoleAssignment -ObjectId $principal.Id -RoleDefinitionName "Network Contributor" -Scope $vnet.Id
  }

  # Check if the spns SG already has the Network Contributor role on the VNet, if not then assign it.
  $existingAssignment = Get-AzRoleAssignment -Scope $vnet.Id -ObjectId $SG.Id -ErrorAction SilentlyContinue | Where-Object {
    $_.RoleDefinitionName -eq "Network Contributor"
  }
  Write-Log "Assigning Network Contributor role to the spns security group $($SG.DisplayName) on the virtual network $($VNetName)"
  if (!$existingAssignment) {
    New-AzRoleAssignment -ObjectId $SG.Id -RoleDefinitionName "Network Contributor" -Scope $vnet.Id
  }

  return $vnet
}

function Set-AzureDataFactory {
  param(
    [Parameter(Mandatory = $true)]
    [string]$ResourceGroupName,

    [Parameter(Mandatory = $true)]
    [string]$DataFactoryName,

    [Parameter(Mandatory = $true)]
    [string]$Location,

    [Parameter(Mandatory = $true)]
    [object]$SG
  )

  # Register the Microsoft.DataFactory resource provider
  $df = Get-AzResourceProvider -ProviderNamespace "Microsoft.DataFactory"
  if ($df.RegistrationState -ne 'Registered') {
    Write-Log -Message "Registering Microsoft.DataFactory resource provider" -Level 'WARN'
    Register-AzResourceProvider -ProviderNamespace "Microsoft.DataFactory"
  }
  else {
    Write-Log -Message "Microsoft.DataFactory resource provider already registered" -Level 'INFO'
  }

  # Attempt to get the existing Data Factory
  try {
    $dataFactory = Get-AzDataFactoryV2 -ResourceGroupName $ResourceGroupName -Name $DataFactoryName -ErrorAction Stop
  }
  catch {
    # Data Factory does not exist, so create it
    Write-Log -Message "Creating Data Factory: $DataFactoryName in Resource Group: $ResourceGroupName" -Level 'WARN'
    $dataFactory = Set-AzDataFactoryV2 -ResourceGroupName $ResourceGroupName -Name $DataFactoryName -Location $Location
    Write-Log -Message "Created Data Factory: $DataFactoryName" -Level 'INFO'
  }

  Write-Log -Message "Az Data Factory - Name: $($dataFactory.DataFactoryName)"

  $userPrincipalName = $azContext.Account.Id
  $principal = Get-AzADUser -UserPrincipalName $userPrincipalName

  # Check if the principal already has the Data Factory Contributor role on the Data Factory, if not then assign it.
  $existingAssignment = Get-AzRoleAssignment -Scope $dataFactory.DataFactoryId -ObjectId $principal.Id -ErrorAction SilentlyContinue | Where-Object {
    $_.RoleDefinitionName -eq "Data Factory Contributor"
  }
  Write-Log "Assigning Data Factory Contributor role to the principal on the Data Factory $($dataFactory.DataFactoryName)"
  if (!$existingAssignment) {
    New-AzRoleAssignment -ObjectId $principal.Id -RoleDefinitionName "Data Factory Contributor" -Scope $dataFactory.DataFactoryId
  }

  # Check if the spns SG already has the Data Factory Contributor role on the Data Factory, if not then assign it.
  $existingAssignment = Get-AzRoleAssignment -Scope $dataFactory.DataFactoryId -ObjectId $SG.Id -ErrorAction SilentlyContinue | Where-Object {
    $_.RoleDefinitionName -eq "Data Factory Contributor"
  }
  Write-Log "Assigning Data Factory Contributor role to the spns security group $($SG.DisplayName) on the Data Factory $($dataFactory.DataFactoryName)"
  if (!$existingAssignment) {
    New-AzRoleAssignment -ObjectId $SG.Id -RoleDefinitionName "Data Factory Contributor" -Scope $dataFactory.DataFactoryId
  }

  return $dataFactory
}

function Set-Shortcut {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,
    # The unique identifier of the data item (e.g., lakehouse ID)
    [Parameter(Mandatory = $true)]
    [string]$ItemId,
    # OneLake data source payload
    [Parameter(Mandatory = $true)]
    [object]$Payload
  )

  # Attempt to get the existing shortcut
  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/shortcuts"
  $result = $results.Response.value | Where-Object { $_.name -eq $Payload.name -and ($_.path.TrimStart('/') -eq $Payload.path.TrimStart('/')) }

  if (!$result) {
    # Shortcut does not exist, so create it
    Write-Log -Message "Creating Shortcut: $($Payload.name)" -Level 'INFO'

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/shortcuts" -Payload $Payload).Response
  }
  $result.path = $result.path.TrimStart('/')
  Write-Log -Message "Shortcut - Name: $($result.name) / Path: $($result.path)"

  return $result
}

function Set-FabricFolder {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,

    [Parameter(Mandatory = $true)]
    [string]$DisplayName,

    [Parameter(Mandatory = $false)]
    [string]$ParentFolderId
  )
  # Attempt to get the existing folder
  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/folders"

  if (!$ParentFolderId) {
    # Looking for a root folder - folder that doesn't have parentFolderId property
    $result = $results.Response.value | Where-Object { $_.displayName -eq $DisplayName -and -not $_.parentFolderId } | Select-Object -First 1
  }
  else {
    # Looking for a subfolder with a specific parentFolderId
    $result = $results.Response.value | Where-Object { $_.displayName -eq $DisplayName -and $_.parentFolderId -eq $ParentFolderId } | Select-Object -First 1
  }

  if (!$result) {
    # Folder does not exist, so create it
    Write-Log -Message "Creating Folder: $DisplayName" -Level 'INFO'

    $payload = @{
      displayName    = $DisplayName
      parentFolderId = $ParentFolderId
    }

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/folders" -Payload $payload).Response
  }
  Write-Log -Message "Folder - Name: $($result.displayName) / ParentFolderId: $($result.parentFolderId)"

  return $result
}

function Set-ItemJobScheduler {
  param (
    [Parameter(Mandatory = $true)]
    [string]$WorkspaceId,
    [Parameter(Mandatory = $true)]
    [string]$ItemId,
    [Parameter(Mandatory = $true)]
    [string]$JobType,
    [Parameter(Mandatory = $true)]
    [object]$Payload
  )

  # Attempt to get an existing item schedule - will get the first occurrence of our payload type and item id
  $results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/jobs/$JobType/schedules"
  $result = $results.Response.value | Where-Object { $_.configuration.type -eq $Payload.configuration.type } | Select-Object -First 1

  if (!$result) {
    # Item Schedule does not exist, so create it
    Write-Log -Message "Creating $($Payload.configuration.type) Item Schedule" -Level 'INFO'

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$WorkspaceId/items/$ItemId/jobs/$JobType/schedules" -Payload $Payload).Response
  }
  Write-Log -Message "Item Schedule - Id: $($result.id)"

  return $result
}


# Define an array of modules to install
$modules = @('Az.Accounts', 'Az.Resources', 'Az.Storage', 'Az.Fabric', 'Az.KeyVault', 'pwsh-dotenv', 'ADOPS', 'Az.Network', 'Az.DataFactory', 'Az.Sql', 'SqlServer')

# Loop through each module and install if not installed
foreach ($module in $modules) {
  Install-ModuleIfNotInstalled -ModuleName $module
  Import-ModuleIfNotImported -ModuleName $module
}

# Import the .env file into the environment variables
if (Test-Path -Path './wellknown.env') {
  Import-Dotenv -Path ./wellknown.env -AllowClobber
}

if (
  !$Env:FABRIC_TESTACC_WELLKNOWN_ENTRA_TENANT_ID -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_AZDO_ORGANIZATION_NAME -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_NAME_PREFIX -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_AZURE_LOCATION -or
  !$Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_NAME
) {
  Write-Log -Message @'
  FABRIC_TESTACC_WELLKNOWN_ENTRA_TENANT_ID,
  FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID,
  FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME,
  FABRIC_TESTACC_WELLKNOWN_AZDO_ORGANIZATION_NAME,
  FABRIC_TESTACC_WELLKNOWN_NAME_PREFIX,
  FABRIC_TESTACC_WELLKNOWN_AZURE_LOCATION,
  and FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_NAME
  are required environment variables.
'@ `
    -Level 'ERROR'
}

# Check if already logged in to Azure, if not then login
$azContext = Get-AzContext
if (!$azContext -or $azContext.Tenant.Id -ne $Env:FABRIC_TESTACC_WELLKNOWN_ENTRA_TENANT_ID -or $azContext.Subscription.Id -ne $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID) {
  Write-Log -Message 'Logging in to Azure.' -Level 'DEBUG'
  Connect-AzAccount -Tenant $Env:FABRIC_TESTACC_WELLKNOWN_ENTRA_TENANT_ID -SubscriptionId $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID -UseDeviceAuthentication
  $azContext = Get-AzContext
  # Disconnect-AzAccount
}
# $currentUser = Get-AzADUser -SignedIn

# Logged in to Azure DevOps
Write-Log -Message 'Logging in to Azure DevOps.' -Level 'DEBUG'
$secureAccessToken = (Get-AzAccessToken -WarningAction SilentlyContinue -AsSecureString -ResourceUrl '499b84ac-1321-427f-aa17-267ca6975798').Token
$unsecureAccessToken = $secureAccessToken | ConvertFrom-SecureString -AsPlainText
$azdoContext = Connect-ADOPS -TenantId $azContext.Tenant.Id -Organization $Env:FABRIC_TESTACC_WELLKNOWN_AZDO_ORGANIZATION_NAME -OAuthToken $unsecureAccessToken

$SPNS_SG = Get-AzADGroup -DisplayName $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_NAME

$wellKnown = @{}

# Get Fabric Capacity ID
$capacities = Invoke-FabricRest -Method 'GET' -Endpoint 'capacities'
$capacity = $capacities.Response.value | Where-Object { $_.displayName -eq $Env:FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME }
if (!$capacity) {
  Write-Log -Message "Fabric Capacity: $($Env:FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME)"
}
Write-Log -Message "Fabric Capacity - Name: $($Env:FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME) / ID: $($capacity.id)"
$wellKnown['Capacity'] = @{
  id          = $capacity.id
  displayName = $capacity.displayName
  sku         = $capacity.sku
}

$itemNaming = @{
  'AnomalyDetector'                 = 'ad'
  'ApacheAirflowJob'                = 'aaj'
  'AzureDataFactory'                = 'adf'
  'AzureSqlServer'                  = 'sql'
  'CopyJob'                         = 'cj'
  'CosmosDB'                        = 'cdb'
  'Dashboard'                       = 'dash'
  'DataAgent'                       = 'da'
  'Dataflow'                        = 'df'
  'Datamart'                        = 'dm'
  'DataPipeline'                    = 'dp'
  'DeploymentPipeline'              = 'deployp'
  'DeploymentPlan'                  = 'deployplan'
  'DigitalTwinBuilder'              = 'dtb'
  'DigitalTwinBuilderFlow'          = 'dtbf'
  'Environment'                     = 'env'
  'Eventhouse'                      = 'eh'
  'EventSchemaSet'                  = 'ess'
  'Eventstream'                     = 'es'
  'Folder'                          = 'fld'
  'FolderRS1'                       = 'fldrs1'
  'FolderRS2'                       = 'fldrs2'
  'GraphModel'                      = 'gm'
  'GraphQLApi'                      = 'gql'
  'KQLDashboard'                    = 'kqldash'
  'KQLDatabase'                     = 'kqldb'
  'KQLQueryset'                     = 'kqlqs'
  'Lakehouse'                       = 'lh'
  'Map'                             = 'map'
  'MirroredDatabase'                = 'mdb'
  'MirroredWarehouse'               = 'mwh'
  'MLExperiment'                    = 'mle'
  'MLModel'                         = 'mlm'
  'MountedDataFactory'              = 'mdf'
  'Notebook'                        = 'nb'
  'Ontology'                        = 'ont'
  'OperationsAgent'                 = 'oa'
  'OrgApp'                          = 'orgapp'
  'OrgAppAudience'                  = 'orgappaud'
  'Shortcut'                        = 'srt'
  'PaginatedReport'                 = 'prpt'
  'Plan'                            = 'plan'
  'Reflex'                          = 'rx'
  'Report'                          = 'rpt'
  'SemanticModel'                   = 'sm'
  'SemanticModelConnectionBinding'  = 'smcb'
  'SparkJobDefinition'              = 'sjd'
  'SQLDatabase'                     = 'sqldb'
  'SQLEndpoint'                     = 'sqle'
  'UserDataFunction'                = 'udf'
  'Warehouse'                       = 'wh'
  'WarehouseSnapshot'               = 'whs'
  'WorkspaceDS'                     = 'wsds'
  'WorkspaceOneLakeTierDS'          = 'oltds'
  'WorkspaceOAP'                    = 'wsoap'
  'WorkspaceIAP'                    = 'wsiap'
  'WorkspaceRS'                     = 'wsrs'
  'OneLakeTierLakehouse'            = 'onelake'
  'WorkspaceMPE'                    = 'wsmpe'
  'WorkspaceCMK'                    = 'wscmk'
  'WorkspaceOneLakeImmutability'    = 'wsimm'
  'LakehouseOneLakeImmutability'    = 'lhimm'
  'WorkspaceOneLakeDiagnosticSource' = 'wsdsrc'
  'LakehouseOneLakeDiagnosticSource' = 'lhdsrc'
  'DomainParent'                    = 'parent'
  'DomainChild'                     = 'child'
  'EntraServicePrincipal'           = 'sp'
  'EntraGroup'                      = 'grp'
  'AzDOProject'                     = 'proj'
  'VariableLibrary'                 = 'varlib'
  'VirtualNetwork01'                = 'vnet01'
  'VirtualNetwork02'                = 'vnet02'
  'VirtualNetworkSubnet'            = 'subnet'
  'GatewayVirtualNetwork'           = 'gvnet'
  'ManagedPrivateEndpoint'          = 'mpe'
  'StorageAccount'                  = 'st'
  'ResourceGroup'                   = 'rg'
  'KeyVault'                        = 'kv'
  'FabricCapacity'                  = 'fc'
  'ShareableCloudConnection'        = 'sccweb'
  'VirtualNetworkGatewayConnection' = 'vngweb'
}

$baseName = Get-BaseName
$Env:FABRIC_TESTACC_WELLKNOWN_NAME_BASE = $baseName

# Save env vars wellknown.env file
$envVarNames = @(
  'FABRIC_TESTACC_WELLKNOWN_ENTRA_TENANT_ID',
  'FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID',
  'FABRIC_TESTACC_WELLKNOWN_AZURE_LOCATION',
  'FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_NAME',
  'FABRIC_TESTACC_WELLKNOWN_FABRIC_CAPACITY_NAME',
  'FABRIC_TESTACC_WELLKNOWN_AZDO_ORGANIZATION_NAME',
  'FABRIC_TESTACC_WELLKNOWN_NAME_PREFIX',
  'FABRIC_TESTACC_WELLKNOWN_NAME_SUFFIX',
  'FABRIC_TESTACC_WELLKNOWN_NAME_BASE',
  'FABRIC_TESTACC_WELLKNOWN_SPN_NAME',
  'FABRIC_TESTACC_WELLKNOWN_GITHUB_CONNECTION_ID'
  'FABRIC_TESTACC_WELLKNOWN_AZDO_CONNECTION_ID'
  'FABRIC_TESTACC_WELLKNOWN_SQL_SERVER_CONNECTION_ID'
  'FABRIC_TESTACC_WELLKNOWN_SENSITIVITY_LABEL_ID'
)

$envVars = $envVarNames | ForEach-Object {
  $envVarName = $_
  if (Test-Path "Env:${envVarName}") {
    $value = (Get-ChildItem "Env:${envVarName}").Value
    "$envVarName=`"$value`""
  }
}

$envVars -join "`n" | Set-Content -Path './wellknown.env' -Force -NoNewline -Encoding utf8

$displayName = Get-DisplayName -Base $baseName

# Create WorkspaceMPE if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceMPE'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceMPE to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceMPE - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceMPE'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}
# Assign SPN to WorkspaceMPE if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# Create WorkspaceOAP if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceOAP'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceOAP to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceOAP - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceOAP'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}
# Assign SPN to WorkspaceOAP if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG
# Set Outbound Network Policy to Deny
Set-OutboundNetworkPolicy -WorkspaceId $workspace.id

# Create WorkspaceIAP if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceIAP'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceIAP to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceIAP - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceIAP'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}
# Assign SPN to WorkspaceIAP if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# Create WorkspaceRS if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceRS'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceRS to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceRS - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceRS'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}

# Assign SPN to WorkspaceRS if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# Create WorkspaceDS if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceDS'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceDS to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceDS - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceDS'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}

# Assign SPN to WorkspaceDS if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# An empty Lakehouse provisions OneLake storage for the read-only fixture.
# Create WorkspaceOneLakeTierDS if not exists
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceOneLakeTierDS'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceOneLakeTierDS - Name: $($workspace.displayName) / ID: $($workspace.id)"
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

$displayNameTemp = "${displayName}_$($itemNaming['OneLakeTierLakehouse'])"
$item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $workspace.id -Type 'Lakehouse'
$wellKnown['LakehouseOneLakeTierDS'] = @{
  id          = $item.id
  displayName = $item.displayName
  description = $item.description
}

$oneLakeTierResponse = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$($workspace.id)/onelake/settings/modifyDefaultTier?defaultTier=Hot").Response
if ($oneLakeTierResponse.defaultTier -ne 'Hot') {
  Write-Log -Message "Failed to set the OneLake default tier to Hot for WorkspaceOneLakeTierDS." -Level 'ERROR'
}

$wellKnown['WorkspaceOneLakeTierDS'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
  defaultTier = $oneLakeTierResponse.defaultTier
}

# Create WorkspaceCMK if not exists
# Kept empty on purpose: CMK cannot be enabled on a workspace that contains items unsupported by customer-managed keys.
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceCMK'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id

# Assign WorkspaceCMK to Capacity if not already assigned or assigned to a different capacity
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceCMK - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceCMK'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}

# Assign SPN to WorkspaceCMK if not already assigned
Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# Create a dedicated workspace for immutable OneLake diagnostic logs
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceOneLakeImmutability'])"
$workspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id
$workspace = Set-FabricWorkspaceCapacity -WorkspaceId $workspace.id -CapacityId $capacity.id

Write-Log -Message "WorkspaceOneLakeImmutability - Name: $($workspace.displayName) / ID: $($workspace.id)"
$wellKnown['WorkspaceOneLakeImmutability'] = @{
  id          = $workspace.id
  displayName = $workspace.displayName
  description = $workspace.description
}

Set-FabricWorkspaceRoleAssignment -WorkspaceId $workspace.id -SG $SPNS_SG

# Create the dedicated Lakehouse that receives diagnostics
$displayNameTemp = "${displayName}_$($itemNaming['LakehouseOneLakeImmutability'])"
$item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceOneLakeImmutability'].id -Type 'Lakehouse'
$wellKnown['LakehouseOneLakeImmutability'] = @{
  id          = $item.id
  displayName = $item.displayName
  description = $item.description
}

# The immutability API requires logs from another workspace.
$displayNameTemp = "${displayName}_$($itemNaming['WorkspaceOneLakeDiagnosticSource'])"
$diagnosticSourceWorkspace = Set-FabricWorkspace -DisplayName $displayNameTemp -CapacityId $capacity.id
$diagnosticSourceWorkspace = Set-FabricWorkspaceCapacity -WorkspaceId $diagnosticSourceWorkspace.id -CapacityId $capacity.id

$displayNameTemp = "${displayName}_$($itemNaming['LakehouseOneLakeDiagnosticSource'])"
$diagnosticSourceLakehouse = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $diagnosticSourceWorkspace.id -Type 'Lakehouse'

Set-OneLakeDiagnostic `
  -SourceWorkspaceId $diagnosticSourceWorkspace.id `
  -DestinationWorkspaceId $wellKnown['WorkspaceOneLakeImmutability'].id `
  -DestinationLakehouseId $wellKnown['LakehouseOneLakeImmutability'].id

# Define an array of item types to create
$itemTypes = @('ApacheAirflowJob', 'CopyJob', 'CosmosDB', 'DataAgent', 'Dataflow', 'DataPipeline', 'DeploymentPlan', 'DigitalTwinBuilder', 'Environment', 'Eventhouse', 'EventSchemaSet', 'GraphModel', 'GraphQLApi', 'KQLDashboard', 'KQLQueryset', 'Lakehouse', 'Map', 'MLExperiment', 'MLModel', 'Notebook', 'Ontology', 'OperationsAgent', 'OrgApp', 'Plan', 'Reflex', 'SparkJobDefinition', 'SQLDatabase', 'UserDataFunction', 'VariableLibrary', 'Warehouse')

# Deployment Plan (preview) items can only be created when the 'ArtifactDeploymentPlanPreview' tenant setting is enabled
$deploymentPlanTenantSettings = Get-TenantSettings -TenantSettingName 'ArtifactDeploymentPlanPreview'
if ($deploymentPlanTenantSettings.enabled -eq $false) {
  Write-Log -Message "Users can create deployment plan (preview) items tenant setting is disabled. Skipping DeploymentPlan creation; the DeploymentPlan acceptance tests will fail until it is enabled. Please enable the 'Users can create deployment plan (preview) items' tenant setting manually in the Fabric Admin Portal and re-run the script." -Level 'WARN'
  $itemTypes = $itemTypes | Where-Object { $_ -ne 'DeploymentPlan' }
}

# Loop through each item type and create if not exists
foreach ($itemType in $itemTypes) {

  $sensitivityLabelSettings = $null
  if ($itemType -eq 'KQLDashboard' -and $Env:FABRIC_TESTACC_WELLKNOWN_SENSITIVITY_LABEL_ID) {
    $sensitivityLabelSettings = @{
      labelId                       = [guid]::Parse($Env:FABRIC_TESTACC_WELLKNOWN_SENSITIVITY_LABEL_ID).ToString()
      sensitivityLabelApplyStrategy = 'ApplyOrFail'
    }
  }

  $displayNameTemp = "${displayName}_$($itemNaming[$itemType])"
  $item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type $itemType -SensitivityLabelSettings $sensitivityLabelSettings
  $wellKnown[$itemType] = @{
    id          = $item.id
    displayName = $item.displayName
    description = $item.description
  }

  if ($itemType -eq 'KQLDashboard') {
    $wellKnown[$itemType]['sensitivityLabel'] = $item.sensitivityLabel
  }
}

# Create DigitalTwinBuilderFlow if not exists

if (-not $wellKnown.ContainsKey('DigitalTwinBuilder') -or
  -not $wellKnown['DigitalTwinBuilder'] -or
  -not $wellKnown['DigitalTwinBuilder'].id) {
  Write-Log -Message "DigitalTwinBuilder was not created successfully. Cannot create DigitalTwinBuilderFlow without a valid DigitalTwinBuilder id." -Level 'ERROR'
}
else {
  $displayNameTemp = "${displayName}_$($itemNaming['DigitalTwinBuilderFlow'])"
  $creationPayload = @{
    digitalTwinBuilderItemReference = @{
      workspaceID   = $wellKnown['WorkspaceDS'].id
      referenceType = 'ById'
      itemID        = $wellKnown['DigitalTwinBuilder'].id
    }
  }

  $item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'DigitalTwinBuilderFlow' -CreationPayload $creationPayload
  $wellKnown['DigitalTwinBuilderFlow'] = @{
    id          = $item.id
    displayName = $item.displayName
    description = $item.description
  }
}

# Create OrgAppAudience if not exists (requires OrgApp in the same workspace)
if (-not $wellKnown.ContainsKey('OrgApp') -or
  -not $wellKnown['OrgApp'] -or
  -not $wellKnown['OrgApp'].id) {
  Write-Log -Message "OrgApp was not created successfully. Cannot create OrgAppAudience without a valid OrgApp id." -Level 'ERROR'
}
else {
  $displayNameTemp = "${displayName}_$($itemNaming['OrgAppAudience'])"
  $definition = @{
    parts = @(
      @{
        path        = 'definition.json'
        payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/org_app_audience/definition.json.tmpl' -Values @(
          @{ key = '{{ .ParentAppId }}'; value = $wellKnown['OrgApp'].id }
          @{ key = '{{ .HasAccessToHiddenContent }}'; value = 'false' }
          @{ key = '{{ .TabOrder }}'; value = '1' }
        )
        payloadType = 'InlineBase64'
      }
    )
  }

  $item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'OrgAppAudience' -Definition $definition
  $wellKnown['OrgAppAudience'] = @{
    id          = $item.id
    displayName = $item.displayName
    description = $item.description
  }
}

# Create KQLDatabase if not exists
$displayNameTemp = "${displayName}_$($itemNaming['KQLDatabase'])"
$creationPayload = @{
  databaseType           = 'ReadWrite'
  parentEventhouseItemId = $wellKnown['Eventhouse'].id
}
$kqlDatabase = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'KQLDatabase' -CreationPayload $creationPayload
$wellKnown['KQLDatabase'] = @{
  id          = $kqlDatabase.id
  displayName = $kqlDatabase.displayName
  description = $kqlDatabase.description
}

# Create Lakehouse in WorkspaceRS for fabric_shortcut resource acc tests
$displayNameTemp = "$displayName_$($itemNaming['Lakehouse'])"
$item = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceRS'].id -Type 'Lakehouse'
$wellKnown['LakehouseRS'] = @{
  id          = $item.id
  displayName = $item.displayName
  description = $item.description
}

$results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceRS'].id)/lakehouses/$($wellKnown['LakehouseRS']['id'])/tables"
$result = $results.Response.data | Where-Object { $_.name -eq 'publicholidays' }
if (!$result) {
  Write-Log -Message "!!! Please go to the Lakehouse inside Workspace: $($wellKnown['WorkspaceRS'].displayName) and manually run 'Start with sample data' -> 'Public holidays' to populate the data !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "OneLake Data Access Security feature is not enabled for Lakehouse. Please go to the Lakehouse inside Workspace: $($wellKnown['WorkspaceRS'].displayName) and manually turn on this feature by clicking 'Manage OneLake data access'." -Level 'ERROR' -Stop $false
  Write-Log -Message "Lakehouse: https://app.fabric.microsoft.com/groups/$($wellKnown['WorkspaceRS'].id)/lakehouses/$($wellKnown['LakehouseRS']['id'])" -Level 'WARN'
}


# Create MirroredDatabase if not exists
$displayNameTemp = "${displayName}_$($itemNaming['MirroredDatabase'])"
$definition = @{
  parts = @(
    @{
      path        = "mirroring.json"
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/mirrored_database/mirroring.json.tmpl' -Values @(@{ key = '{{ .DEFAULT_SCHEMA }}'; value = 'dbo' })
      payloadType = 'InlineBase64'
    }
  )
}
$mirroredDatabase = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'MirroredDatabase' -Definition $definition
$wellKnown['MirroredDatabase'] = @{
  id          = $mirroredDatabase.id
  displayName = $mirroredDatabase.displayName
  description = $mirroredDatabase.description
}

# Create SemanticModel if not exists
$displayNameTemp = "${displayName}_$($itemNaming['SemanticModel'])"
$semanticModelDefinition = @{
  parts = @(
    @{
      path        = 'definition.pbism'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/semantic_model_tmsl/definition.pbism'
      payloadType = 'InlineBase64'
    }
    @{
      path        = 'model.bim'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/semantic_model_tmsl/model.bim.tmpl' -Values @(@{ key = '{{ .ColumnName }}'; value = 'ColumnTest1' })
      payloadType = 'InlineBase64'
    }
  )
}

$semanticModel = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'SemanticModel' -Definition $semanticModelDefinition
$wellKnown['SemanticModel'] = @{
  id          = $semanticModel.id
  displayName = $semanticModel.displayName
  description = $semanticModel.description
}

# Create a SemanticModel with an external Web source for connection binding acceptance tests
$semanticModelConnectionBindingDisplayName = "${displayName}_$($itemNaming['SemanticModelConnectionBinding'])"
$semanticModelConnectionBindingDefinition = @{
  parts = @(
    @{
      path        = 'definition.pbism'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/semantic_model_tmsl/definition.pbism'
      payloadType = 'InlineBase64'
    }
    @{
      path        = 'model.bim'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/semantic_model_connection_binding/model.bim.tmpl' -Values @(
        @{ key = '<< .WEB_SERVER >>'; value = $script:wellKnownWebServer }
      )
      payloadType = 'InlineBase64'
    }
  )
}
$semanticModelConnectionBinding = Set-FabricItem -DisplayName $semanticModelConnectionBindingDisplayName -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'SemanticModel' -Definition $semanticModelConnectionBindingDefinition
$wellKnown['SemanticModelConnectionBinding'] = @{
  id          = $semanticModelConnectionBinding.id
  displayName = $semanticModelConnectionBinding.displayName
  description = $semanticModelConnectionBinding.description
}

# Create Report if not exists
$displayNameTemp = "${displayName}_$($itemNaming['Report'])"
$definition = @{
  parts = @(
    @{
      path        = 'definition.pbir'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/report_pbir_legacy/definition.pbir.tmpl' -Values @(@{ key = '{{ .SemanticModelID }}'; value = $semanticModel.id })
      payloadType = 'InlineBase64'
    },
    @{
      path        = 'report.json'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/report_pbir_legacy/report.json'
      payloadType = 'InlineBase64'
    },
    @{
      path        = 'StaticResources/SharedResources/BaseThemes/CY24SU10.json'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/report_pbir_legacy/StaticResources/SharedResources/BaseThemes/CY24SU10.json'
      payloadType = 'InlineBase64'
    }
    @{
      path        = 'StaticResources/RegisteredResources/fabric_48_color10148978481469717.png'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/report_pbir_legacy/StaticResources/RegisteredResources/fabric_48_color10148978481469717.png'
      payloadType = 'InlineBase64'
    }
  )
}
$report = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'Report' -Definition $definition
$wellKnown['Report'] = @{
  id          = $report.id
  displayName = $report.displayName
  description = $report.description
}

# Create Paginated Report if not exists
$displayNameTemp = "${displayName}_$($itemNaming['PaginatedReport'])"
$definition = @{
  parts = @(
    @{
      path        = "${displayNameTemp}.rdl"
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/paginated_report/report.rdl'
      payloadType = 'InlineBase64'
    }
  )
}
$paginatedReport = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'PaginatedReport' -Definition $definition
$wellKnown['PaginatedReport'] = @{
  id          = $paginatedReport.id
  displayName = $paginatedReport.displayName
  description = $paginatedReport.description
}

# Create Deployment Pipeline if not exists
$displayNameTemp = "${displayName}_$($itemNaming['DeploymentPipeline'])"
$deploymentPipeline = Set-DeploymentPipeline -DisplayName $displayNameTemp
$wellKnown['DeploymentPipeline'] = @{
  id          = $deploymentPipeline.id
  displayName = $deploymentPipeline.displayName
  description = $deploymentPipeline.description
  stages      = $deploymentPipeline.stages
}

Set-DeploymentPipelineRoleAssignment -DeploymentPipelineID $deploymentPipeline.id -PrincipalId $SPNS_SG.Id -PrincipalType 'Group' -Role 'Admin'

$tenantSettings = Get-TenantSettings

$wellKnown['TenantSettings'] = @{
  settingName              = $tenantSettings.settingName
  title                    = $tenantSettings.title
  enabled                  = $tenantSettings.enabled
  canSpecifySecurityGroups = $tenantSettings.canSpecifySecurityGroups
  tenantSettingGroup       = $tenantSettings.tenantSettingGroup
  delegateToCapacity       = $tenantSettings.delegateToCapacity
  delegateToDomain         = $tenantSettings.delegateToDomain
  delegateToWorkspace      = $tenantSettings.delegateToWorkspace
  securityGroupName        = $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_NAME
  securityGroupId          = $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SPNS_SG_ID
}

# Create Eventstream if not exists
$displayNameTemp = "${displayName}_$($itemNaming['Eventstream'])"
$definition = @{
  parts = @(
    @{
      path        = "eventstream.json"
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/eventstream/eventstream.json.tmpl' -Values @(
        @{ key = '{{ .LakehouseID }}'; value = $wellKnown['Lakehouse'].id },
        @{ key = '{{ .LakehouseWorkspaceID }}'; value = $wellKnown['WorkspaceDS'].id }
      )
      payloadType = 'InlineBase64'
    }
  )
}
$eventstream = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'Eventstream' -Definition $definition
$wellKnown['Eventstream'] = @{
  id          = $eventstream.id
  displayName = $eventstream.displayName
  description = $eventstream.description
}

# Set Eventstream source connection
$eventstreamTopology = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/eventstreams/$($eventstream.id)/topology").Response
$eventstreamSource = $eventstreamTopology.sources | Where-Object { $_.type -eq 'CustomEndpoint' } | Select-Object -First 1
$eventstreamSourceId = $eventstreamSource.id
$eventstreamDestination = $eventstreamTopology.destinations | Where-Object { $_.type -eq 'CustomEndpoint' } | Select-Object -First 1
$eventstreamDestinationId = $eventstreamDestination.id

$eventstreamConnection = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/eventstreams/$($eventstream.id)/sources/$($eventstreamSourceId)/connection").Response
$wellKnown['Eventstream']['sourceConnection'] = @{
  sourceId                = $eventstreamSourceId
  eventHubName            = $eventstreamConnection.eventHubName
  fullyQualifiedNamespace = $eventstreamConnection.fullyQualifiedNamespace
}

$eventstreamDestinationConnection = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/eventstreams/$($eventstream.id)/destinations/$($eventstreamDestinationId)/connection").Response
$wellKnown['Eventstream']['destinationConnection'] = @{
  destinationId           = $eventstreamDestinationId
  eventHubName            = $eventstreamDestinationConnection.eventHubName
  fullyQualifiedNamespace = $eventstreamDestinationConnection.fullyQualifiedNamespace
}

# Create Parent Domain if not exists
$displayNameTemp = "${displayName}_$($itemNaming['DomainParent'])"
$parentDomain = Set-FabricDomain -DisplayName $displayNameTemp
$wellKnown['DomainParent'] = @{
  id          = $parentDomain.id
  displayName = $parentDomain.displayName
  description = $parentDomain.description
}

# Create Child Domain if not exists
$displayNameTemp = "${displayName}_$($itemNaming['DomainChild'])"
$childDomain = Set-FabricDomain -DisplayName $displayNameTemp -ParentDomainId $parentDomain.id
$wellKnown['DomainChild'] = @{
  id          = $childDomain.id
  displayName = $childDomain.displayName
  description = $childDomain.description
}

$IS_LAKEHOUSE_POPULATED = $false
$results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/lakehouses/$($wellKnown['Lakehouse']['id'])/tables"
$result = $results.Response.data | Where-Object { $_.name -eq 'publicholidays' }
if (!$result) {
  Write-Log -Message "!!! Please go to the Lakehouse inside Workspace: $($wellKnown['WorkspaceDS'].displayName) and manually run 'Start with sample data' -> 'Public holidays' to populate the data !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "OneLake Data Access Security feature is not enabled for Lakehouse. Please go to the Lakehouse inside Workspace: $($wellKnown['WorkspaceDS'].displayName) and manually turn on this feature by clicking 'Manage OneLake data access'." -Level 'ERROR' -Stop $false
  Write-Log -Message "Lakehouse: https://app.fabric.microsoft.com/groups/$($wellKnown['WorkspaceDS'].id)/lakehouses/$($wellKnown['Lakehouse']['id'])" -Level 'WARN'
}
else {
  $IS_LAKEHOUSE_POPULATED = $true
}
$wellKnown['Lakehouse']['tableName'] = 'publicholidays'

$displayNameTemp = "${displayName}_$($itemNaming['Dashboard'])"
$results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/dashboards"
$result = $results.Response.value | Where-Object { $_.displayName -eq $displayNameTemp }
if (!$result) {
  Write-Log -Message "!!! Please create a Dashboard manually (with Display Name: ${displayNameTemp}), and update details in the well-known file !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "Workspace: https://app.fabric.microsoft.com/groups/$($wellKnown['WorkspaceDS'].id)" -Level 'WARN'
}
$wellKnown['Dashboard'] = @{
  id          = if ($result) { $result.id } else { '00000000-0000-0000-0000-000000000000' }
  displayName = if ($result) { $result.displayName } else { $displayNameTemp }
  description = if ($result) { $result.description } else { '' }
}

$displayNameTemp = "${displayName}_$($itemNaming['Datamart'])"
$results = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/datamarts"
$result = $results.Response.value | Where-Object { $_.displayName -eq $displayNameTemp }
if (!$result) {
  Write-Log -Message "!!! Please create a Datamart manually (with Display Name: ${displayNameTemp}), and update details in the well-known file !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "Workspace: https://app.fabric.microsoft.com/groups/$($wellKnown['WorkspaceDS'].id)" -Level 'WARN'
}
$wellKnown['Datamart'] = @{
  id          = if ($result) { $result.id } else { '00000000-0000-0000-0000-000000000000' }
  displayName = if ($result) { $result.displayName } else { $displayNameTemp }
  description = if ($result) { $result.description } else { '' }
}

if (-not $wellKnown.ContainsKey('Lakehouse') -or -not $wellKnown['Lakehouse'].id) {
  Write-Log -Message "Lakehouse not found or missing 'id'. Cannot create External Data Share." -Level 'WARN'
}
else {
  $externalDataShare = Set-ExternalDataShare -WorkspaceId $wellKnown['WorkspaceDS'].id -ItemId $wellKnown['Lakehouse'].id -RecipientUserPrincipalName $azContext.Account.Id
  $wellKnown['ExternalDataShare'] = @{
    id          = $externalDataShare.id
    workspaceId = $externalDataShare.workspaceId
    itemId      = $externalDataShare.itemId
  }
}

# Create Resource Group if not exists
$displayNameTemp = "$($itemNaming['ResourceGroup'])-${displayName}"
$resourceGroup = Get-AzResourceGroup -Name $displayNameTemp
if (!$resourceGroup) {
  Write-Log -Message "Creating Resource Group: $displayNameTemp" -Level 'WARN'
  $resourceGroup = New-AzResourceGroup -Name $displayNameTemp -Location $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_LOCATION
}
Write-Log -Message "Resource Group - Name: $($resourceGroup.ResourceGroupName) / ID: $($resourceGroup.ResourceId)"
$wellKnown['ResourceGroup'] = @{
  id       = $resourceGroup.ResourceId
  name     = $resourceGroup.ResourceGroupName
  location = $resourceGroup.Location
}

# Set Azure Context
$wellKnown['Azure'] = @{
  subscriptionId = $Env:FABRIC_TESTACC_WELLKNOWN_AZURE_SUBSCRIPTION_ID
  location       = $wellKnown['ResourceGroup'].location
}

# Create Key Vault if not exists
# Fabric requires soft-delete and purge protection to be enabled on the vault holding the customer-managed key.
$displayNameTemp = (("$($itemNaming['KeyVault'])-${displayName}").ToLower() -replace '[^a-z0-9-]', '')
if ($displayNameTemp.Length -gt 24) {
  $displayNameTemp = $displayNameTemp.Substring(0, 24).TrimEnd('-')
}
$keyVault = Get-AzKeyVault -ResourceGroupName $wellKnown['ResourceGroup'].name -VaultName $displayNameTemp -ErrorAction SilentlyContinue
if (!$keyVault) {
  Write-Log -Message "Creating Key Vault: $displayNameTemp" -Level 'WARN'
  $keyVaultParams = @{
    ResourceGroupName         = $wellKnown['ResourceGroup'].name
    VaultName                 = $displayNameTemp
    Location                  = $wellKnown['ResourceGroup'].location
    Sku                       = 'Standard'
    EnablePurgeProtection     = $true
    SoftDeleteRetentionInDays = 7
  }
  # Az.KeyVault 6.x makes RBAC authorization the default and replaced the switch with -DisableRbacAuthorization
  if ((Get-Command New-AzKeyVault).Parameters.ContainsKey('EnableRbacAuthorization')) {
    $keyVaultParams['EnableRbacAuthorization'] = $true
  }
  $keyVault = New-AzKeyVault @keyVaultParams
}
Write-Log -Message "Key Vault - Name: $($keyVault.VaultName) / URI: $($keyVault.VaultUri)"

# Grant the signed-in principal permission to manage keys in the RBAC-enabled vault
$currentPrincipalId = (Get-AzADUser -SignedIn -ErrorAction SilentlyContinue).Id
if (!$currentPrincipalId) {
  $currentPrincipalId = (Get-AzADServicePrincipal -ApplicationId $azContext.Account.Id -ErrorAction SilentlyContinue).Id
}
if ($currentPrincipalId) {
  if (!(Get-AzRoleAssignment -ObjectId $currentPrincipalId -RoleDefinitionName 'Key Vault Crypto Officer' -Scope $keyVault.ResourceId -ErrorAction SilentlyContinue)) {
    Write-Log -Message 'Assigning Key Vault Crypto Officer to the current principal' -Level 'WARN'
    New-AzRoleAssignment -ObjectId $currentPrincipalId -RoleDefinitionName 'Key Vault Crypto Officer' -Scope $keyVault.ResourceId | Out-Null
  }
}
else {
  Write-Log -Message 'Unable to resolve the signed-in principal object ID. Key Vault key creation may fail.' -Level 'WARN'
}

# Grant the 'Fabric Platform CMK' app access to wrap/unwrap the workspace data encryption key.
# The service principal for this Microsoft multitenant app must be created by a Cloud Application Administrator:
#   New-AzADServicePrincipal -ApplicationId 61d6811f-7544-4e75-a1e6-1c59c0383311
$cmkAppId = '61d6811f-7544-4e75-a1e6-1c59c0383311'
$cmkSp = Get-AzADServicePrincipal -ApplicationId $cmkAppId -ErrorAction SilentlyContinue
if (!$cmkSp) {
  Write-Log -Message "!!! The 'Fabric Platform CMK' service principal (AppId: $cmkAppId) does not exist in this tenant. A Cloud Application Administrator must create it, otherwise workspace encryption acceptance tests will fail with encryptionStatus 'Failed'. !!!" -Level 'ERROR' -Stop $false
}
else {
  if (!(Get-AzRoleAssignment -ObjectId $cmkSp.Id -RoleDefinitionName 'Key Vault Crypto Service Encryption User' -Scope $keyVault.ResourceId -ErrorAction SilentlyContinue)) {
    Write-Log -Message 'Assigning Key Vault Crypto Service Encryption User to the Fabric Platform CMK app' -Level 'WARN'
    New-AzRoleAssignment -ObjectId $cmkSp.Id -RoleDefinitionName 'Key Vault Crypto Service Encryption User' -Scope $keyVault.ResourceId | Out-Null
  }
}

# Create the customer-managed keys.
# Two keys are required: the second one is the rotation target for the fabric_workspace_encryption update test.
# RSA 3072 is used because 4096-bit keys are not supported for SQL Database in Fabric.
$keyIdentifiers = @{}
foreach ($keyName in @('cmk-key-01', 'cmk-key-02')) {
  $key = Get-AzKeyVaultKey -VaultName $keyVault.VaultName -Name $keyName -ErrorAction SilentlyContinue
  if (!$key) {
    Write-Log -Message "Creating Key Vault key: $keyName" -Level 'WARN'
    # Retry to absorb Azure RBAC propagation delay on a freshly created vault
    foreach ($attempt in 1..10) {
      $key = Add-AzKeyVaultKey -VaultName $keyVault.VaultName -Name $keyName -Destination 'Software' -KeyType 'RSA' -Size 3072 -ErrorAction SilentlyContinue
      if ($key) {
        break
      }
      Write-Log -Message "Waiting for Key Vault permissions to propagate (attempt $attempt/10)" -Level 'DEBUG'
      Start-Sleep -Seconds 15
    }
  }
  if (!$key) {
    Write-Log -Message "Unable to create Key Vault key: $keyName" -Level 'ERROR'
  }
  # Fabric only accepts versionless key identifiers
  $keyIdentifiers[$keyName] = "$($keyVault.VaultUri)keys/$keyName/"
}
Write-Log -Message "Key Vault Key - Identifier: $($keyIdentifiers['cmk-key-01'])"

$wellKnown['KeyVault'] = @{
  id                = $keyVault.ResourceId
  name              = $keyVault.VaultName
  uri               = $keyVault.VaultUri
  resourceGroupName = $wellKnown['ResourceGroup'].name
  keyIdentifier     = $keyIdentifiers['cmk-key-01']
  keyIdentifierAlt  = $keyIdentifiers['cmk-key-02']
}

# Create Storage Account if not exists
$displayNameTemp = "$($itemNaming['StorageAccount'])${displayName}".ToLower() -replace '[^a-z0-9]', ''
$storageAccount = Get-AzStorageAccount -ResourceGroupName $wellKnown['ResourceGroup'].name -Name $displayNameTemp -ErrorAction SilentlyContinue
if (!$storageAccount) {
  Write-Log -Message "Creating Storage Account: $displayNameTemp" -Level 'WARN'
  $storageAccount = New-AzStorageAccount -ResourceGroupName $wellKnown['ResourceGroup'].name -Name $displayNameTemp -SkuName Standard_LRS -Kind StorageV2 -Location $wellKnown['ResourceGroup'].location
}
Write-Log -Message "Storage Account - Name: $($storageAccount.StorageAccountName) / ID: $($storageAccount.Id)"
$wellKnown['StorageAccount'] = @{
  id   = $storageAccount.Id
  name = $storageAccount.StorageAccountName
}

# Create Managed Private Endpoint if not exists
$displayNameTemp = "${displayName}_$($itemNaming['ManagedPrivateEndpoint'])"
$managedPrivateEndpoints = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceMPE'].id)/managedPrivateEndpoints"
$managedPrivateEndpoint = $managedPrivateEndpoints.Response.value | Where-Object { $_.name -eq $displayNameTemp }
if (!$managedPrivateEndpoint) {
  Write-Log -Message "Creating Managed Private Endpoint: $displayNameTemp" -Level 'WARN'
  $payload = @{
    name                        = $displayNameTemp
    targetPrivateLinkResourceId = $wellKnown['StorageAccount']['id']
    targetSubresourceType       = 'blob'
    requestMessage              = $displayNameTemp
  }
  $managedPrivateEndpoint = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$($wellKnown['WorkspaceMPE'].id)/managedPrivateEndpoints" -Payload $payload).Response
}
Write-Log -Message "Managed Private Endpoint - Name: $($managedPrivateEndpoint.name) / ID: $($managedPrivateEndpoint.id)"
$wellKnown['ManagedPrivateEndpoint'] = @{
  id   = $managedPrivateEndpoint.id
  name = $managedPrivateEndpoint.name
}

# Create SP if not exists
$displayNameTemp = "${displayName}_$($itemNaming['EntraServicePrincipal'])"
$entraSp = Get-AzADServicePrincipal -DisplayName $displayNameTemp
if (!$entraSp) {
  Write-Log -Message "Creating Service Principal: $displayNameTemp" -Level 'WARN'
  $entraApp = New-AzADApplication -DisplayName $displayNameTemp
  $entraSp = New-AzADServicePrincipal -ApplicationId $entraApp.AppId
}
Write-Log -Message "Service Principal - Name: $($entraSp.DisplayName) / ID: $($entraSp.id)"
$wellKnown['Principal'] = @{
  id    = $entraSp.Id
  type  = 'ServicePrincipal'
  name  = $entraSp.DisplayName
  appId = $entraSp.AppId
}

# Create Group if not exists
$displayNameTemp = "${displayName}_$($itemNaming['EntraGroup'])"
$entraGroup = Get-AzADGroup -DisplayName $displayNameTemp
if (!$entraGroup) {
  Write-Log -Message "Creating Group: $displayNameTemp" -Level 'WARN'
  $entraGroup = New-AzADGroup -DisplayName $displayNameTemp -MailNickname $displayNameTemp -SecurityEnabled
  # New-AzADGroupOwner -GroupId $entraGroup.Id -OwnerId $currentUser.Id
}
Write-Log -Message "Group - Name: $($entraGroup.DisplayName) / ID: $($entraGroup.Id)"
$wellKnown['Group'] = @{
  type = 'Group'
  id   = $entraGroup.Id
  name = $entraGroup.DisplayName
}

# Create AzDO Project if not exists
$displayNameTemp = "${displayName}_$($itemNaming['AzDOProject'])"
$azdoProject = Get-ADOPSProject -Name $displayNameTemp
if (!$azdoProject) {
  Write-Log -Message "Creating AzDO Project: $displayNameTemp" -Level 'WARN'
  $azdoProject = New-ADOPSProject -Name $displayNameTemp -Visibility Private -Wait
}
Write-Log -Message "AzDO Project - Name: $($azdoProject.name) / ID: $($azdoProject.id)"

# Create AzDO Repository if not exists
$azdoRepo = Get-ADOPSRepository -Project $azdoProject.name -Repository 'test'
if (!$azdoRepo) {
  Write-Log -Message "Creating AzDO Repository: test" -Level 'WARN'
  $azdoRepo = New-ADOPSRepository -Project $azdoProject.name -Name 'test'
  Initialize-ADOPSRepository -RepositoryId $azdoRepo.id | Out-Null
}

if (!$Env:FABRIC_TESTACC_WELLKNOWN_AZDO_CONNECTION_ID) {
  Write-Log -Message "!!! Please go to the Connections and manually add 'Azure DevOps - Source control' connection !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "Connections: https://app.fabric.microsoft.com/groups/me/gateways" -Level 'ERROR' -Stop $false
  Write-Log -Message "and set FABRIC_TESTACC_WELLKNOWN_AZDO_CONNECTION_ID" -Level 'ERROR' -Stop $true
}

$results = Invoke-FabricRest -Method 'GET' -Endpoint "connections/$Env:FABRIC_TESTACC_WELLKNOWN_AZDO_CONNECTION_ID"
Write-Log -Message "AzDO Repository - Name: $($azdoRepo.name) / ID: $($azdoRepo.id)"
$wellKnown['AzDO'] = @{
  organizationName = $azdoContext.Organization
  projectId        = $azdoProject.id
  projectName      = $azdoProject.name
  repositoryId     = $azdoRepo.id
  repositoryName   = $azdoRepo.name
  connectionId     = $Env:FABRIC_TESTACC_WELLKNOWN_AZDO_CONNECTION_ID
}

$body = @{
  originId = $SPNS_SG.Id
}
$bodyJson = $body | ConvertTo-Json
$azdoSG = Invoke-ADOPSRestMethod -Uri "https://vssps.dev.azure.com/$($azdoContext.Organization)/_apis/graph/groups?api-version=7.2-preview.1" -Method Post -Body $bodyJson
$result = Set-ADOPSGitPermission -ProjectId $azdoProject.id -RepositoryId $azdoRepo.id -Descriptor $azdoSG.descriptor -Allow 'GenericContribute', 'PullRequestContribute', 'CreateBranch', 'CreateTag', 'GenericRead'

# Set GitHub
if (!$Env:FABRIC_TESTACC_WELLKNOWN_GITHUB_CONNECTION_ID) {
  Write-Log -Message "!!! Please go to the Connections and manually add 'GitHub - Source control' connection !!!" -Level 'ERROR' -Stop $false
  Write-Log -Message "Connections: https://app.fabric.microsoft.com/groups/me/gateways" -Level 'ERROR' -Stop $false
  Write-Log -Message "and set FABRIC_TESTACC_WELLKNOWN_GITHUB_CONNECTION_ID" -Level 'ERROR' -Stop $true
}

$results = Invoke-FabricRest -Method 'GET' -Endpoint "connections/$Env:FABRIC_TESTACC_WELLKNOWN_GITHUB_CONNECTION_ID"
Write-Log -Message "GitHub - Name: $($results.Response.displayName) / ID: $($results.Response.id) / Path: $($results.Response.connectionDetails.path)"
$segments = $results.Response.connectionDetails.path.TrimEnd('/') -split '/'
$wellKnown['GitHub'] = @{
  connectionId   = $Env:FABRIC_TESTACC_WELLKNOWN_GITHUB_CONNECTION_ID
  ownerName      = $segments[3]
  repositoryName = $segments[4]
}

# Register the Microsoft.PowerPlatform resource provider
$pp = Get-AzResourceProvider -ProviderNamespace 'Microsoft.PowerPlatform'
if ($pp.RegistrationState -ne 'Registered') {
  Write-Log -Message 'Registering Microsoft.PowerPlatform resource provider' -Level 'WARN'
  Register-AzResourceProvider -ProviderNamespace 'Microsoft.PowerPlatform'
}
else {
  Write-Log -Message 'Microsoft.PowerPlatform resource provider already registered' -Level 'INFO'
}

# Create Azure Virtual Network 1 if not exists
$vnetName = "${displayName}_$($itemNaming['VirtualNetwork01'])"
$addrRange = '10.10.0.0/16'
$subName = "${displayName}_$($itemNaming['VirtualNetworkSubnet'])"
$subRange = '10.10.1.0/24'

$vnet = Set-AzureVirtualNetwork `
  -ResourceGroupName $wellKnown['ResourceGroup'].name `
  -VNetName $vnetName `
  -Location $wellKnown['ResourceGroup'].location `
  -AddressPrefixes $addrRange `
  -SubnetName $subName `
  -SubnetAddressPrefixes $subRange `
  -SG $SPNS_SG

$wellKnown['VirtualNetwork01'] = @{
  name              = $vnet.Name
  resourceGroupName = $wellKnown['ResourceGroup'].name
  subnetName        = $subName
  subscriptionId    = $wellKnown['Azure'].subscriptionId
}

# Create Azure Virtual Network 2 if not exists
$vnetName = "${displayName}_$($itemNaming['VirtualNetwork02'])"
$addrRange = '10.10.0.0/16'
$subName = "${displayName}_$($itemNaming['VirtualNetworkSubnet'])"
$subRange = '10.10.1.0/24'

$vnet = Set-AzureVirtualNetwork `
  -ResourceGroupName $wellKnown['ResourceGroup'].name `
  -VNetName $vnetName `
  -Location $wellKnown['ResourceGroup'].location `
  -AddressPrefixes $addrRange `
  -SubnetName $subName `
  -SubnetAddressPrefixes $subRange `
  -SG $SPNS_SG

$wellKnown['VirtualNetwork02'] = @{
  name              = $vnet.Name
  resourceGroupName = $wellKnown['ResourceGroup'].name
  subnetName        = $subName
  subscriptionId    = $wellKnown['Azure'].subscriptionId
}

# Create Fabric Gateway Virtual Network if not exists
$displayNameTemp = "${displayName}_$($itemNaming['GatewayVirtualNetwork'])"
$inactivityMinutesBeforeSleep = 30
$numberOfMemberGateways = 1

$gateway = Set-FabricGatewayVirtualNetwork `
  -DisplayName $displayNameTemp `
  -CapacityId $capacity.id `
  -InactivityMinutesBeforeSleep $inactivityMinutesBeforeSleep `
  -NumberOfMemberGateways $numberOfMemberGateways `
  -SubscriptionId $wellKnown['Azure'].subscriptionId `
  -ResourceGroupName $wellKnown['ResourceGroup'].name `
  -VirtualNetworkName $wellKnown['VirtualNetwork01'].name `
  -SubnetName $wellKnown['VirtualNetwork01'].subnetName

$wellKnown['GatewayVirtualNetwork'] = @{
  id          = $gateway.id
  displayName = $gateway.displayName
  type        = $gateway.type
}

Set-FabricGatewayRoleAssignment -GatewayId $gateway.id -PrincipalId $SPNS_SG.Id -PrincipalType 'Group' -Role 'Admin'
Set-FabricGatewayRoleAssignment -GatewayId $gateway.id -PrincipalId $wellKnown['Principal'].id -PrincipalType $wellKnown['Principal'].type -Role 'ConnectionCreator'

# Create Shareable Cloud Connection if not exists
$displayNameTemp = "${displayName}_$($itemNaming['ShareableCloudConnection'])"
$shareableCloudConnection = Set-FabricConnection -DisplayName $displayNameTemp -ConnectivityType "ShareableCloud"

$wellKnown['ShareableCloudConnection'] = @{
  id          = $shareableCloudConnection.id
  displayName = $shareableCloudConnection.displayName
}

Set-FabricConnectionRoleAssignment -ConnectionId $shareableCloudConnection.id -PrincipalId $SPNS_SG.Id -PrincipalType 'Group' -Role 'Owner'

$wellKnown['SemanticModelConnectionBinding']['connectionDetails'] = Set-WellKnownSemanticModelConnectionBinding `
  -WorkspaceId $wellKnown['WorkspaceDS'].id `
  -SemanticModelId $wellKnown['SemanticModelConnectionBinding'].id `
  -Definition $semanticModelConnectionBindingDefinition `
  -Connection $shareableCloudConnection
$wellKnown['SemanticModelConnectionBinding']['connectionId'] = $shareableCloudConnection.id
$wellKnown['SemanticModelConnectionBinding']['connectivityType'] = 'ShareableCloud'

# Create Virtual Network Gateway Connection if not exists
$displayNameTemp = "${displayName}_$($itemNaming['VirtualNetworkGatewayConnection'])"
$virtualNetworkGatewayConnection = Set-FabricConnection -DisplayName $displayNameTemp -ConnectivityType "VirtualNetworkGateway" -GatewayId $gateway.id

$wellKnown['VirtualNetworkGatewayConnection'] = @{
  id          = $virtualNetworkGatewayConnection.id
  displayName = $virtualNetworkGatewayConnection.displayName
  gatewayId   = $virtualNetworkGatewayConnection.gatewayId
}

$connectionRoleAssignment = Set-FabricConnectionRoleAssignment -ConnectionId $virtualNetworkGatewayConnection.id -PrincipalId $SPNS_SG.Id -PrincipalType 'Group' -Role 'Owner'

$wellKnown['VirtualNetworkGatewayConnectionRoleAssignment'] = @{
  id            = $connectionRoleAssignment.id
  principalId   = $connectionRoleAssignment.principal.id
  principalType = $connectionRoleAssignment.principal.type
  role          = $connectionRoleAssignment.role
}

# Create the Azure Data Factory if not exists
$displayNameTemp = "$Env:FABRIC_TESTACC_WELLKNOWN_NAME_PREFIX-$Env:FABRIC_TESTACC_WELLKNOWN_NAME_BASE-$($itemNaming['AzureDataFactory'])"

$dataFactory = Set-AzureDataFactory `
  -ResourceGroupName $wellKnown['ResourceGroup'].name `
  -DataFactoryName $displayNameTemp `
  -Location $wellKnown['ResourceGroup'].location `
  -SG $SPNS_SG

$wellKnown['AzureDataFactory'] = @{
  name              = $displayNameTemp
  resourceGroupName = $wellKnown['ResourceGroup'].name
  location          = $wellKnown['ResourceGroup'].location
  subscriptionId    = $wellKnown['Azure'].subscriptionId
}

# Set Inbound Azure Resource Rules on WorkspaceIAP
# Rules stay inert until the workspace inbound public access default action is set to Deny
$inboundAzureResourceRule = @{
  displayName = "$($itemNaming['AzureDataFactory']) - $($wellKnown['AzureDataFactory'].name)"
  resourceId  = "/subscriptions/$($wellKnown['AzureDataFactory'].subscriptionId)/resourceGroups/$($wellKnown['AzureDataFactory'].resourceGroupName)/providers/Microsoft.DataFactory/factories/$($wellKnown['AzureDataFactory'].name)"
}
Write-Log -Message "Setting Inbound Azure Resource Rules for WorkspaceIAP ID: $($wellKnown['WorkspaceIAP'].id)" -Level 'WARN'
Invoke-FabricRest -Method 'PUT' -Endpoint "workspaces/$($wellKnown['WorkspaceIAP'].id)/networking/communicationPolicy/inbound/azureResources" -Payload @{ rules = @($inboundAzureResourceRule) } | Out-Null
$wellKnown['WorkspaceIAP'].inboundAzureResourceRule = $inboundAzureResourceRule

# Create the Mounted Data Factory if not exists
$displayNameTemp = "${displayName}_$($itemNaming['MountedDataFactory'])"
$definition = @{
  parts = @(
    @{
      path        = 'mountedDataFactory-content.json'
      payload     = Get-DefinitionPartBase64 -Path 'internal/testhelp/fixtures/mounted_data_factory/mountedDataFactory-content.json.tmpl' -Values @(
        @{ key = '{{ .SUBSCRIPTION_ID }}'; value = $wellKnown['Azure'].subscriptionId },
        @{ key = '{{ .RESOURCE_GROUP_NAME }}'; value = $wellKnown['ResourceGroup'].name },
        @{ key = '{{ .FACTORY_NAME }}'; value = $dataFactory.DataFactoryName }
      )
      payloadType = 'InlineBase64'
    }
  )
}

function Set-Tags {
  $tagDisplayName = "Test Tag"
  $results = Invoke-FabricRest -Method 'GET' -Endpoint "admin/tags"
  $result = $results.Response.value | Where-Object { $_.displayName -eq $tagDisplayName -and $_.scope.type -eq 'Tenant' } | Select-Object -First 1
  if (-not $result) {
    $payload = @{
      createTagsRequest = @(
        @{ displayName = $tagDisplayName }
      )
    }
    Write-Log -Message "Creating Tag: $tagDisplayName" -Level 'WARN'

    $result = (Invoke-FabricRest -Method 'POST' -Endpoint "admin/tags/bulkCreateTags" -Payload $payload).Response.tags[0]
  }
  Write-Log -Message "Tag - Name: $($result.displayName) / ID: $($result.id)"
  return $result
}

$tags = Set-Tags
$wellKnown['Tags'] = @{
  id          = $tags.id
  displayName = $tags.displayName
  scopeType   = $tags.scope.type
}

$mountedDataFactory = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'MountedDataFactory' -Definition $definition

$wellKnown['MountedDataFactory'] = @{
  id          = $mountedDataFactory.id
  displayName = $mountedDataFactory.displayName
  description = $mountedDataFactory.description
}

# Ensure only the expected tag is applied to Mounted Data Factory
$itemDetails = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/items/$($wellKnown['MountedDataFactory'].id)").Response

# Unapply all existing tags
if ($itemDetails.tags -and $itemDetails.tags.Count -gt 0) {
  $existingTagIds = $itemDetails.tags | ForEach-Object { $_.id }
  $unapplyPayload = @{ tags = @($existingTagIds) }
  Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/items/$($wellKnown['MountedDataFactory'].id)/unapplyTags" -Payload $unapplyPayload | Out-Null
  Write-Log -Message "ItemTags - Unapplied $($existingTagIds.Count) existing tag(s) from Mounted Data Factory '$($wellKnown['MountedDataFactory'].id)'"
}

# Apply the desired tag
$applyTagsPayload = @{ tags = @($wellKnown['Tags'].id) }
Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/items/$($wellKnown['MountedDataFactory'].id)/applyTags" -Payload $applyTagsPayload | Out-Null
Write-Log -Message "ItemTags - Applied tag '$($wellKnown['Tags'].displayName)' to Mounted Data Factory '$($wellKnown['MountedDataFactory'].id)'"

# Read back to confirm
$itemDetails = (Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/items/$($wellKnown['MountedDataFactory'].id)").Response
$actualTag = $itemDetails.tags | Select-Object -First 1
if (-not $actualTag -or $actualTag.id -ne $wellKnown['Tags'].id) {
  Write-Log -Message "ItemTags - Expected tag '$($wellKnown['Tags'].id)' not found on Mounted Data Factory after apply." -Level 'ERROR'
}

$wellKnown['MountedDataFactory']['tagId'] = $actualTag.id
$wellKnown['MountedDataFactory']['tagName'] = $actualTag.displayName

$displayNameTemp = "${displayName}_$($itemNaming['Shortcut'])"
if ($IS_LAKEHOUSE_POPULATED -eq $false) {
  Write-Log -Message "Lakehouse is not populated. Skipping shortcut creation." -Level 'ERROR' -Stop:$false

  $wellKnown['Shortcut'] = @{
    shortcutName = $displayNameTemp
    shortcutPath = ''
    workspaceId  = $wellKnown['WorkspaceDS'].id
    lakehouseId  = $wellKnown['Lakehouse'].id
  }
}
else {
  $TABLES_PATH = "Tables"
  $shortcutPayload = @{
    path   = $TABLES_PATH
    name   = $displayNameTemp
    target = @{
      onelake = @{
        workspaceId = $wellKnown['WorkspaceDS'].id
        itemId      = $wellKnown['Lakehouse'].id
        path        = $TABLES_PATH + "/" + $wellKnown['Lakehouse'].tableName
      }
    }
  }

  $shortcut = Set-Shortcut `
    -WorkspaceId $wellKnown['WorkspaceDS'].id `
    -ItemId $wellKnown['Lakehouse'].id `
    -Payload $shortcutPayload

  $wellKnown['Shortcut'] = @{
    shortcutName = $shortcut.name
    shortcutPath = $shortcut.path
    workspaceId  = $wellKnown['WorkspaceDS'].id
    lakehouseId  = $wellKnown['Lakehouse'].id
  }
}

# Create the Folder if not exists
$displayNameTemp = "${displayName}_$($itemNaming['Folder'])"

$folder = Set-FabricFolder `
  -WorkspaceId $wellKnown['WorkspaceDS'].id `
  -DisplayName $displayNameTemp

$wellKnown['Folder'] = @{
  id             = $folder.id
  displayName    = $folder.displayName
  parentFolderId = $folder.parentFolderId
}

#Create subfolder if not exists
$displayNameTemp = "${displayName}_sub$($itemNaming['Folder'])"
$subFolder = Set-FabricFolder `
  -WorkspaceId $wellKnown['WorkspaceDS'].id `
  -DisplayName $displayNameTemp `
  -ParentFolderId $wellKnown['Folder'].id

$wellKnown['Subfolder'] = @{
  id             = $subFolder.id
  displayName    = $subFolder.displayName
  parentFolderId = $subFolder.parentFolderId
}

# Create Folders in WorkspaceRS if not exists
$displayNameTemp = "${displayName}_$($itemNaming['FolderRS1'])"
$folderRS1 = Set-FabricFolder `
  -WorkspaceId $wellKnown['WorkspaceRS'].id `
  -DisplayName $displayNameTemp

$wellKnown['FolderRS1'] = @{
  id          = $folderRS1.id
  displayName = $folderRS1.displayName
}

$displayNameTemp = "${displayName}_$($itemNaming['FolderRS2'])"
$folderRS2 = Set-FabricFolder `
  -WorkspaceId $wellKnown['WorkspaceRS'].id `
  -DisplayName $displayNameTemp

$wellKnown['FolderRS2'] = @{
  id          = $folderRS2.id
  displayName = $folderRS2.displayName
}

# Create Warehouse Snapshot if not exists
if (-not $wellKnown.ContainsKey('Warehouse') -or -not $wellKnown['Warehouse'] -or -not $wellKnown['Warehouse'].id) {
  Write-Log -Message "Warehouse not found or missing 'id'. Cannot create Warehouse Snapshot." -Level 'WARN'
}
else {
  $displayNameTemp = "${displayName}_$($itemNaming['WarehouseSnapshot'])"
  $creationPayload = @{
    parentWarehouseId = $wellKnown['Warehouse'].id
  }

  $warehouseSnapshot = Set-FabricItem -DisplayName $displayNameTemp -WorkspaceId $wellKnown['WorkspaceDS'].id -Type 'WarehouseSnapshot' -CreationPayload $creationPayload

  $wellKnown['WarehouseSnapshot'] = @{
    id          = $warehouseSnapshot.id
    displayName = $warehouseSnapshot.displayName
    description = $warehouseSnapshot.description
  }
}

# Create Item Schedule if not exists
if (-not $wellKnown.ContainsKey('Dataflow') -or -not $wellKnown['Dataflow'] -or -not $wellKnown['Dataflow'].id) {
  Write-Log -Message "Dataflow not found or missing 'id'. Cannot create Item Job Schedule." -Level 'WARN'
}
else {
  $itemJobSchedulerPayload = @{
    enabled       = $false
    configuration = @{
      endDateTime     = (Get-Date).AddDays(7)
      startDateTime   = Get-Date
      localTimeZoneId = "Central Standard Time"
      type            = "Weekly"
      times           = @("10:00")
      weekdays        = @("Monday")
    }
  }

  $JOB_TYPE = "ApplyChanges"
  $itemJobScheduler = Set-ItemJobScheduler `
    -WorkspaceId $wellKnown['WorkspaceDS'].id `
    -ItemId $wellKnown['Dataflow'].id `
    -Jobtype $JOB_TYPE `
    -Payload $itemJobSchedulerPayload

  $wellKnown['ItemJobScheduler'] = @{
    id                           = $itemJobScheduler.id
    ownerType                    = $itemJobScheduler.owner.type
    ownerId                      = $itemJobScheduler.owner.id
    itemId                       = $wellKnown['Dataflow'].id
    enabled                      = $itemJobScheduler.enabled
    configurationType            = $itemJobScheduler.configuration.type
    configurationLocalTimeZoneId = $itemJobScheduler.configuration.localTimeZoneId
    createdDateTime              = $itemJobScheduler.createdDateTime
    jobType                      = $JOB_TYPE
  }
}

# Create Dataflow with folder_id if not exists
if (-not $wellKnown.ContainsKey('Folder') -or -not $wellKnown['Folder'] -or -not $wellKnown['Folder'].id) {
  Write-Log -Message "Folder not found or missing 'id'. Cannot create Dataflow with folder_id." -Level 'WARN'
}
else {
  $displayNameTemp = "${displayName}_fld_$($itemNaming["Dataflow"])"

  $dataflows = Invoke-FabricRest -Method 'GET' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/dataflows"
  $dataflow = $dataflows.Response.value | Where-Object { $_.displayName -eq $displayNameTemp }

  if (!$dataflow) {
    Write-Log -Message "Creating Dataflow with folder_id: $displayNameTemp" -Level 'WARN'
    $payload = @{
      displayName = $displayNameTemp
      description = $displayNameTemp
      folderId    = $wellKnown['Folder'].id
    }
    $dataflow = (Invoke-FabricRest -Method 'POST' -Endpoint "workspaces/$($wellKnown['WorkspaceDS'].id)/dataflows" -Payload $payload).Response
  }
  Write-Log -Message "Dataflow with folder_id - Name: $($dataflow.displayName) / ID: $($dataflow.id)"

  $wellKnown['DataflowFolder'] = @{
    id          = $dataflow.id
    displayName = $dataflow.displayName
    folderId    = $dataflow.folderId
  }
}

# Persist all other well-known resources before the immutability request, which can fail
# until OneLake diagnostics have had time to propagate.
$wellKnownJson = $wellKnown | ConvertTo-Json -Depth 10
$wellKnownJson | Set-Content -Path './internal/testhelp/fixtures/.wellknown.json' -Force -NoNewline -Encoding utf8

$immutabilityPolicy = Set-OneLakeImmutabilityPolicy `
  -DestinationWorkspaceId $wellKnown['WorkspaceOneLakeImmutability'].id `
  -SourceWorkspaceId $diagnosticSourceWorkspace.id `
  -SourceLakehouseId $diagnosticSourceLakehouse.id
Write-Log -Message "OneLake immutability is set to $($immutabilityPolicy.retentionDays) days and cannot be shortened or removed." -Level 'WARN'
$wellKnown['OneLakeImmutabilityPolicy'] = @{
  workspaceId   = $wellKnown['WorkspaceOneLakeImmutability'].id
  scope         = $immutabilityPolicy.scope
  retentionDays = [int]$immutabilityPolicy.retentionDays
}

# Save wellknown.json file
$wellKnownJson = $wellKnown | ConvertTo-Json -Depth 10
$wellKnownJson
$wellKnownJson | Set-Content -Path './internal/testhelp/fixtures/.wellknown.json' -Force -NoNewline -Encoding utf8
