# Example 1 - Generation 2 item without a definition
resource "fabric_ontology" "example" {
  display_name = "example"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Example 2 - Legacy JSON definition with bootstrapping only
resource "fabric_ontology" "example_definition_bootstrap" {
  display_name              = "example"
  description               = "example with definition bootstrapping"
  workspace_id              = "00000000-0000-0000-0000-000000000000"
  definition_update_enabled = false
  format                    = "Default"
  definition = {
    "definition.json" = {
      source = "${local.path}/definition.json.tmpl"
    }
  }
}

# Example 3 - Item with definition update when source or tokens changed
resource "fabric_ontology" "example_definition_update" {
  display_name = "example"
  description  = "example with definition update when source or tokens changed"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "definition.json" = {
      source = "${local.path}/definition.json.tmpl"
      tokens = {
        "Key" = "Value"
      }
    }
  }
}

# Example 4 - Item with custom tokens delimiter
resource "fabric_ontology" "example_custom_delimiter" {
  display_name = "example"
  description  = "example with custom tokens delimiter"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "definition.json" = {
      source           = "${local.path}/definition.json.tmpl"
      tokens_delimiter = "{{}}"
      tokens = {
        "Key" = "Value"
      }
    }
  }
}

# Example 5 - Item with parameters processing mode
resource "fabric_ontology" "example_parameters" {
  display_name = "example"
  description  = "example with parameters processing mode"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "definition.json" = {
      source          = "${local.path}/definition.json.tmpl"
      processing_mode = "Parameters"
      parameters = [
        {
          type  = "TextReplace"
          find  = "Key"
          value = "Value"
        }
      ]
    }
  }
}

# Example 6 - Generation 2 item with a minimal managed TMDL definition
resource "fabric_ontology" "example_tmdl" {
  display_name = "OntologyTMDL"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "TMDL"
  definition = {
    ".platform" = {
      source = "${path.module}/definition/platform.json"
    }
    "database.tmdl" = {
      source = "${path.module}/definition/database.tmdl"
    }
  }
}
