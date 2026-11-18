#!/usr/bin/env python3
"""Build and run the loopback-only CryptoCare prototype."""
import argparse, os, pathlib, shutil, subprocess, sys, tempfile, shlex
root=pathlib.Path(__file__).resolve().parent
p=argparse.ArgumentParser()
source=p.add_mutually_exclusive_group()
source.add_argument('--fresh',action='store_true',help='Use a new empty temporary database; keep older files')
source.add_argument('--db',type=pathlib.Path,help='Resume an existing database and its adjacent .keys.json file')
p.add_argument('--migrate-to-fabric',action='store_true',help='Explicitly checkpoint an existing validated local database into Fabric; retain all ciphertext and keys')
p.add_argument('--port',type=int,default=8080)
a=p.parse_args()
if a.db:
    a.db=a.db.expanduser().resolve()
    if not a.db.is_file() or not pathlib.Path(str(a.db)+'.keys.json').is_file():
        p.error('--db requires an existing database and matching adjacent .keys.json file')
if not shutil.which('go'):sys.exit('Go 1.26.6+ is needed to build this source release. Install Go, then run python3 run.py again.')
network=root.parent/'network'
if not (network/'runtime/bin/peer').exists():subprocess.run([sys.executable,str(network/'install.py')],check=True)
(root/'bin').mkdir(exist_ok=True)
subprocess.run(['go','build','-o',str(root/'bin/cryptocare-chaincode'),'./cmd/cryptocare-chaincode'],cwd=root,check=True)
subprocess.run([sys.executable,str(network/'manage.py'),'up'],check=True)
subprocess.run([sys.executable,str(network/'manage.py'),'deploy'],check=True)
exe=root/'bin'/('cryptocare-server.exe' if os.name=='nt' else 'cryptocare-server')
subprocess.run(['go','build','-o',str(exe),'./cmd/cryptocare-server'],cwd=root,check=True)
data=root/'data';data.mkdir(exist_ok=True)
db=str(a.db) if a.db else str(pathlib.Path(tempfile.mkdtemp(prefix='cryptocare-demo-'))/'db.json') if a.fresh else str(data/'synthetic-demo.json')
env={**os.environ,'CRYPTOCARE_ADDR':f'127.0.0.1:{a.port}','CRYPTOCARE_DB':db,'CRYPTOCARE_WEB':str(root/'web'),'CRYPTOCARE_FABRIC_CONFIG':str(network/'.state/client.json'),'CRYPTOCARE_FABRIC_IMPORT':'1' if a.migrate_to_fabric else '0'}
url=f'http://localhost:{a.port}'
# OSC 8 is an explicit hyperlink in compatible terminals; redirected logs stay plain.
link=f'\033]8;;{url}\033\\{url}\033]8;;\033\\' if sys.stdout.isatty() and os.environ.get('TERM')!='dumb' else url
print(f'Open {link} and sign in with a synthetic account. Synthetic data only.',flush=True)
print(f'Database: {db}',flush=True)
print(f'To resume this data: python3 run.py --db {shlex.quote(db)} --port {a.port}',flush=True)
print('Accounts: see DEMO-CREDENTIALS.md. Log out before changing accounts. Separate browsers work.',flush=True)
try:subprocess.run([str(exe)],cwd=root,env=env,check=True)
except KeyboardInterrupt:pass
