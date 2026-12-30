package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type registryModel struct {
	Project  types.String `tfsdk:"project"`
	Host     types.String `tfsdk:"host"`
	User     types.String `tfsdk:"user"`
	Password types.String `tfsdk:"password"`
	Revision types.String `tfsdk:"revision"`
}

func (m registryModel) path() string {
	return route("projects", m.Project.ValueString(), "registries", m.Host.ValueString())
}

type apiRegistry struct{ Host, User, Password string }

type registry struct{ base }

func (*registry) Metadata(_ context.Context, _ resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = "homegrown_registry"
}

func (*registry) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema = schema.Schema{
		MarkdownDescription: "The login for private images of a registry.",
		Attributes: map[string]schema.Attribute{
			"project":  projectAttribute(),
			"host":     fixed("For example `ghcr.io`."),
			"user":     schema.StringAttribute{Required: true, MarkdownDescription: "Name to sign in with."},
			"password": schema.StringAttribute{Required: true, WriteOnly: true, Sensitive: true, MarkdownDescription: "Password or token. It is only sent to the garden."},
			"revision": text(aboutRevision),
		},
	}
}

func (s *registry) save(ctx context.Context, d *diag.Diagnostics, m, config registryModel) {
	v := apiRegistry{User: m.User.ValueString(), Password: config.Password.ValueString()}
	problem(d, "Cannot store the login", s.client.call(ctx, http.MethodPut, m.path(), v, nil))
}

func (s *registry) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m, config registryModel
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	r.Diagnostics.Append(q.Config.Get(ctx, &config)...)
	if r.Diagnostics.HasError() {
		return
	}
	if s.save(ctx, &r.Diagnostics, m, config); !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, m)...)
	}
}

func (s *registry) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var m, config registryModel
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	r.Diagnostics.Append(q.Config.Get(ctx, &config)...)
	if r.Diagnostics.HasError() {
		return
	}
	if s.save(ctx, &r.Diagnostics, m, config); !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, m)...)
	}
}

func (s *registry) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m registryModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	v, err := find(ctx, s.client, route("projects", m.Project.ValueString(), "registries"), func(v apiRegistry) bool { return v.Host == m.Host.ValueString() })
	if err != nil {
		problem(&r.Diagnostics, "Cannot read the login", err)
		return
	}
	if v == nil {
		r.State.RemoveResource(ctx)
		return
	}
	m.User = types.StringValue(v.User)
	r.Diagnostics.Append(r.State.Set(ctx, m)...)
}

func (s *registry) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m registryModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); !r.Diagnostics.HasError() {
		s.remove(ctx, &r.Diagnostics, m.path())
	}
}

func (*registry) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	importPair(ctx, q, r, "host")
}
