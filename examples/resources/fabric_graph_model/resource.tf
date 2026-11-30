# Example 1 - Item without definition
resource "fabric_graph_model" "example" {
  display_name = "example"
  description  = "Example Graph Model"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Example 2 - Item with definition bootstrapping only
resource "fabric_graph_model" "example_definition_bootstrap" {
  display_name              = "example"
  description               = "example with definition bootstrapping"
  workspace_id              = "00000000-0000-0000-0000-000000000000"
  definition_update_enabled = false
  format                    = "Default"
  definition = {
    "dataSources.json" = {
      source = "${local.path}/dataSources.json.tmpl"
      tokens = {
        "WORKSPACE_ID" = "00000000-0000-0000-0000-000000000000"
        "LAKEHOUSE_ID" = "11111111-1111-1111-1111-111111111111"
      }
    }
    "graphDefinition.json" = {
      source = "${local.path}/graphDefinition.json"
    }
    "graphType.json" = {
      source = "${local.path}/graphType.json"
    }
    "stylingConfiguration.json" = {
      source = "${local.path}/stylingConfiguration.json.tmpl"
      tokens = {
        "NODE_SIZE" = "30"
      }
    }
  }
}

# Example 3 - Item with definition update when source or tokens changed
resource "fabric_graph_model" "example_definition_update" {
  display_name = "example"
  description  = "example with definition update when source or tokens changed"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "dataSources.json" = {
      source = "${local.path}/dataSources.json.tmpl"
      tokens = {
        "WORKSPACE_ID" = "00000000-0000-0000-0000-000000000000"
        "LAKEHOUSE_ID" = "11111111-1111-1111-1111-111111111111"
      }
    }
    "graphDefinition.json" = {
      source = "${local.path}/graphDefinition.json"
    }
    "graphType.json" = {
      source = "${local.path}/graphType.json"
    }
    "stylingConfiguration.json" = {
      source = "${local.path}/stylingConfiguration.json.tmpl"
      tokens = {
        "NODE_SIZE" = "30"
      }
    }
  }
}

# Example 4 - Item with custom tokens delimiter
resource "fabric_graph_model" "example_custom_delimiter" {
  display_name = "example"
  description  = "example with custom tokens delimiter"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "dataSources.json" = {
      source           = "${local.path}/dataSources-custom-delimiter.json.tmpl"
      tokens_delimiter = "<<>>"
      tokens = {
        "WORKSPACE_ID" = "00000000-0000-0000-0000-000000000000"
        "LAKEHOUSE_ID" = "11111111-1111-1111-1111-111111111111"
      }
    }
    "graphDefinition.json" = {
      source = "${local.path}/graphDefinition.json"
    }
    "graphType.json" = {
      source = "${local.path}/graphType.json"
    }
    "stylingConfiguration.json" = {
      source = "${local.path}/stylingConfiguration.json.tmpl"
      tokens = {
        "NODE_SIZE" = "30"
      }
    }
  }
}

# Example 5 - Item with parameters processing mode
resource "fabric_graph_model" "example_parameters" {
  display_name = "example"
  description  = "example with parameters processing mode"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  format       = "Default"
  definition = {
    "dataSources.json" = {
      source          = "${local.path}/dataSources.json.tmpl"
      processing_mode = "Parameters"
      parameters = [
        {
          type  = "JsonPathReplace"
          find  = "$.dataSources[0].properties.path"
          value = "abfss://00000000-0000-0000-0000-000000000000@onelake.dfs.fabric.microsoft.com/11111111-1111-1111-1111-111111111111/Tables/publicholidays"
        }
      ]
    }
    "graphDefinition.json" = {
      source = "${local.path}/graphDefinition.json"
    }
    "graphType.json" = {
      source = "${local.path}/graphType.json"
    }
    "stylingConfiguration.json" = {
      source = "${local.path}/stylingConfiguration.json.tmpl"
      tokens = {
        "NODE_SIZE" = "30"
      }
    }
  }
}

# Example 6 - Scheduled graph refresh
resource "fabric_item_job_scheduler" "example_graph_refresh" {
  workspace_id = "00000000-0000-0000-0000-000000000000"
  item_id      = fabric_graph_model.example_definition_update.id
  job_type     = "RefreshGraph"
  enabled      = true
  configuration = {
    start_date_time = "2026-12-01T00:00:00Z"
    end_date_time   = "2027-12-01T00:00:00Z"
    type            = "Cron"
    interval        = 60
  }
}