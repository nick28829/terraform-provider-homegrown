// Package provider describes a garden's resources to OpenTofu and Terraform.
package provider

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type homegrown struct{ version string }

// New returns the provider in the form that the plugin server needs.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return homegrown{version} }
}

func (p homegrown) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName, r.Version = "homegrown", p.version
}

func (homegrown) Schema(_ context.Context, _ provider.SchemaRequest, r *provider.SchemaResponse) {
	r.Schema = schema.Schema{
		MarkdownDescription: "Manages apps and their surroundings in a [Homegrown](https://homegrown-cloud.tech) garden, a private cloud on your own servers.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				Optional: true, Sensitive: true,
				MarkdownDescription: "Machine token of a project, from `homegrown machine add`. Without it, the provider uses the environment variable `HOMEGROWN_TOKEN`, or the session of `homegrown login`. " +
					"A machine token cannot manage projects and gateways. An operator's session can.",
			},
		},
	}
}

func (homegrown) Configure(ctx context.Context, q provider.ConfigureRequest, r *provider.ConfigureResponse) {
	var token types.String
	r.Diagnostics.Append(q.Config.GetAttribute(ctx, path.Root("token"), &token)...)
	if r.Diagnostics.HasError() {
		return
	}
	if token.IsUnknown() {
		r.Diagnostics.AddAttributeError(path.Root("token"), "The token is not known yet", "It must not come from a resource that is created in the same run.")
		return
	}
	text := token.ValueString()
	if text == "" {
		text = os.Getenv("HOMEGROWN_TOKEN")
	}
	var a access
	var err error
	if text != "" {
		a, err = parseToken(text)
	} else {
		a, err = readLogin(loginFile())
	}
	if err != nil {
		r.Diagnostics.AddError("No access to the garden", err.Error())
		return
	}
	r.ResourceData = &client{a}
}

func (homegrown) DataSources(context.Context) []func() datasource.DataSource { return nil }

func (homegrown) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &app{} },
		func() resource.Resource { return &secret{} },
		func() resource.Resource { return &registry{} },
		func() resource.Resource { return &project{} },
		func() resource.Resource { return &gateway{} },
	}
}

// base is the part that all resources share.
type base struct{ client *client }

func (b *base) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if c, ok := q.ProviderData.(*client); ok {
		b.client = c
	}
}

func problem(d *diag.Diagnostics, what string, err error) {
	if err != nil {
		d.AddError(what, err.Error())
	}
}

// remove deletes something that may be gone already.
func (b *base) remove(ctx context.Context, d *diag.Diagnostics, path string) {
	if err := b.client.call(ctx, http.MethodDelete, path, nil, nil); err != nil && !isNotFound(err) {
		problem(d, "Cannot delete it", err)
	}
}

// importPair reads an ID like project/name.
func importPair(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse, second string) {
	project, name, ok := strings.Cut(q.ID, "/")
	if !ok || project == "" || name == "" {
		r.Diagnostics.AddError("The ID is not complete", "Use project/"+second+", for example default/web.")
		return
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("project"), project)...)
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root(second), name)...)
}
