// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package iam

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/YakDriver/regexache"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	awstypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-provider-aws/internal/errs"
	"github.com/hashicorp/terraform-provider-aws/internal/errs/fwdiag"
	"github.com/hashicorp/terraform-provider-aws/internal/framework"
	"github.com/hashicorp/terraform-provider-aws/internal/framework/flex"
	fwtypes "github.com/hashicorp/terraform-provider-aws/internal/framework/types"
	lazystringvalidator "github.com/hashicorp/terraform-provider-aws/internal/framework/validators/stringvalidator/lazy"
	"github.com/hashicorp/terraform-provider-aws/internal/retry"
	"github.com/hashicorp/terraform-provider-aws/internal/smerr"
	tftags "github.com/hashicorp/terraform-provider-aws/internal/tags"
	"github.com/hashicorp/terraform-provider-aws/internal/tfresource"
	"github.com/hashicorp/terraform-provider-aws/names"
)

// @FrameworkResource("aws_iam_workload_identity_provider", name="Workload Identity Provider")
// @ArnIdentity
// @Tags(identifierAttribute="arn", resourceType="WorkloadIdentityProvider")
// @Testing(hasNoPreExistingResource=true)
// @Testing(importStateIdAttribute="arn")
func newWorkloadIdentityProviderResource(_ context.Context) (resource.ResourceWithConfigure, error) {
	r := &workloadIdentityProviderResource{}
	r.SetDefaultDeleteTimeout(5 * time.Minute)

	return r, nil
}

type workloadIdentityProviderResource struct {
	framework.ResourceWithModel[workloadIdentityProviderResourceModel]
	framework.WithImportByIdentity
	framework.WithTimeouts
}

type workloadIdentityProviderResourceModel struct {
	ARN                    types.String                                                    `tfsdk:"arn"`
	CreateDate             timetypes.RFC3339                                               `tfsdk:"create_date"`
	Description            types.String                                                    `tfsdk:"description"`
	ProviderID             types.String                                                    `tfsdk:"provider_id"`
	ProviderName           types.String                                                    `tfsdk:"provider_name"`
	ResourceScope          fwtypes.StringEnum[awstypes.WorkloadIdentityProviderScopeType]  `tfsdk:"resource_scope"`
	Scheme                 fwtypes.StringEnum[awstypes.WorkloadIdentityProviderSchemeType] `tfsdk:"scheme"`
	Tags                   tftags.Map                                                      `tfsdk:"tags"`
	TagsAll                tftags.Map                                                      `tfsdk:"tags_all"`
	Timeouts               timeouts.Value                                                  `tfsdk:"timeouts"`
	WorkloadIdentityDomain types.String                                                    `tfsdk:"workload_identity_domain"`
}

func (r *workloadIdentityProviderResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			names.AttrARN: framework.ARNAttributeComputedOnly(),
			"create_date": schema.StringAttribute{
				CustomType:    timetypes.RFC3339Type{},
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			names.AttrDescription: schema.StringAttribute{
				Optional:      true,
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(255),
					lazystringvalidator.RegexMatches(`^[\t\n\r\x20-\x7E\x{00A1}-\x{00FF}]*$`, "must contain only characters supported by IAM descriptions"),
				},
			},
			"provider_id": framework.IDAttribute(),
			names.AttrProviderName: schema.StringAttribute{
				Required:      true,
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 128),
					lazystringvalidator.RegexMatches(`^[A-Za-z0-9_.-]+$`, "must contain only letters, digits, underscores, periods, or hyphens"),
				},
			},
			"resource_scope": schema.StringAttribute{
				CustomType:    fwtypes.StringEnumType[awstypes.WorkloadIdentityProviderScopeType](),
				Optional:      true,
				Computed:      true,
				Default:       fwtypes.StringEnumType[awstypes.WorkloadIdentityProviderScopeType]().AttributeDefault(awstypes.WorkloadIdentityProviderScopeTypeAccount),
				PlanModifiers: replace,
			},
			"scheme": schema.StringAttribute{
				CustomType:    fwtypes.StringEnumType[awstypes.WorkloadIdentityProviderSchemeType](),
				Required:      true,
				PlanModifiers: replace,
			},
			names.AttrTags:    tftags.TagsAttribute(),
			names.AttrTagsAll: tftags.TagsAttributeComputedOnly(),
			"workload_identity_domain": schema.StringAttribute{
				Optional:      true,
				PlanModifiers: replace,
				Validators: []validator.String{
					// The length limit also caps the domain at 32 labels.
					stringvalidator.LengthBetween(1, 64),
					lazystringvalidator.RegexMatches(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`, "must be a lowercase domain name"),
				},
			},
		},
		Blocks: map[string]schema.Block{
			names.AttrTimeouts: timeouts.Block(ctx, timeouts.Opts{Delete: true}),
		},
	}
}

func (r *workloadIdentityProviderResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data workloadIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.WorkloadIdentityDomain.IsUnknown() {
		return
	}

	switch data.Scheme.ValueEnum() {
	case awstypes.WorkloadIdentityProviderSchemeTypeSpiffe:
		if data.WorkloadIdentityDomain.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("workload_identity_domain"), "Missing workload identity domain", "Configure workload_identity_domain when scheme is SPIFFE.")
		}
	case awstypes.WorkloadIdentityProviderSchemeTypeNone:
		if !data.WorkloadIdentityDomain.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("workload_identity_domain"), "Unexpected workload identity domain", "Omit workload_identity_domain when scheme is NONE.")
		}
	}
}

func (r *workloadIdentityProviderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data workloadIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	input := iam.CreateWorkloadIdentityProviderInput{Tags: getTagsIn(ctx)}
	resp.Diagnostics.Append(flex.Expand(ctx, data, &input)...)
	if resp.Diagnostics.HasError() {
		return
	}

	conn := r.Meta().IAMClient(ctx)
	output, err := conn.CreateWorkloadIdentityProvider(ctx, &input)
	if err != nil {
		smerr.AddError(ctx, &resp.Diagnostics, err, smerr.ID, data.ProviderName.ValueString())
		return
	}
	if output == nil || aws.ToString(output.Arn) == "" {
		smerr.AddError(ctx, &resp.Diagnostics, errors.New("missing workload identity provider ARN in create response"), smerr.ID, data.ProviderName.ValueString())
		return
	}

	data.ARN = flex.StringToFramework(ctx, output.Arn)
	data.CreateDate = flex.TimeToFramework(ctx, output.CreateDate)
	data.ProviderID = flex.StringToFramework(ctx, output.ProviderId)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *workloadIdentityProviderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data workloadIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	conn := r.Meta().IAMClient(ctx)
	arn := data.ARN.ValueString()
	output, err := findWorkloadIdentityProviderByARN(ctx, conn, arn)
	if retry.NotFound(err) {
		resp.Diagnostics.Append(fwdiag.NewResourceNotFoundWarningDiagnostic(err))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		smerr.AddError(ctx, &resp.Diagnostics, err, smerr.ID, arn)
		return
	}

	resp.Diagnostics.Append(flex.Flatten(ctx, output, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	setTagsOut(ctx, output.Tags)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *workloadIdentityProviderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// The tagging interceptor applies the only in-place changes.
	resp.State.Raw = req.Plan.Raw
}

func (r *workloadIdentityProviderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data workloadIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	conn := r.Meta().IAMClient(ctx)
	arn := data.ARN.ValueString()
	timeout := r.DeleteTimeout(ctx, data.Timeouts)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	input := iam.DeleteWorkloadIdentityProviderInput{WorkloadIdentityProviderArn: aws.String(arn)}
	output, err := tfresource.RetryWhenIsA[*iam.DeleteWorkloadIdentityProviderOutput, *awstypes.ConcurrentModificationException](ctx, timeout, func(ctx context.Context) (*iam.DeleteWorkloadIdentityProviderOutput, error) {
		return conn.DeleteWorkloadIdentityProvider(ctx, &input)
	})
	if errs.IsA[*awstypes.NoSuchEntityException](err) {
		return
	}
	if err != nil {
		smerr.AddError(ctx, &resp.Diagnostics, err, smerr.ID, arn)
		return
	}

	if output == nil || aws.ToString(output.DeletionTaskId) == "" {
		smerr.AddError(ctx, &resp.Diagnostics, errors.New("missing deletion task ID in delete response"), smerr.ID, arn)
		return
	}

	if err := waitWorkloadIdentityProviderDeleted(ctx, conn, output.DeletionTaskId, timeout); err != nil {
		smerr.AddError(ctx, &resp.Diagnostics, err, smerr.ID, arn)
	}
}

func (r *workloadIdentityProviderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	arnPath := path.Root(names.AttrARN)
	value := req.ID
	if value == "" && req.Identity != nil {
		resp.Diagnostics.Append(req.Identity.GetAttribute(ctx, arnPath, &value)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Organization-scoped ARNs contain an organization ID in the account field.
	// IAM authorizes access to the organization resource during Read.
	parsed, err := arn.Parse(value)
	if err != nil || parsed.Service != "iam" || parsed.Region != "" ||
		!strings.HasPrefix(parsed.Resource, "workload-identity-provider/") ||
		!regexache.MustCompile(`^o-[a-z0-9]{10,32}$`).MatchString(parsed.AccountID) {
		r.WithImportByIdentity.ImportState(ctx, req, resp)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, arnPath, value)...)
	if resp.Identity != nil && !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, arnPath, value)...)
	}
}

func findWorkloadIdentityProviderByARN(ctx context.Context, conn *iam.Client, arn string) (*iam.GetWorkloadIdentityProviderOutput, error) {
	input := iam.GetWorkloadIdentityProviderInput{WorkloadIdentityProviderArn: aws.String(arn)}
	output, err := conn.GetWorkloadIdentityProvider(ctx, &input)
	if errs.IsA[*awstypes.NoSuchEntityException](err) {
		return nil, &retry.NotFoundError{LastError: err}
	}
	if err != nil {
		return nil, err
	}
	if output == nil || aws.ToString(output.Arn) == "" {
		return nil, errors.New("missing workload identity provider ARN in read response")
	}

	return output, nil
}

func waitWorkloadIdentityProviderDeleted(ctx context.Context, conn *iam.Client, taskID *string, timeout time.Duration) error {
	input := iam.GetWorkloadIdentityProviderDeletionStatusInput{DeletionTaskId: taskID}
	stateConf := &retry.StateChangeConfOf[*iam.GetWorkloadIdentityProviderDeletionStatusOutput, awstypes.DeletionTaskStatusType]{
		Pending: []awstypes.DeletionTaskStatusType{awstypes.DeletionTaskStatusTypeNotStarted, awstypes.DeletionTaskStatusTypeInProgress},
		Target:  []awstypes.DeletionTaskStatusType{awstypes.DeletionTaskStatusTypeSucceeded},
		Refresh: func(ctx context.Context) (*iam.GetWorkloadIdentityProviderDeletionStatusOutput, awstypes.DeletionTaskStatusType, error) {
			output, err := conn.GetWorkloadIdentityProviderDeletionStatus(ctx, &input)
			if err != nil {
				return nil, "", err
			}
			return output, output.Status, nil
		},
		Timeout: timeout,
	}
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}
