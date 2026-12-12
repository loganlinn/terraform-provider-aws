# Copyright IBM Corp. 2014, 2026
# SPDX-License-Identifier: MPL-2.0

resource "aws_iam_workload_identity_provider" "test" {
  provider_name = var.rName
  scheme        = "NONE"
}

variable "rName" {
  description = "Name for resource"
  type        = string
  nullable    = false
}
