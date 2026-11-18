#!/usr/bin/env python3
"""Build and start the pinned native development network without resetting data."""
import pathlib,subprocess,sys
root=pathlib.Path(__file__).resolve().parent
if not (root/'runtime/bin/peer').exists():subprocess.run([sys.executable,str(root/'install.py')],check=True)
for name in ['cryptocare-chaincode','cryptocare-server']:
 subprocess.run(['go','build','-o',str(root.parent/'demo/bin'/name),'./cmd/'+name],cwd=root.parent/'demo',check=True)
subprocess.run([sys.executable,str(root/'manage.py'),'up'],check=True)
subprocess.run([sys.executable,str(root/'manage.py'),'deploy'],check=True)
