"""Initialize/start a persistent local PostgreSQL fallback, without printing credentials."""
from pathlib import Path
from urllib.parse import urlsplit, urlunsplit
import os, shutil, subprocess, tempfile
ROOT=Path(__file__).resolve().parents[1]
settings={}
for line in (ROOT/'.env').read_text().splitlines():
 if '=' in line and not line.lstrip().startswith('#'):
  k,v=line.split('=',1);settings[k.strip()]=v.strip().strip('\"\'')
url=urlsplit(settings['DATABASE_URL']);port='5433';user=url.username or 'meeteam';password=url.password or settings.get('POSTGRES_PASSWORD','');database='meeteam'
initdb=shutil.which('initdb')
if not initdb:
 for path in ['/opt/homebrew/opt/postgresql@15/bin/initdb','/usr/lib/postgresql/15/bin/initdb']:
  if Path(path).exists():initdb=path;break
if not initdb:raise SystemExit('Install PostgreSQL 15 and add its bin directory to PATH')
bindir=Path(initdb).parent;data=ROOT/'data/postgres';data.parent.mkdir(exist_ok=True)
if not (data/'PG_VERSION').exists():
 fd,pwpath=tempfile.mkstemp(prefix='meeteam-pg-password-');os.fchmod(fd,0o600)
 with os.fdopen(fd,'w') as f:f.write(password)
 try:subprocess.run([initdb,'-D',str(data),'-U',user,'--auth=scram-sha-256','--pwfile',pwpath],check=True,stdout=subprocess.DEVNULL)
 finally:Path(pwpath).unlink(missing_ok=True)
status=subprocess.run([str(bindir/'pg_ctl'),'-D',str(data),'status'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
if status.returncode:
 subprocess.run([str(bindir/'pg_ctl'),'-D',str(data),'-l',str(ROOT/'data/postgres.log'),'-o',f'-p {port} -h 127.0.0.1 -k /tmp','start'],check=True,stdout=subprocess.DEVNULL)
env=dict(os.environ,PGPASSWORD=password)
probe=subprocess.run([str(bindir/'psql'),'-h','127.0.0.1','-p',port,'-U',user,'-d','postgres','-tAc',"SELECT 1 FROM pg_database WHERE datname='meeteam'"],env=env,capture_output=True,text=True,check=True)
if probe.stdout.strip()!='1':subprocess.run([str(bindir/'createdb'),'-h','127.0.0.1','-p',port,'-U',user,database],env=env,check=True)
netloc=f'{url.username}:{url.password}@127.0.0.1:{port}'
newurl=urlunsplit(('postgres',netloc,'/'+database,'sslmode=disable',''))
p=ROOT/'.env';lines=p.read_text().splitlines();p.write_text('\n'.join('DATABASE_URL='+newurl if line.startswith('DATABASE_URL=') else line for line in lines)+'\n');p.chmod(0o600)
print('Persistent local PostgreSQL ready on 127.0.0.1:5433; .env updated. Credentials were not printed.')
