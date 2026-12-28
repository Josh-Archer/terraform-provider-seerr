# In Terraform 1.5.0 and later, use an import block to import seerr_issue_comment. For example:
#
# import {
#   to = seerr_issue_comment.example
#   id = "1"
# }

# The comment ID. `issue_id` is looked up from the issue list; you can also import as `<issue_id>/<comment_id>`, e.g. `23/101`.
# Otherwise, use the terraform import command:
terraform import seerr_issue_comment.example 1
