# Example 1 - Enable data collection
resource "fabric_monitoring_data_collection" "example" {
  workspace_id  = "00000000-0000-0000-0000-000000000000"
  monitoring_id = "11111111-1111-1111-1111-111111111111"
  enabled       = true
}

# Example 2 - Move data collection to another Monitoring item in the same workspace
# Keep the previous item with `enabled = false` and use `depends_on` so that it is disabled first
resource "fabric_monitoring_data_collection" "example_previous" {
  workspace_id  = "00000000-0000-0000-0000-000000000000"
  monitoring_id = "22222222-2222-2222-2222-222222222222"
  enabled       = false
}

resource "fabric_monitoring_data_collection" "example_current" {
  workspace_id  = "00000000-0000-0000-0000-000000000000"
  monitoring_id = "33333333-3333-3333-3333-333333333333"
  enabled       = true

  depends_on = [fabric_monitoring_data_collection.example_previous]
}
