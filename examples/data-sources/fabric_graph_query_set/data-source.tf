# Get item details by name
data "fabric_graph_query_set" "example_by_name" {
  display_name = "example"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Get item details by id
data "fabric_graph_query_set" "example_by_id" {
  id           = "11111111-1111-1111-1111-111111111111"
  workspace_id = "00000000-0000-0000-0000-000000000000"
}

# Get item details with definition
# Examples uses `id` but `display_name` can be used as well
data "fabric_graph_query_set" "example_definition" {
  id                = "11111111-1111-1111-1111-111111111111"
  workspace_id      = "00000000-0000-0000-0000-000000000000"
  format            = "Default"
  output_definition = true
}

# Access the content of the definition with JSONPath expression
# The exportedDefinition.json part is a wrapper whose ArtifactContents[0].Value holds the Graph Query Set JSON (as a string)
output "example_definition_content_jsonpath" {
  value = provider::fabric::content_decode(data.fabric_graph_query_set.example_definition.definition["exportedDefinition.json"].content, ".ArtifactContents[0].Value")
}

# Access the content of the definition as JSON object
output "example_definition_content_object" {
  value = jsondecode(provider::fabric::content_decode(data.fabric_graph_query_set.example_definition.definition["exportedDefinition.json"].content).ArtifactContents[0].Value)
}

# This is an invalid data source
# Do not specify `id` and `display_name` in the same data source block
# data "fabric_graph_query_set" "example" {
#   display_name = "example"
#   id           = "11111111-1111-1111-1111-111111111111"
#   workspace_id = "00000000-0000-0000-0000-000000000000"
# }
