package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const aboutRevision = "Change this, for example by counting up, to send the value again. OpenTofu does not store the value and cannot see that it changed."

type secretModel struct {
	Project  types.String `tfsdk:"project"`
	Name     types.String `tfsdk:"name"`
	Value    types.String `tfsdk:"value"`
	Revision types.String `tfsdk:"revision"`
}

func (m secretModel) path() string {
	return route("projects", m.Project.ValueString(), "secrets", m.Name.ValueString())
}

type secret struct{ base }

func (*secret) Metadata(_ context.Context, _ resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = "homegrown_secret"
}

func (*secret) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema = schema.Schema{
		MarkdownDescription: "A password or key for apps. The garden stores it encrypted, and it never becomes a part of OpenTofu's state.",
		Attributes: map[string]schema.Attribute{
			"project":  projectAttribute(),
			"name":     fixed("Name of the secret."),
			"value":    schema.StringAttribute{Required: true, WriteOnly: true, Sensitive: true, MarkdownDescription: "The value. It is only sent to the garden."},
			"revision": text(aboutRevision),
		},
	}
}

// save takes the value from the configuration, because plans do not have it.
func (s *secret) save(ctx context.Context, d *diag.Diagnostics, m, config secretModel) {
	problem(d, "Cannot store the secret", s.client.call(ctx, http.MethodPut, m.path(), config.Value.ValueString(), nil))
}

func (s *secret) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m, config secretModel
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	r.Diagnostics.Append(q.Config.Get(ctx, &config)...)
	if r.Diagnostics.HasError() {
		return
	}
	if s.save(ctx, &r.Diagnostics, m, config); !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, m)...)
	}
}

func (s *secret) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var m, config secretModel
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	r.Diagnostics.Append(q.Config.Get(ctx, &config)...)
	if r.Diagnostics.HasError() {
		return
	}
	if s.save(ctx, &r.Diagnostics, m, config); !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, m)...)
	}
}

func (s *secret) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m secretModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	v, err := find(ctx, s.client, route("projects", m.Project.ValueString(), "secrets"), func(v struct{ Name string }) bool { return v.Name == m.Name.ValueString() })
	if err != nil {
		problem(&r.Diagnostics, "Cannot read the secret", err)
	} else if v == nil {
		r.State.RemoveResource(ctx)
	}
}

func (s *secret) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m secretModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); !r.Diagnostics.HasError() {
		s.remove(ctx, &r.Diagnostics, m.path())
	}
}

func (*secret) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	importPair(ctx, q, r, "name")
}
