resource "aws_iam_workload_identity_provider" "test" {
  provider_name = var.rName
  scheme        = "NONE"

{{- template "tags" . }}
}
