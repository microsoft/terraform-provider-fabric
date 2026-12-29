# Example 1 - Event Schema Set without a definition
resource "fabric_event_schema_set" "example" {
  display_name = "event_schema_set_basic"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Example 2 - Item with definition bootstrapping only
resource "fabric_event_schema_set" "example_definition_bootstrap" {
  display_name              = "event_schema_set_bootstrap"
  description               = "example with definition bootstrapping"
  workspace_id              = "00000000-0000-0000-0000-000000000000"
  definition_update_enabled = false
  format                    = "Default"
  definition = {
    "EventSchemaSetDefinition.json" = {
      source = "${local.path}/EventSchemaSetDefinition.json"
    }
  }
}

# Example 3 - Item with definition update when source or tokens changed
resource "fabric_event_schema_set" "example_definition_update" {
  display_name = "event_schema_set_definition_update"
  description  = "example with definition update when source or tokens changed"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "EventSchemaSetDefinition.json" = {
      source = "${local.path}/EventSchemaSetDefinition.json.tmpl"
      tokens = {
        "MyValue1" = "EventSchemaSetExample"
        "MyValue2" = "v2"
      }
    }
  }
}

# Example 4 - Item with custom tokens delimiter
resource "fabric_event_schema_set" "example_custom_delimiter" {
  display_name = "event_schema_set_custom_delimiter"
  description  = "example with custom tokens delimiter"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "EventSchemaSetDefinition.json" = {
      source           = "${local.path}/EventSchemaSetDefinition-custom-delimiter.json.tmpl"
      tokens_delimiter = "<<>>"
      tokens = {
        "MyValue1" = "EventSchemaSetExample"
        "MyValue2" = "v2"
      }
    }
  }
}

# Example 5 - Item with parameters processing mode
resource "fabric_event_schema_set" "example_parameters" {
  display_name = "event_schema_set_parameters"
  description  = "example with parameters processing mode"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "EventSchemaSetDefinition.json" = {
      source          = "${local.path}/EventSchemaSetDefinition.json"
      processing_mode = "Parameters"
      parameters = [
        {
          type  = "JsonPathReplace"
          find  = "$.eventTypes[0].description"
          value = "Parameterized event type"
        },
        {
          type  = "TextReplace"
          find  = "Bicycle schema"
          value = "Parameterized bicycle schema"
        }
      ]
    }
  }
}
