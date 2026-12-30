package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type projectModel struct {
	Name    types.String `tfsdk:"name"`
	Members types.Map    `tfsdk:"members"`
}

type apiProject struct {
	Name    string
	Members map[string]string
}

type project struct{ base }

func (*project) Metadata(_ context.Context, _ resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = "homegrown_project"
}

func (*project) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema = schema.Schema{
		MarkdownDescription: "Apps reach each other only within a project, and people get roles in it. This needs an operator's session, a machine token is not enough.",
		Attributes: map[string]schema.Attribute{
			"name": fixed("Name of the project."),
			"members": schema.MapAttribute{
				Optional: true, ElementType: types.StringType,
				MarkdownDescription: "Roles by name of the user: `viewer`, `developer` or `admin`. Others are removed from the project. The users must exist.",
			},
		},
	}
}

func (p *project) get(ctx context.Context, name string) (*apiProject, error) {
	return find(ctx, p.client, route("projects"), func(v apiProject) bool { return v.Name == name })
}

// setMembers changes only what differs.
func (p *project) setMembers(ctx context.Context, d *diag.Diagnostics, m projectModel) {
	want := map[string]string{}
	if d.Append(m.Members.ElementsAs(ctx, &want, false)...); d.HasError() {
		return
	}
	name := m.Name.ValueString()
	v, err := p.get(ctx, name)
	if err != nil || v == nil {
		if err == nil {
			err = failure{http.StatusNotFound, "the project does not exist any more"}
		}
		problem(d, "Cannot read the project", err)
		return
	}
	for user, role := range want {
		if v.Members[user] != role {
			problem(d, "Cannot add "+user, p.client.call(ctx, http.MethodPut, route("projects", name, "members", user), role, nil))
		}
	}
	for user := range v.Members {
		if want[user] == "" {
			p.remove(ctx, d, route("projects", name, "members", user))
		}
	}
}

func (p *project) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m projectModel
	if r.Diagnostics.Append(q.Plan.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	if err := p.client.call(ctx, http.MethodPost, route("projects", m.Name.ValueString()), nil, nil); err != nil {
		problem(&r.Diagnostics, "Cannot create the project", err)
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, m)...)
	p.setMembers(ctx, &r.Diagnostics, m)
}

func (p *project) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var m projectModel
	if r.Diagnostics.Append(q.Plan.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	if p.setMembers(ctx, &r.Diagnostics, m); !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, m)...)
	}
}

func (p *project) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m projectModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	v, err := p.get(ctx, m.Name.ValueString())
	if err != nil {
		problem(&r.Diagnostics, "Cannot read the project", err)
		return
	}
	if v == nil {
		r.State.RemoveResource(ctx)
		return
	}
	m.Members = keepMap(ctx, &r.Diagnostics, m.Members, v.Members)
	r.Diagnostics.Append(r.State.Set(ctx, m)...)
}

func (p *project) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m projectModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); !r.Diagnostics.HasError() {
		p.remove(ctx, &r.Diagnostics, route("projects", m.Name.ValueString()))
	}
}

func (*project) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), q, r)
}
