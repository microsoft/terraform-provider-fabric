# Exactly one of `configuration` or `definition` must be set.
# None of these examples activates the policy set. A policy set is not enforced until it is activated.

# Example 1 - Item with configuration, no definition
resource "fabric_policy_set" "example" {
  display_name = "example1"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  configuration = {
    scope = {
      type = "Capacity"
    }
  }
}

# Example 2 - Item with definition bootstrapping only
resource "fabric_policy_set" "example_definition_bootstrap" {
  display_name              = "example2"
  description               = "example with definition bootstrapping"
  workspace_id              = "00000000-0000-0000-0000-000000000000"
  definition_update_enabled = false # <-- Disable definition update
  format                    = "Beta"
  definition = {
    "policySet.json" = {
      source = "${local.path}/policySet.json.tmpl"
      tokens = {
        "RULE_NAME" = "Allow engineering items"
        "ITEM_TYPE" = "Lakehouse"
      }
    }
  }
}

# Example 3 - Item with definition update when source or tokens changed
resource "fabric_policy_set" "example_definition_update" {
  display_name = "example3"
  description  = "example with definition update when source or tokens changed"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Beta"
  definition = {
    "policySet.json" = {
      source = "${local.path}/policySet.json.tmpl"
      tokens = {
        "RULE_NAME" = "Allow engineering items"
        "ITEM_TYPE" = "Lakehouse"
      }
    }
  }
}

# Example 4 - Item with custom tokens delimiter
resource "fabric_policy_set" "example_custom_delimiter" {
  display_name = "example4"
  description  = "example with custom tokens delimiter"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Beta"
  definition = {
    "policySet.json" = {
      source           = "${local.path}/policySet-custom-delimiter.json.tmpl"
      tokens_delimiter = "<<>>"
      tokens = {
        "RULE_NAME" = "Allow engineering items"
        "ITEM_TYPE" = "Lakehouse"
      }
    }
  }
}

# Example 5 - Item with parameters processing mode
resource "fabric_policy_set" "example_parameters" {
  display_name = "example5"
  description  = "example with parameters processing mode"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Beta"
  definition = {
    "policySet.json" = {
      source          = "${local.path}/policySet.json"
      processing_mode = "Parameters"
      parameters = [
        {
          type  = "JsonPathReplace"
          find  = "$.policyRules[0].displayName"
          value = "Allow warehouse items"
        },
        {
          type  = "TextReplace"
          find  = "Lakehouse"
          value = "Warehouse"
        }
      ]
    }
  }
}
