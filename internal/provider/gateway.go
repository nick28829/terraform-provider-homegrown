package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gatewayModel struct {
	Server types.String `tfsdk:"server"`
}

type gateway struct{ base }

func (*gateway) Metadata(_ context.Context, _ resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = "homegrown_gateway"
}

func (*gateway) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema = schema.Schema{
		MarkdownDescription: "Lets a server accept traffic from the internet on ports 80 and 443. Certificates come from Let's Encrypt. By using a gateway you accept its [terms](https://letsencrypt.org/repository/). " +
			"This needs an operator's session, a machine token is not enough.",
		Attributes: map[string]schema.Attribute{"server": fixed("Name of the server.")},
	}
}

func (g *gateway) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m gatewayModel
	if r.Diagnostics.Append(q.Plan.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	if err := g.client.call(ctx, http.MethodPut, route("gateways", m.Server.ValueString()), nil, nil); err != nil {
		problem(&r.Diagnostics, "Cannot turn the gateway on", err)
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, m)...)
}

// Update is never called, because every change replaces the resource.
func (*gateway) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (g *gateway) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m gatewayModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	var st struct {
		Nodes []struct {
			Name    string
			Gateway bool
		}
	}
	if err := g.client.call(ctx, http.MethodGet, route("status"), nil, &st); err != nil {
		problem(&r.Diagnostics, "Cannot read the gateway", err)
		return
	}
	for _, n := range st.Nodes {
		if n.Name == m.Server.ValueString() && n.Gateway {
			return
		}
	}
	r.State.RemoveResource(ctx)
}

func (g *gateway) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m gatewayModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); !r.Diagnostics.HasError() {
		g.remove(ctx, &r.Diagnostics, route("gateways", m.Server.ValueString()))
	}
}

func (*gateway) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("server"), q, r)
}
