function Initialize-RequiredModule {
  param (
    [Parameter(Mandatory = $true)]
    [string]$ModuleName,

    [Parameter(Mandatory = $true)]
    [version]$RequiredVersion
  )

  try {
    # PowerShell's numeric Version omits the prerelease suffix.
    $matchesPin = {
      $psData = ($_.PrivateData ?? @{})['PSData']
      $_.Version -eq $RequiredVersion -and -not ($psData ?? @{})['Prerelease']
    }
    $loadedModules = @(Get-Module -Name $ModuleName -ErrorAction Stop)
    if ($loadedModules.Count -gt 0) {
      if (@($loadedModules | Where-Object $matchesPin).Count -ne $loadedModules.Count) {
        throw "A different version is already loaded. Start a fresh PowerShell session."
      }

      return
    }

    $findPinnedModule = {
      Get-Module -Name $ModuleName -ListAvailable -ErrorAction Stop |
        Where-Object $matchesPin |
        Select-Object -First 1
    }
    $pinnedModule = & $findPinnedModule
    if (-not $pinnedModule) {
      $repository = Get-PSRepository -Name PSGallery -ErrorAction Stop
      # PowerShellGet 3 returns PSResourceGet repository objects, which expose Uri instead.
      $sourceLocation = $repository.PSObject.Properties['SourceLocation'] ?? $repository.PSObject.Properties['Uri']
      if (-not $sourceLocation -or ([string]$sourceLocation.Value).TrimEnd('/') -cne 'https://www.powershellgallery.com/api/v2') {
        throw "PSGallery must use the official https://www.powershellgallery.com/api/v2 endpoint."
      }

      Write-Log -Message "Installing module: $ModuleName ($RequiredVersion)" -Level 'DEBUG'
      if ($sourceLocation.Name -eq 'Uri') {
        Install-PSResource -Name $ModuleName -Version "[$RequiredVersion]" -Repository PSGallery -Scope CurrentUser -TrustRepository -AuthenticodeCheck -AcceptLicense -ErrorAction Stop
      }
      else {
        Install-Module -Name $ModuleName -RequiredVersion $RequiredVersion -AllowClobber -Force -Scope CurrentUser -Repository PSGallery -Confirm:$false -AcceptLicense -ErrorAction Stop
      }
      $pinnedModule = & $findPinnedModule
      if (-not $pinnedModule) {
        throw "The required stable version was not found after installation."
      }
    }

    Write-Log -Message "Importing module: $ModuleName ($RequiredVersion)" -Level 'DEBUG'
    Import-Module -Name $pinnedModule.Path -RequiredVersion $RequiredVersion -Global -ErrorAction Stop
  }
  catch {
    throw "Unable to load required module $ModuleName ($RequiredVersion): $($_.Exception.Message)"
  }
}
