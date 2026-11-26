# Managed jobs / CLI installation contract

`core.ManagementJob` embeds `core.Operation` (flat JSON), `Logs string json:"logs"`; private fields `Request json.RawMessage`, `Owner string`, `Epoch int64`, `LeaseUntil time.Time`, `CancelRequested bool` all JSON `-`.

`Manager.DataRoot() (string,error)`; `Manager.CreateManagementJob(ctx context.Context,p core.Principal,kind,target string,request json.RawMessage,key string) (core.ManagementJob,bool,error)`.
`type ManagementHandler func(context.Context,core.ManagementJob,func(string)) (map[string]any,error)`.
`NewManagementWorker(m *Manager) *ManagementWorker`; `Handle(kind string,handler ManagementHandler)`; `Start(context.Context)`; `Close(context.Context) error`; `Once(context.Context) (bool,error)` for deterministic testing.
Register handlers before Start. The CLI installer is automatically registered by NewManagementWorker. Skill/auth handlers call Handle themselves.

HTTP register: `a.registerManagement(h)` (root wires). GET `/admin/v1/tenants/:tenant_id/management-jobs` returns `{items:[],has_more:false,next_cursor?:string}`; GET `.../:job_id` returns flattened job; POST `.../:job_id/cancellations` requires Idempotency-Key, returns 202 job and Location.
POST `/admin/v1/tenants/:tenant_id/cli-installations` requires Idempotency-Key; body `{id,environment_id,kind:"npm"|"pip"|"command",package?,version?,install_command?:string[],executable,expected_version?:number}`; returns 202 job and Location `/admin/v1/tenants/{tenant}/management-jobs/{id}`. For updates expected_version is mandatory. executable is relative within installation version directory. `install_command` is argv, no implicit shell.
Success result `{installation_id,binding_id,environment_id,kind,package,version,actual_version,executable}`. Status values queued/running/canceling/canceled/succeeded/failed/needs_attention. Logs limited 64 KiB; execution deadline 10 minutes; lost execution lease becomes needs_attention and is never replayed.

Version discovery is a bounded (5s), best-effort `--version` probe. Missing/unsupported version flag records `actual_version:""` and a warning; publication always requires an existing regular executable whose resolved path stays inside the managed version directory. No CLI business commands run. Docker installer containers use bridge networking when the Agent environment has network none, allowing package retrieval, and mount only the fresh installation directory writable; Agent runtime mounts remain read-only. The installed version root is traversable by the runtime user.
