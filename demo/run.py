#!/usr/bin/env python3
"""Build and run the loopback-only CryptoCare prototype."""
import argparse, os, pathlib, shutil, subprocess, sys, tempfile, shlex
root=pathlib.Path(__file__).resolve().parent
p=argparse.ArgumentParser()
source=p.add_mutually_exclusive_group()
source.add_argument('--presentation',action='store_true',help='Start or resume 12 fictional students and 4 counsellors in data/presentation/db.json')
source.add_argument('--fresh',action='store_true',help='Use a new empty temporary database; keep older files')
source.add_argument('--db',type=pathlib.Path,help='Resume an existing database and its adjacent .keys.json file')
p.add_argument('--migrate-to-fabric',action='store_true',help='Explicitly checkpoint an existing validated local database into Fabric; retain all ciphertext and keys')
p.add_argument('--port',type=int,default=8080)
a=p.parse_args()
if a.presentation and not shutil.which('node'): p.error('Node.js 22+ is required to prepare presentation records')
if a.presentation:
    presentation_db=root/'data/presentation/db.json'
    if pathlib.Path(str(presentation_db)+'.prepared.json').exists() and (not presentation_db.is_file() or not pathlib.Path(str(presentation_db)+'.keys.json').is_file()):
        p.error('Presentation marker exists but database or matching vault is missing. Restore the paired files before continuing.')
import socket
try:
    with socket.socket() as probe:
        probe.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
        probe.bind(('127.0.0.1',a.port))
except OSError: p.error(f'Port {a.port} is already in use. Stop the other server first, or open http://localhost:{a.port}.')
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
db=str(data/'presentation/db.json') if a.presentation else str(a.db) if a.db else str(pathlib.Path(tempfile.mkdtemp(prefix='cryptocare-demo-'))/'db.json') if a.fresh else str(data/'synthetic-demo.json')
env={**os.environ,'CRYPTOCARE_PRESENTATION':'1' if a.presentation else '0','CRYPTOCARE_ADDR':f'127.0.0.1:{a.port}','CRYPTOCARE_DB':db,'CRYPTOCARE_WEB':str(root/'web'),'CRYPTOCARE_FABRIC_CONFIG':str(network/'.state/client.json'),'CRYPTOCARE_FABRIC_IMPORT':'1' if a.migrate_to_fabric else '0'}
url=f'http://localhost:{a.port}'
# OSC 8 is an explicit hyperlink in compatible terminals; redirected logs stay plain.
link=f'\033]8;;{url}\033\\{url}\033]8;;\033\\' if sys.stdout.isatty() and os.environ.get('TERM')!='dumb' else url
print(f'Open {link} and sign in with a synthetic account. Synthetic data only.',flush=True)
print(f'Database: {db}',flush=True)
print('To resume this data: '+(f'python3 run.py --presentation --port {a.port}' if a.presentation else f'python3 run.py --db {shlex.quote(db)} --port {a.port}'),flush=True)
print('Accounts: see DEMO-CREDENTIALS.md. Log out before changing accounts. Separate browsers work.',flush=True)
if a.presentation:
    pathlib.Path(db).parent.mkdir(parents=True,exist_ok=True)
    marker=pathlib.Path(db+'.prepared.json')
    child=subprocess.Popen([str(exe)],cwd=root,env=env)
    try:
        if not marker.exists():
            subprocess.run(['node',str(root/'scripts/presentation.mjs'),url,str(marker)],cwd=root,check=True)
        print('Presentation ready: 12 students, 4 counsellors. See PRESENTATION.md for accounts and walkthrough.',flush=True)
        child.wait()
        if child.returncode: sys.exit(child.returncode)
    except KeyboardInterrupt: pass
    finally:
        if child.poll() is None: child.terminate(); child.wait()
else:
    try:subprocess.run([str(exe)],cwd=root,env=env,check=True)
    except KeyboardInterrupt:pass
