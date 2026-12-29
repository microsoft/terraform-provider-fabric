# Get item details by name
data "fabric_event_schema_set" "example_by_name" {
  display_name = "example"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Get item details by id
data "fabric_event_schema_set" "example_by_id" {
  id           = "11111111-1111-1111-1111-111111111111"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}
# Get item details with definition
# Examples uses `id` but `display_name` can be used as well
data "fabric_event_schema_set" "example_definition" {
  id                = "11111111-1111-1111-1111-111111111111"
  workspace_id      = "00000000-0000-0000-0000-000000000000"
  format            = "Default"
  output_definition = true
}

# Access event types with a JSONPath expression
output "example_definition_event_types_jsonpath" {
  value = provider::fabric::content_decode(data.fabric_event_schema_set.example_definition.definition["EventSchemaSetDefinition.json"].content, ".eventTypes")
}

# Access event types as a JSON object
output "example_definition_event_types_object" {
  value = provider::fabric::content_decode(data.fabric_event_schema_set.example_definition.definition["EventSchemaSetDefinition.json"].content).eventTypes
}

# This is an invalid data source
# Do not specify `id` and `display_name` in the same data source block
# data "fabric_event_schema_set" "example" {
#   display_name = "example"
#   id           = "11111111-1111-1111-1111-111111111111"
#   workspace_id = "00000000-0000-0000-0000-000000000000"
# }
