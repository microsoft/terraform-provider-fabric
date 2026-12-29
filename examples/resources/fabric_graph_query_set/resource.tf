# Example 1 - Item without definition
resource "fabric_graph_query_set" "example" {
  display_name = "example"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Example 2 - Item with definition bootstrapping only
# The exportedDefinition.json part is a wrapper whose ArtifactContents[0].Value holds the Graph Query Set JSON (as a string).
# GRAPH_MODEL_FOLDER_ID is the ID of the folder that contains the Graph Model (the workspace ID when the Graph Model is at the workspace root).
resource "fabric_graph_query_set" "example_definition_bootstrap" {
  display_name              = "example"
  description               = "example with definition bootstrapping"
  workspace_id              = "00000000-0000-0000-0000-000000000000"
  definition_update_enabled = false
  format                    = "Default"
  definition = {
    "exportedDefinition.json" = {
      source = "${local.path}/exportedDefinition.json.tmpl"
      tokens = {
        "GRAPH_MODEL_ID"        = "11111111-1111-1111-1111-111111111111"
        "GRAPH_MODEL_FOLDER_ID" = "00000000-0000-0000-0000-000000000000"
      }
    }
  }
}

# Example 3 - Item with definition update when source or tokens changed
resource "fabric_graph_query_set" "example_definition_update" {
  display_name = "example"
  description  = "example with definition update when source or tokens changed"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "exportedDefinition.json" = {
      source = "${local.path}/exportedDefinition.json.tmpl"
      tokens = {
        "GRAPH_MODEL_ID"        = "11111111-1111-1111-1111-111111111111"
        "GRAPH_MODEL_FOLDER_ID" = "00000000-0000-0000-0000-000000000000"
      }
    }
  }
}

# Example 4 - Item with custom tokens delimiter
resource "fabric_graph_query_set" "example_custom_delimiter" {
  display_name = "example"
  description  = "example with custom tokens delimiter"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "exportedDefinition.json" = {
      source           = "${local.path}/exportedDefinition.json.tmpl"
      tokens_delimiter = "{{}}"
      tokens = {
        "GRAPH_MODEL_ID"        = "11111111-1111-1111-1111-111111111111"
        "GRAPH_MODEL_FOLDER_ID" = "00000000-0000-0000-0000-000000000000"
      }
    }
  }
}

# Example 5 - Item with parameters processing mode
resource "fabric_graph_query_set" "example_parameters" {
  display_name = "example"
  description  = "example with parameters processing mode"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "exportedDefinition.json" = {
      source          = "${local.path}/exportedDefinition.json.tmpl"
      processing_mode = "Parameters"
      parameters = [
        {
          type  = "JsonPathReplace"
          find  = "$.dependencies[0].ArtifactObjectId"
          value = "11111111-1111-1111-1111-111111111111"
        },
        {
          type  = "TextReplace"
          find  = "{{ .GRAPH_MODEL_ID }}"
          value = "11111111-1111-1111-1111-111111111111"
        },
        {
          type  = "TextReplace"
          find  = "{{ .GRAPH_MODEL_FOLDER_ID }}"
          value = "00000000-0000-0000-0000-000000000000"
        }
      ]
    }
  }
}
