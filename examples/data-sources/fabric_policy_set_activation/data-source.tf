data "fabric_capacity" "example" {
  display_name = "example"
}

# Get the Policy Set that is active on a capacity
data "fabric_policy_set_activation" "example" {
  capacity_id = data.fabric_capacity.example.id
}
