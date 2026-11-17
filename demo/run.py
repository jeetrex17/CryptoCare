#!/usr/bin/env python3
"""Build and run the loopback-only CryptoCare prototype."""
import argparse, os, pathlib, shutil, subprocess, sys, tempfile
root=pathlib.Path(__file__).resolve().parent
p=argparse.ArgumentParser();p.add_argument('--fresh',action='store_true',help='Use a fresh temporary synthetic database without deleting an old presentation');p.add_argument('--port',type=int,default=8080);a=p.parse_args()
if not shutil.which('go'):sys.exit('Go 1.26.6+ is needed to build this source release. Install Go, then run python3 run.py again.')
(root/'bin').mkdir(exist_ok=True)
exe=root/'bin'/('cryptocare-server.exe' if os.name=='nt' else 'cryptocare-server')
subprocess.run(['go','build','-o',str(exe),'./cmd/cryptocare-server'],cwd=root,check=True)
data=root/'data';data.mkdir(exist_ok=True)
db=str(pathlib.Path(tempfile.mkdtemp(prefix='cryptocare-demo-'))/'db.json') if a.fresh else str(data/'synthetic-demo.json')
env={**os.environ,'CRYPTOCARE_ADDR':f'127.0.0.1:{a.port}','CRYPTOCARE_DB':db,'CRYPTOCARE_WEB':str(root/'web')}
url=f'http://localhost:{a.port}'
# OSC 8 is an explicit hyperlink in compatible terminals; redirected logs stay plain.
link=f'\033]8;;{url}\033\\{url}\033]8;;\033\\' if sys.stdout.isatty() and os.environ.get('TERM')!='dumb' else url
print(f'Open {link} and sign in with a synthetic account. Synthetic data only.',flush=True)
print('Accounts: see DEMO-CREDENTIALS.md. Log out before changing accounts. Separate browsers work.',flush=True)
try:subprocess.run([str(exe)],cwd=root,env=env,check=True)
except KeyboardInterrupt:pass
