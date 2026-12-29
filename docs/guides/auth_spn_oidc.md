---
page_title: "Authenticating using a Service Principal and OpenID Connect (OIDC)"
subcategory: "Authentication"
description: |-

---

# Authenticating using a Service Principal and OpenID Connect (OIDC)

---

Federated identity credentials are a type of credential that allows workloads, such as GitHub Actions, workloads running on Kubernetes, or workloads running in compute platforms outside of Azure access Microsoft Entra protected resources without needing to manage secrets using workload identity federation.

## Setting up Entra Application and Service Principal

Follow [Creating an App Registration for the Service Principal context (SPN)](./auth_app_reg_spn.md) guide.

## Configure Entra App to trust a GitHub repository

### Using Azure Portal (GitHub)

1. In the [Microsoft Entra admin center](https://entra.microsoft.com), or the [Azure Government portal](https://portal.azure.us) for GCC High, open **App registrations** and select your application.
1. Select **Certificates & secrets** > **Federated credentials** > **Add credential**.
1. In the **Federated credential scenario** drop-down box, select **GitHub Actions deploying Azure resources**.
1. Specify the **Organization** and **Repository** for your GitHub Actions workflow. For **Entity type**, select **Environment**, **Branch**, **Pull Request**, or **Tag** and specify the value. The values must exactly match the configuration in the GitHub workflow. For our example, let's select **Branch** and specify `main`.
1. Add a **Name** for the federated credential.
1. The **Issuer**, **Audiences**, and **Subject identifier** fields auto-populate based on the values you entered.
1. Click **Add** to configure the federated credential.

### Using Azure CLI (GitHub)

```shell
# Create application federated identity credential
az ad app federated-credential create --id "00000000-0000-0000-0000-000000000000" --parameters credential.json
```

Where the `credential.json` contains the following content:

```json
{
  "name": "branch-main",
  "issuer": "https://token.actions.githubusercontent.com",
  "subject": "repo:YOUR-GITHUB-ORG/YOUR-GITHUB-REPO:refs:refs/heads/main",
  "description": "Deployments from the main branch",
  "audiences": [
    "api://AzureADTokenExchange"
  ]
}
```

See the [official documentation](https://learn.microsoft.com/cli/azure/ad/app/federated-credential?view=azure-cli-latest#az-ad-app-federated-credential-create) for more details.

## Configure Entra App to trust a Generic OIDC issuer

### Using Azure Portal (Generic)

1. In the [Microsoft Entra admin center](https://entra.microsoft.com), or the [Azure Government portal](https://portal.azure.us) for GCC High, open **App registrations** and select your application.
1. Select **Certificates & secrets** > **Federated credentials** > **Add credential**.
1. In the **Federated credential scenario** drop-down box, select **Other issuer**.
1. Refer to the instructions from your OIDC provider for completing the form, before choosing a **Name** for the federated credential and clicking the **Add** button.

## Configuring Terraform to use the OIDC

Now that we have our federated credential for Entra App and ready to use, it's possible to configure Terraform in a few different ways.

For GCC High, set `environment = "gcchigh"` in the Fabric provider or `FABRIC_ENVIRONMENT=gcchigh`. Azure DevOps service connections used with the examples below must also target `AzureUSGovernment`. For Bleu, set `environment = "bleu"` in the Fabric provider or `FABRIC_ENVIRONMENT=bleu`.

### Environment Variables

Whether using OIDC with a generic token, GitHub Action, or Azure DevOps Pipeline, you need these common environment variables shown in the examples below.

```shell
# sh
export FABRIC_USE_OIDC=true
export FABRIC_TENANT_ID="00000000-0000-0000-0000-000000000000"
export FABRIC_CLIENT_ID="00000000-0000-0000-0000-000000000000"
```

```powershell
# PowerShell
$env:FABRIC_USE_OIDC = $true
$env:FABRIC_TENANT_ID = '00000000-0000-0000-0000-000000000000'
$env:FABRIC_CLIENT_ID = '00000000-0000-0000-0000-000000000000'
```

### Generic OIDC token (Environment Variables)

The provider will use the `FABRIC_OIDC_TOKEN` environment variable as an OIDC token. You can use this variable to specify the token provided by your OIDC provider. If your OIDC provider provides an ID token in a file, you can specify the path to this file with the `FABRIC_OIDC_TOKEN_FILE_PATH` environment variable.

### Custom OIDC request endpoints

To request an ID token from a custom issuer, configure exactly one complete pair:

| Source | HTTPS request URL | Bearer token |
| --- | --- | --- |
| Terraform provider block | `oidc_request_url` | `oidc_request_token` |
| Fabric environment | `FABRIC_OIDC_REQUEST_URL` | `FABRIC_OIDC_REQUEST_TOKEN` |
| ARM environment | `ARM_OIDC_REQUEST_URL` | `ARM_OIDC_REQUEST_TOKEN` |

Do not split a pair across sources or set multiple custom pairs. For example, if CI supplies `ARM_OIDC_REQUEST_TOKEN`, set `ARM_OIDC_REQUEST_URL` in the same trusted job and remove `oidc_request_url` from Terraform. A complete custom pair takes precedence over ambient GitHub Actions credentials.

The provider allows internal HTTPS issuers, including GitHub Enterprise Server and Azure DevOps Server, without a public hostname allowlist. It does not follow redirects when requesting ID tokens. Use an unambiguous path without dot segments or encoded separators and a decimal port from 1 to 65535 without leading zeros.

**Trust boundary:** The deployment owner must control both the endpoint and the credential, including any variables or secret references used to populate them. Pairing prevents accidental mixing; it cannot tell whether Terraform obtained a token indirectly or whether an issuer is trustworthy. Protect runner variables and job definitions. Do not run unreviewed Terraform, modules, or scripts with privileged credentials or permission to mint tokens. Use a separate unprivileged job for untrusted changes.

### GitHub Actions (Environment Variables)

When running in GitHub Actions, the provider detects the `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN` environment variables set by the runner.

The requested ID token audience defaults to `api://AzureADTokenExchange` and must match the app's federated credential. If a different audience is configured, supply it in the `audience` query parameter of `oidc_request_url` or `FABRIC_OIDC_REQUEST_URL` (matching the runner URL when using the GitHub Actions runner token).

With the runner token, set at most one audience override. The provider rejects a different endpoint or routing parameters and sends the request to the runner URL. Only the `audience` value can change.

For GitHub Actions workflows, you'll need to ensure the workflow has `write` permissions for the `id-token`.

```yaml
permissions:
  id-token: write
  contents: read
```

For more information about OIDC in GitHub Actions, see [official documentation](https://docs.github.com/actions/deployment/security-hardening-your-deployments/configuring-openid-connect-in-cloud-providers).

### Azure DevOps Pipelines (Environment Variables)

With an Azure DevOps service connection, the provider uses `SYSTEM_OIDCREQUESTURI` (over HTTPS) with `SYSTEM_ACCESSTOKEN`, `FABRIC_OIDC_REQUEST_TOKEN`, `ARM_OIDC_REQUEST_TOKEN`, or `oidc_request_token`. This is not a custom issuer pair. Omit `oidc_request_url`, `FABRIC_OIDC_REQUEST_URL`, and `ARM_OIDC_REQUEST_URL`; a conflicting URL causes configuration to fail before any request. An ambient Azure DevOps bearer cannot be used with a GitHub Actions or custom endpoint, and an ambient GitHub Actions bearer cannot be used with an Azure DevOps service connection.

```yaml
steps:
  # Bash example
  - bash: terraform apply -auto-approve
    env:
      FABRIC_USE_OIDC: true
      FABRIC_TENANT_ID: 00000000-0000-0000-0000-000000000000
      FABRIC_CLIENT_ID: 00000000-0000-0000-0000-000000000000
      SYSTEM_ACCESSTOKEN: $(System.AccessToken)
      FABRIC_AZURE_DEVOPS_SERVICE_CONNECTION_ID: "your-service-connection-id"

  # PowerShell example
  - powershell: terraform apply -auto-approve
    env:
      FABRIC_USE_OIDC: true
      FABRIC_TENANT_ID: 00000000-0000-0000-0000-000000000000
      FABRIC_CLIENT_ID: 00000000-0000-0000-0000-000000000000
      SYSTEM_ACCESSTOKEN: $(System.AccessToken)
      FABRIC_AZURE_DEVOPS_SERVICE_CONNECTION_ID: "your-service-connection-id"
```

Be aware that `FABRIC_AZURE_DEVOPS_SERVICE_CONNECTION_ID` is an ID (GUID), not a Service Connection name. You can locate it in the URL of the Service Connection details page.
`https://dev.azure.com/<ORG>/<PROJECT>/_settings/adminservices?resourceId=<YOUR_SERVICE_CONNECTION_ID>`

For more information about OIDC in Azure DevOps Pipelines, see:

- [Create an Azure Resource Manager service connection that uses workload identity federation](https://learn.microsoft.com/azure/devops/pipelines/library/connect-to-azure?view=azure-devops#create-an-azure-resource-manager-service-connection-that-uses-workload-identity-federation)
- [System.AccessToken](https://learn.microsoft.com/azure/devops/pipelines/build/variables?view=azure-devops&tabs=yaml#systemaccesstoken)

### Azure DevOps Pipelines with Azure CLI

You can leverage `AzureCLI@2` task to enable Azure CLI's native OIDC authentication for service principals with a Workload Identity Federation service connection. Here, no extra OIDC configuration is needed; adding any may disrupt your authentication since it's handled by Azure CLI.

```yaml
steps:
  - task: AzureCLI@2
    env:
      FABRIC_USE_CLI: true
    inputs:
      azureSubscription: "your-service-connection-name"
      scriptType: bash
      scriptLocation: inlineScript
      inlineScript: |
        terraform apply -auto-approve
```

For more information about OIDC in Azure DevOps Pipelines, see:

- [Create an Azure Resource Manager service connection that uses workload identity federation](https://learn.microsoft.com/azure/devops/pipelines/library/connect-to-azure?view=azure-devops#create-an-azure-resource-manager-service-connection-that-uses-workload-identity-federation)
- [System.AccessToken](https://learn.microsoft.com/azure/devops/pipelines/build/variables?view=azure-devops&tabs=yaml#systemaccesstoken)

### Provider Block

The following Terraform and Provider blocks can be specified, where `0.0.0` is the version of the Fabric Provider that you'd like to use:

```terraform
# We strongly recommend using the required_providers block to set the Fabric Provider source and version being used
terraform {
  required_version = ">= 1.8, < 2.0"
  required_providers {
    fabric = {
      source  = "microsoft/fabric"
      version = "0.0.0" # Check for the latest version on the Terraform Registry
    }
  }
}

# Configure the Microsoft Fabric Provider
provider "fabric" {
  use_oidc = true
}
```
