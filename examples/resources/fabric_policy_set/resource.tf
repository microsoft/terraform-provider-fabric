# Notes:
# - A Policy Set is not enforced until it is activated. This resource does not activate it.
# - The scope cannot be changed after creation. Changing it replaces the Policy Set.
# - This resource does not manage the rules of the Policy Set.
# - An imported Policy Set has no `configuration` in the state, so Terraform plans to replace it. See example 3 to prevent that.

# Example 1 - Item with capacity scope
resource "fabric_policy_set" "example" {
  display_name = "example1"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  configuration = {
    scope = {
      type = "Capacity"
    }
  }
}

# Example 2 - Item with tenant scope
resource "fabric_policy_set" "example_tenant" {
  display_name = "example2"
  description  = "example with tenant scope"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  configuration = {
    scope = {
      type = "Tenant"
    }
  }
}

# Example 3 - Import an existing item without replacing it
# Set `configuration` to the scope of the existing Policy Set.
# While `ignore_changes` is set, Terraform ignores changes to the scope.
import {
  to = fabric_policy_set.example_import
  id = "00000000-0000-0000-0000-000000000000/11111111-1111-1111-1111-111111111111"
}

resource "fabric_policy_set" "example_import" {
  display_name = "example3"
  workspace_id = "00000000-0000-0000-0000-000000000000"
  configuration = {
    scope = {
      type = "Capacity"
    }
  }

  lifecycle {
    ignore_changes = [configuration]
  }
}
