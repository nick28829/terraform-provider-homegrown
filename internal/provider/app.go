package provider

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These are the parts of the API that the provider needs.
type apiApp struct {
	Project, Name string
	Replicas      int64
	Domains       []string
	Schedule      string
	Spec          apiSpec
}

type apiSpec struct {
	Image    string
	Command  []string
	Env      map[string]string
	Secrets  map[string]apiRef
	Port     int64
	Health   string
	MemoryMB int64
	CPU      int64
	Volumes  map[string]string
	Timeout  int64
}

type apiRef struct{ Name string }

type apiAppStatus struct {
	apiApp
	State      struct{ Failed, Message string }
	Containers []struct {
		Current, Ready bool
		Message        string
	}
}

type appModel struct {
	Project  types.String `tfsdk:"project"`
	Name     types.String `tfsdk:"name"`
	Image    types.String `tfsdk:"image"`
	Command  types.List   `tfsdk:"command"`
	Replicas types.Int64  `tfsdk:"replicas"`
	Port     types.Int64  `tfsdk:"port"`
	Health   types.String `tfsdk:"health"`
	Memory   types.Int64  `tfsdk:"memory"`
	CPU      types.Int64  `tfsdk:"cpu"`
	Env      types.Map    `tfsdk:"env"`
	Secrets  types.Map    `tfsdk:"secrets"`
	Volumes  types.Map    `tfsdk:"volumes"`
	Domains  types.Set    `tfsdk:"domains"`
	Schedule types.String `tfsdk:"schedule"`
	Timeout  types.Int64  `tfsdk:"timeout"`
	Wait     types.Bool   `tfsdk:"wait"`
}

type app struct{ base }

func (*app) Metadata(_ context.Context, _ resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = "homegrown_app"
}

func (*app) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	texts := func(about string) schema.MapAttribute {
		return schema.MapAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: about}
	}
	number := func(about string) schema.Int64Attribute {
		return schema.Int64Attribute{Optional: true, MarkdownDescription: about}
	}
	r.Schema = schema.Schema{
		MarkdownDescription: "Containers of an image that the garden keeps running, or a task that runs on a schedule. A new version that does not work is undone by the garden.",
		Attributes: map[string]schema.Attribute{
			"project": projectAttribute(),
			"name":    fixed("Name of the app. Others in the project reach it at `NAME.internal`."),
			"image":   schema.StringAttribute{Required: true, MarkdownDescription: "For example `nginx:1.29` or `ghcr.io/acme/shop:1.4.2`. The garden finds out which content the tag has when something about the app changes."},
			"command": schema.ListAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Runs instead of the image's own command."},
			"replicas": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(1), MarkdownDescription: "How many containers run. The default is 1.",
			},
			"port":   number("Port that the app listens on."),
			"health": text("Path that answers when the app works, for example `/health`."),
			"memory": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(256), MarkdownDescription: "Memory for each container in MB. The default is 256.",
			},
			"cpu":      number("Limit for each container in thousandths of a core."),
			"env":      texts("Variables. Use `secrets` for passwords and keys."),
			"secrets":  texts("Variables with the value of a secret. The keys are the variables, and the values are the names of secrets."),
			"volumes":  texts("Data that stays when containers are replaced. The keys are names, and the values are paths in the container. A volume is on one server and has no backup yet. Deleting the app keeps it."),
			"domains":  schema.SetAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Where the internet reaches the app, with HTTPS."},
			"schedule": text("Makes it a task that ends by itself: `hourly`, `daily`, `weekly`, `manual`, or times in UTC like cron, for example `30 2 * * *`."),
			"timeout":  number("Minutes that a task may take. The default is 60."),
			"wait": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(true), MarkdownDescription: "Whether to wait until the containers work, for up to 5 minutes. The default is true.",
			},
		},
	}
}

func appPath(m appModel) string {
	return route("projects", m.Project.ValueString(), "apps", m.Name.ValueString())
}

func (a *app) save(ctx context.Context, d *diag.Diagnostics, m appModel) {
	v := apiApp{Replicas: m.Replicas.ValueInt64(), Schedule: m.Schedule.ValueString(), Spec: apiSpec{
		Image: m.Image.ValueString(), Port: m.Port.ValueInt64(), Health: m.Health.ValueString(), MemoryMB: m.Memory.ValueInt64(), CPU: m.CPU.ValueInt64(),
		Secrets: map[string]apiRef{}, Timeout: m.Timeout.ValueInt64(),
	}}
	secrets := map[string]string{}
	d.Append(m.Command.ElementsAs(ctx, &v.Spec.Command, false)...)
	d.Append(m.Env.ElementsAs(ctx, &v.Spec.Env, false)...)
	d.Append(m.Volumes.ElementsAs(ctx, &v.Spec.Volumes, false)...)
	d.Append(m.Secrets.ElementsAs(ctx, &secrets, false)...)
	d.Append(m.Domains.ElementsAs(ctx, &v.Domains, false)...)
	if d.HasError() {
		return
	}
	for k, name := range secrets {
		v.Spec.Secrets[k] = apiRef{name}
	}
	if v.Schedule != "" && v.Spec.Timeout == 0 {
		v.Spec.Timeout = defaultTimeout
	}
	problem(d, "Cannot start the app", a.client.call(ctx, http.MethodPut, appPath(m), v, nil))
}

const defaultTimeout = 60

// Variables for the tests.
var (
	waitFor   = 5 * time.Minute
	waitEvery = 2 * time.Second
	// settled is when an earlier failure can no longer be meant.
	settled = 10 * time.Second
)

// wait returns once all containers run with the new version.
func (a *app) wait(ctx context.Context, d *diag.Diagnostics, m appModel) {
	if !m.Wait.ValueBool() || m.Schedule.ValueString() != "" {
		return
	}
	last := "nothing is known about it"
	for start := time.Now(); time.Since(start) < waitFor; {
		v, err := a.get(ctx, m)
		switch {
		case err != nil:
			last = err.Error() // for example while a server restarts
		case v == nil:
			d.AddError("The app was deleted by someone else", m.Name.ValueString())
			return
		default:
			ready, old := int64(0), false
			last = v.State.Message
			for _, c := range v.Containers {
				if c.Current && c.Ready {
					ready++
				}
				old = old || !c.Current
				if last == "" && !c.Ready {
					last = c.Message
				}
			}
			if ready == m.Replicas.ValueInt64() && !old {
				return
			}
			if v.State.Failed != "" && time.Since(start) > settled {
				d.AddError("The app does not work", last)
				return
			}
		}
		select {
		case <-ctx.Done():
			d.AddError("Stopped waiting for the app", last)
			return
		case <-time.After(waitEvery):
		}
	}
	d.AddError("The app is not ready yet", fmt.Sprintf("After %v: %s", waitFor, last))
}

func (a *app) get(ctx context.Context, m appModel) (*apiAppStatus, error) {
	return find(ctx, a.client, route("apps"), func(v apiAppStatus) bool {
		return v.Project == m.Project.ValueString() && v.Name == m.Name.ValueString()
	})
}

func (a *app) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m appModel
	if r.Diagnostics.Append(q.Plan.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	// Someone may have created it by hand, and this would silently change it.
	if old, err := a.get(ctx, m); err != nil || old != nil {
		if err == nil {
			err = fmt.Errorf("%s exists already. Import it with the ID %s/%s", m.Name.ValueString(), m.Project.ValueString(), m.Name.ValueString())
		}
		problem(&r.Diagnostics, "Cannot create the app", err)
		return
	}
	if a.save(ctx, &r.Diagnostics, m); r.Diagnostics.HasError() {
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, m)...) // it exists, even if it does not work
	a.wait(ctx, &r.Diagnostics, m)
}

func (a *app) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var m appModel
	if r.Diagnostics.Append(q.Plan.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	if a.save(ctx, &r.Diagnostics, m); r.Diagnostics.HasError() {
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, m)...)
	a.wait(ctx, &r.Diagnostics, m)
}

// Empty values of the API stay what they were, null or empty, so that they do
// not look like a change.
func keepText(old types.String, v string) types.String {
	if v == "" && old.ValueString() == "" {
		return old
	}
	return types.StringValue(v)
}

func keepNumber(old types.Int64, v int64) types.Int64 {
	if v == 0 && old.ValueInt64() == 0 {
		return old
	}
	return types.Int64Value(v)
}

func keepMap(ctx context.Context, d *diag.Diagnostics, old types.Map, v map[string]string) types.Map {
	if len(v) == 0 && len(old.Elements()) == 0 {
		return old
	}
	m, e := types.MapValueFrom(ctx, types.StringType, v)
	d.Append(e...)
	return m
}

func (a *app) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m appModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); r.Diagnostics.HasError() {
		return
	}
	v, err := a.get(ctx, m)
	if err != nil {
		problem(&r.Diagnostics, "Cannot read the app", err)
		return
	}
	if v == nil {
		r.State.RemoveResource(ctx)
		return
	}
	s, d := v.Spec, &r.Diagnostics
	m.Image, m.Replicas, m.Memory = types.StringValue(s.Image), types.Int64Value(v.Replicas), types.Int64Value(s.MemoryMB)
	m.Port, m.CPU = keepNumber(m.Port, s.Port), keepNumber(m.CPU, s.CPU)
	if !m.Timeout.IsNull() || s.Timeout != defaultTimeout {
		m.Timeout = keepNumber(m.Timeout, s.Timeout)
	}
	m.Health, m.Schedule = keepText(m.Health, s.Health), keepText(m.Schedule, v.Schedule)
	secrets := map[string]string{}
	for k, ref := range s.Secrets {
		secrets[k] = ref.Name
	}
	m.Env, m.Secrets, m.Volumes = keepMap(ctx, d, m.Env, s.Env), keepMap(ctx, d, m.Secrets, secrets), keepMap(ctx, d, m.Volumes, s.Volumes)
	if len(s.Command) > 0 || len(m.Command.Elements()) > 0 {
		l, e := types.ListValueFrom(ctx, types.StringType, s.Command)
		d.Append(e...)
		m.Command = l
	}
	if len(v.Domains) > 0 || len(m.Domains.Elements()) > 0 {
		l, e := types.SetValueFrom(ctx, types.StringType, v.Domains)
		d.Append(e...)
		m.Domains = l
	}
	if m.Wait.IsNull() { // after an import
		m.Wait = types.BoolValue(true)
	}
	d.Append(r.State.Set(ctx, m)...)
}

func (a *app) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m appModel
	if r.Diagnostics.Append(q.State.Get(ctx, &m)...); !r.Diagnostics.HasError() {
		a.remove(ctx, &r.Diagnostics, appPath(m))
	}
}

func (*app) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	importPair(ctx, q, r, "name")
}
