package environment

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"path/filepath"
	"strings"
)

// Probing in the selected image keeps image-installed executables and permissions
// distinct from the host. No account, deployment environment or profile is mounted.
func probeDockerCLIs(ctx context.Context, x core.ExecutionConfig, targets []core.CLICommand, o Options, scan bool) ([]core.CLIToolStatus, error) {
	return probeDockerCLIState(ctx, x, targets, o, scan, false)
}
func probeDockerCLIState(ctx context.Context, x core.ExecutionConfig, targets []core.CLICommand, o Options, scan, identityOnly bool) ([]core.CLIToolStatus, error) {
	payload, e := dockerProbeTargets(x, targets, scan, identityOnly)
	if e != nil {
		return nil, e
	}
	env := []string{"PATH=" + strings.TrimRight(x.CLIRoot, "/") + "/bin:/usr/local/bin:/usr/bin:/bin", "HOME=/tmp/cli-probe", "LANG=C.UTF-8", "PYTHONNOUSERSITE=1"}
	output, e := runConfiguredDocker(ctx, "", "/tmp", x, o, []string{"python3", "-c", cliProbePython, payload}, env, nil, true)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, core.Invalid("CLI_PROBE_FAILED", "cannot inspect software in the selected container image")
	}
	var items []core.CLIToolStatus
	if len(output) > 256<<10 || json.Unmarshal([]byte(output), &items) != nil || len(items) > 256 {
		return nil, core.Invalid("CLI_PROBE_FAILED", "container returned an invalid CLI inventory")
	}
	for i := range items {
		if items[i].Version != "" {
			items[i].Version = cliversion.Parse("version " + items[i].Version)
		}
	}
	return items, nil
}
func cliProbeMounts(x core.ExecutionConfig, o Options) ([]map[string]any, error) {
	mounts := []map[string]any{}
	if len(x.CLIMounts) > 0 && o.TenantID == "" {
		return nil, core.Invalid("CLI_PROBE_FAILED", "CLI mount owner is unavailable")
	}
	for id, relative := range x.CLIMounts {
		if !safeRelative(relative) || !cliNameValid(id) {
			return nil, core.Invalid("CLI_PATH_ESCAPE", "invalid managed CLI mount")
		}
		base := filepath.Join(o.DataRoot, "cli", scoped(o.TenantID))
		canonical, err := filepath.EvalSymlinks(base)
		if err != nil {
			return nil, core.Invalid("CLI_PATH_ESCAPE", "managed software root is unavailable")
		}
		base = canonical
		source := filepath.Join(base, relative)
		resolved, e := filepath.EvalSymlinks(source)
		if e != nil || !insideCLI(base, resolved) {
			return nil, core.Invalid("CLI_PATH_ESCAPE", "managed software mount leaves tenant software root")
		}
		mounts = append(mounts, map[string]any{"Type": "bind", "Source": resolved, "Target": "/cli/" + id, "ReadOnly": true})
	}
	return mounts, nil
}

const cliProbePython = `import os,sys,json,stat,time,tempfile,subprocess,signal,hashlib,re,datetime,concurrent.futures,threading,shutil
spec=json.loads(sys.argv[1]);root=spec['root'];targets=spec['targets'] or [];root_real=os.path.realpath(root) if root else ''
def contained(root,p):
 try:return os.path.commonpath([root,p])==root and p!=root
 except ValueError:return False
if root and spec.get('scan'):
 b=os.path.join(root,'bin')
 if os.path.exists(b):
  if not contained(root_real,os.path.realpath(b)):raise RuntimeError('CLI_PATH_ESCAPE')
  names=os.listdir(b)
  if len(names)>128:raise RuntimeError('CLI_INVENTORY_LIMIT')
  known={c['command'][0] for c in targets if c.get('command')};known_names={c.get('name') or c['id'] for c in targets}
  for n in sorted(names):
   p=os.path.join(b,n)
   if re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,95}',n) and not os.path.isdir(p) and p not in known and n not in known_names:targets.append({'id':n,'name':n,'command':[p],'from_root':True})
def probe(c):
 r={'id':c['id'],'name':c.get('name') or c['id'],'command':c.get('command',[]),'from_root':c.get('from_root',False),'status':'unchecked','checked_at':datetime.datetime.now(datetime.timezone.utc).isoformat()}
 def fail(status,code):r.update(status=status,error_code=code);return r
 if c.get('dependency_error'):return fail('unavailable',c['dependency_error'])
 if not r['command']:return fail('invalid_path','CLI_INVALID_EXECUTABLE')
 executable=r['command'][0]
 if not os.path.isabs(executable):
  if '/' in executable or '\\' in executable:return fail('invalid_path','CLI_INVALID_EXECUTABLE')
  executable=shutil.which(executable,path=os.environ['PATH'])
  if not executable:return fail('not_installed','CLI_DEPENDENCY_MISSING')
 p=os.path.realpath(executable)
 if c.get('from_root') and not contained(root_real,p):return fail('invalid_path','CLI_PATH_ESCAPE')
 try:s=os.stat(p)
 except OSError:return fail('not_installed','CLI_DEPENDENCY_MISSING')
 if not stat.S_ISREG(s.st_mode) or not os.access(p,os.X_OK):return fail('not_executable','CLI_NOT_EXECUTABLE')
 identity=lambda s:hashlib.sha256((p+'\0'+str(s.st_size)+'\0'+str(s.st_mtime_ns)+'\0'+str(s.st_mode&0o777)+'\0'+str(s.st_dev)+':'+str(s.st_ino)+':'+str(s.st_ctime_ns//1000000000)+':'+str(s.st_ctime_ns%1000000000)).encode()).hexdigest()
 fingerprint=identity(s);r.update(resolved_path=p,fingerprint=fingerprint,status='available')
 if c.get('fingerprint') and c['fingerprint']!=fingerprint:return fail('changed','CLI_SOFTWARE_CHANGED')
 if spec.get('identity_only'):return r
 with tempfile.TemporaryDirectory(prefix='cli-probe-') as home:
  env={'PATH':os.environ['PATH'],'HOME':home,'XDG_CONFIG_HOME':home,'XDG_CACHE_HOME':home,'LANG':'C.UTF-8','PYTHONNOUSERSITE':'1','NPM_CONFIG_USERCONFIG':'/dev/null','PIP_CONFIG_FILE':'/dev/null'}
  try:
   proc=subprocess.Popen([p]+r['command'][1:]+(c.get('version_args') or ['--version']),cwd=home,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True)
   parts=[];remaining=[4096]
   def drain():
    while True:
     chunk=proc.stdout.read(4096)
     if not chunk:break
     if remaining[0]:parts.append(chunk[:remaining[0]]);remaining[0]=max(0,remaining[0]-len(chunk))
   reader=threading.Thread(target=drain,daemon=True);reader.start()
   try:
    try:code=proc.wait(timeout=5)
    except subprocess.TimeoutExpired:return fail('check_failed','CLI_PROBE_FAILED')
   finally:
    try:os.killpg(proc.pid,signal.SIGKILL)
    except ProcessLookupError:pass
    proc.wait();reader.join(timeout=1);proc.stdout.close()
   if code:
    if code>0 and code<126:r['status']='version_unknown';return r
    return fail('check_failed','CLI_PROBE_FAILED')
   text=b''.join(parts).decode('utf-8','replace')
  except OSError:return fail('check_failed','CLI_PROBE_FAILED')
 try:after=os.stat(p)
 except OSError:return fail('changed','CLI_SOFTWARE_CHANGED')
 if identity(after)!=fingerprint:return fail('changed','CLI_SOFTWARE_CHANGED')
 match=re.search(r'(?:^|[^0-9A-Za-z])v?([0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)',text)
 if match:r['software_version']=match.group(1)
 else:r['status']='version_unknown'
 return r
with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:print(json.dumps(list(pool.map(probe,targets))))
`
