// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package iam

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-provider-aws/names"
)

func TestWorkloadIdentityProviderDomainValidation(t *testing.T) {
	t.Parallel()

	var resp resource.SchemaResponse
	r := &workloadIdentityProviderResource{}
	r.Schema(t.Context(), resource.SchemaRequest{}, &resp)
	domain := resp.Schema.Attributes["workload_identity_domain"].(schema.StringAttribute)

	for _, tc := range []struct {
		value string
		valid bool
	}{
		{value: "example-1.test", valid: true},
		{value: strings.Repeat("a.", 31) + "ab", valid: true},
		{value: strings.Repeat("a.", 32) + "a"},
		{value: strings.Repeat("a", 64)},
		{value: "example-.test"},
		{value: "Example.test"},
	} {
		req := validator.StringRequest{ConfigValue: types.StringValue(tc.value)}
		var resp validator.StringResponse
		for _, v := range domain.Validators {
			v.ValidateString(t.Context(), req, &resp)
		}
		if accepted := !resp.Diagnostics.HasError(); accepted != tc.valid {
			t.Errorf("domain %q: accepted = %t, want %t", tc.value, accepted, tc.valid)
		}
	}
}

func TestWorkloadIdentityProviderImportOrganizationARN(t *testing.T) {
	t.Parallel()

	const arn = "arn:aws:iam::o-a1b2c3d4e5:workload-identity-provider/example"
	arnPath := path.Root(names.AttrARN)
	r := &workloadIdentityProviderResource{}
	var schemaResponse resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &schemaResponse)
	identitySchema := identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			names.AttrARN: identityschema.StringAttribute{RequiredForImport: true},
		},
	}
	ctx := t.Context()
	newIdentity := func(t *testing.T) *tfsdk.ResourceIdentity {
		return &tfsdk.ResourceIdentity{
			Raw:    tftypes.NewValue(identitySchema.Type().TerraformType(t.Context()), nil),
			Schema: identitySchema,
		}
	}
	identity := newIdentity(t)
	if diags := identity.SetAttribute(ctx, arnPath, arn); diags.HasError() {
		t.Fatal(diags)
	}

	for name, req := range map[string]resource.ImportStateRequest{
		"ID":       {ID: arn},
		"identity": {Identity: identity},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			resp := resource.ImportStateResponse{
				State: tfsdk.State{
					Raw:    tftypes.NewValue(schemaResponse.Schema.Type().TerraformType(ctx), nil),
					Schema: schemaResponse.Schema,
				},
				Identity: newIdentity(t),
			}
			r.ImportState(ctx, req, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}

			var stateARN, identityARN string
			if diags := resp.State.GetAttribute(ctx, arnPath, &stateARN); diags.HasError() {
				t.Fatal(diags)
			}
			if diags := resp.Identity.GetAttribute(ctx, arnPath, &identityARN); diags.HasError() {
				t.Fatal(diags)
			}
			if stateARN != arn || identityARN != arn {
				t.Errorf("imported state ARN = %q, identity ARN = %q, want %q for both", stateARN, identityARN, arn)
			}
		})
	}
}
