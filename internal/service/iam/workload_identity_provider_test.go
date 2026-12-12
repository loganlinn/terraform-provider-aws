// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package iam_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-aws/internal/acctest"
	"github.com/hashicorp/terraform-provider-aws/internal/retry"
	tfiam "github.com/hashicorp/terraform-provider-aws/internal/service/iam"
	"github.com/hashicorp/terraform-provider-aws/names"
)

func TestAccIAMWorkloadIdentityProvider_basic(t *testing.T) {
	ctx := acctest.Context(t)
	rName := acctest.RandomWithPrefix(t, acctest.ResourcePrefix)
	resourceName := "aws_iam_workload_identity_provider.test"

	acctest.ParallelTest(ctx, t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(ctx, t) },
		ErrorCheck:               acctest.ErrorCheck(t, names.IAMServiceID),
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckWorkloadIdentityProviderDestroy(ctx, t),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "aws_iam_workload_identity_provider" "test" {
  provider_name            = %[1]q
  scheme                   = "SPIFFE"
  workload_identity_domain = "%[1]s.example.com"
  description              = "Workload identities for acceptance testing"
}
`, rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckWorkloadIdentityProviderExists(ctx, t, resourceName),
					acctest.CheckResourceAttrGlobalARN(ctx, resourceName, names.AttrARN, "iam", "workload-identity-provider/"+rName),
					resource.TestCheckResourceAttr(resourceName, names.AttrProviderName, rName),
					resource.TestCheckResourceAttr(resourceName, "resource_scope", "ACCOUNT"),
					resource.TestCheckResourceAttr(resourceName, "scheme", "SPIFFE"),
					resource.TestCheckResourceAttr(resourceName, "workload_identity_domain", rName+".example.com"),
					resource.TestCheckResourceAttrSet(resourceName, "create_date"),
					resource.TestCheckResourceAttrSet(resourceName, "provider_id"),
				),
			},
			{
				ResourceName:                         resourceName,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    acctest.AttrImportStateIdFunc(resourceName, names.AttrARN),
				ImportStateVerifyIdentifierAttribute: names.AttrARN,
			},
		},
	})
}

func testAccCheckWorkloadIdentityProviderExists(ctx context.Context, t *testing.T, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("resource not found: %s", n)
		}

		conn := acctest.ProviderMeta(ctx, t).IAMClient(ctx)
		_, err := tfiam.FindWorkloadIdentityProviderByARN(ctx, conn, rs.Primary.Attributes[names.AttrARN])

		return err
	}
}

func testAccCheckWorkloadIdentityProviderDestroy(ctx context.Context, t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		conn := acctest.ProviderMeta(ctx, t).IAMClient(ctx)
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "aws_iam_workload_identity_provider" {
				continue
			}

			arn := rs.Primary.Attributes[names.AttrARN]
			_, err := tfiam.FindWorkloadIdentityProviderByARN(ctx, conn, arn)
			if retry.NotFound(err) {
				continue
			}
			if err != nil {
				return err
			}

			return fmt.Errorf("IAM Workload Identity Provider %s still exists", arn)
		}

		return nil
	}
}
