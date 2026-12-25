# Notes:
# - The caller must be an admin of the capacity.
# - Destroying the activation stops the enforcement of the Policy Set.
# - Changes to the enforcement can take up to 15 minutes to take effect.

data "fabric_capacity" "example" {
  display_name = "example"
}

resource "fabric_policy_set" "example" {
  display_name = "example"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  configuration = {
    scope = {
      type = "Capacity"
    }
  }

  # If the Policy Set is replaced, activate the new one before the old one is deleted.
  lifecycle {
    create_before_destroy = true
  }
}

# Example 1 - Activate a Policy Set on a capacity
# The activation fails if another Policy Set is already active on the capacity.
resource "fabric_policy_set_activation" "example" {
  workspace_id  = fabric_policy_set.example.workspace_id
  policy_set_id = fabric_policy_set.example.id
  scope_type    = "Capacity"
  capacity_id   = data.fabric_capacity.example.id
}

# Example 2 - Activate an existing Policy Set and replace the one that is already active on the capacity
resource "fabric_policy_set_activation" "example_allow_replace" {
  workspace_id  = "00000000-0000-0000-0000-000000000000"
  policy_set_id = "11111111-1111-1111-1111-111111111111"
  scope_type    = "Capacity"
  capacity_id   = "22222222-2222-2222-2222-222222222222"
  allow_replace = true
}
