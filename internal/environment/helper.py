# Embedded in the container entrypoint. Never executed on the Go host.
import os, sys, json, stat, hashlib, subprocess, signal, resource, shutil

MAX_FILE=20*1024*1024
VISIBLE=16384
resource.setrlimit(resource.RLIMIT_FSIZE,(MAX_FILE,MAX_FILE))
root=os.open('/workspace',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
try: input_root=os.open('/inputs',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
except FileNotFoundError: input_root=None

def parent(path,create=False):
    if not isinstance(path,str) or not path or path.startswith('/') or '\x00' in path:
        raise ValueError('path must be relative to workspace')
    parts=path.split('/')
    if any(p in ('','..','.') for p in parts): raise ValueError('invalid path component')
    source_root=root
    if parts[0]=='inputs':
        if create: raise ValueError('input files are read-only')
        if input_root is None or len(parts)<2: raise ValueError('input file is unavailable')
        source_root=input_root;parts=parts[1:]
    fd=os.dup(source_root)
    try:
        for name in parts[:-1]:
            if create:
                try: os.mkdir(name,0o750,dir_fd=fd)
                except FileExistsError: pass
            new=os.open(name,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd)
            os.close(fd);fd=new
        return fd,parts[-1]
    except: os.close(fd);raise

def read(path):
    fd,name=parent(path)
    try:
        f=os.open(name,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=fd)
        try:
            if not stat.S_ISREG(os.fstat(f).st_mode): raise ValueError('regular file required')
            if os.fstat(f).st_size>MAX_FILE: raise ValueError('file exceeds 20 MiB')
            with os.fdopen(f,'rb',closefd=False) as stream: return stream.read(MAX_FILE+1)
        finally: os.close(f)
    finally: os.close(fd)

def write(path,data,expected=None):
    fd,name=parent(path,True)
    temp='.cclow-'+os.urandom(12).hex()
    try:
        try:
            st=os.stat(name,dir_fd=fd,follow_symlinks=False)
            if not stat.S_ISREG(st.st_mode): raise ValueError('regular file required')
        except FileNotFoundError:
            if expected is not None: raise ValueError('expected file is missing')
        if expected is not None and hashlib.sha256(read(path)).hexdigest()!=expected: raise ValueError('file content changed')
        if len(data)>MAX_FILE: raise ValueError('file exceeds 20 MiB')
        f=os.open(temp,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o640,dir_fd=fd)
        with os.fdopen(f,'wb') as stream: stream.write(data);stream.flush();os.fsync(stream.fileno())
        os.rename(temp,name,src_dir_fd=fd,dst_dir_fd=fd)
    finally:
        try: os.unlink(temp,dir_fd=fd)
        except FileNotFoundError: pass
        os.close(fd)

def result(): return dict(stdout='',stderr='',exit_code=0,timed_out=False,canceled=False,truncated=False,total_bytes=0)

r=result()
try:
    request=json.loads(sys.argv[1]);name=request['name'];a=request['arguments'];timeout=request['timeout_seconds']
    if name in ('shell','process_exec'):
        cwd=a.get('cwd','.')
        if cwd=='.': cwd_fd=os.dup(root)
        else:
            fd,base=parent(cwd)
            try: cwd_fd=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd)
            finally: os.close(fd)
        try:
            with open('/out/stdout','wb') as out, open('/out/stderr','wb') as err:
                command=['/bin/sh','-c',a['command']] if name=='shell' else a['command']
                p=subprocess.Popen(command,cwd='/proc/self/fd/'+str(cwd_fd),pass_fds=(cwd_fd,),stdin=subprocess.PIPE if name=='process_exec' else subprocess.DEVNULL,stdout=out,stderr=err,start_new_session=True)
                try:
                    if name=='process_exec':
                        p.communicate((json.dumps(a['input'])+'\n').encode('utf-8'),timeout=timeout);r['exit_code']=p.returncode
                    else:r['exit_code']=p.wait(timeout=timeout)
                except subprocess.TimeoutExpired:
                    r['timed_out']=True
                    os.killpg(p.pid,signal.SIGTERM)
                    try: p.wait(timeout=1)
                    except subprocess.TimeoutExpired: os.killpg(p.pid,signal.SIGKILL);p.wait()
                    r['exit_code']=124
            for field in ('stdout','stderr'):
                path='/out/'+field;size=os.stat(path).st_size;r['total_bytes']+=size
                with open(path,'rb') as stream:r[field]=stream.read(VISIBLE).decode('utf-8','replace')
                r['truncated']=r['truncated'] or size>VISIBLE
            if name=='process_exec' and r['exit_code']==0:
                size=os.stat('/out/stdout').st_size
                if size>65536:r['error']={'code':'PROCESS_OUTPUT_TOO_LARGE','message':'process completed; JSON output exceeds 64 KiB; it was not retried','status':400,'retryable':False}
                else:
                    try:
                        with open('/out/stdout','rb') as stream:r['data']=json.loads(stream.read().decode('utf-8'))
                    except Exception:r['error']={'code':'PROCESS_OUTPUT_INVALID','message':'process completed; stdout is not valid JSON; it was not retried','status':400,'retryable':False}
        finally:os.close(cwd_fd)
    elif name=='read_file':
        data=read(a['path']);
        if len(data)>VISIBLE:
            with open('/out/content','xb') as out:out.write(data)
        r['total_bytes']=len(data);r['stdout']=data[:VISIBLE].decode('utf-8','replace');r['truncated']=len(data)>VISIBLE
        r['data']={'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data),'shown_bytes':min(VISIBLE,len(data))}
    elif name=='write_file':
        data=a['content'].encode();write(a['path'],data,a.get('expected_sha256'));r['data']={'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data)}
    elif name=='edit_file':
        original=read(a['path']);old=a['old_text'].encode();new=a['new_text'].encode()
        if not old or original.count(old)!=1:raise ValueError('old_text must match exactly once')
        data=original.replace(old,new,1);write(a['path'],data,hashlib.sha256(original).hexdigest());r['data']={'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data)}
    elif name=='publish_artifact':
        data=read(a['path'])
        with open('/out/artifact','xb') as out:out.write(data);out.flush();os.fsync(out.fileno())
        r['data']={'filename':a.get('filename') or os.path.basename(a['path']),'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data)}
    else:raise ValueError('unknown tool')
except Exception as e:
    r['exit_code']=1;r['stderr']=str(e)[:4096]
print(json.dumps(r,ensure_ascii=False))
