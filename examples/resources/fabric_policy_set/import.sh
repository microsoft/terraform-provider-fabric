# Before you import, add `lifecycle { ignore_changes = [configuration] }` to the resource. Without it, Terraform plans to replace the imported Policy Set.
# terraform import fabric_policy_set.example "<WorkspaceID>/<PolicySetID>"
terraform import fabric_policy_set.example "00000000-0000-0000-0000-000000000000/11111111-1111-1111-1111-111111111111"
