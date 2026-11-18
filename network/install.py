#!/usr/bin/env python3
"""Install pinned official Fabric binaries locally, verifying the release digest."""
import hashlib,pathlib,platform,subprocess,tarfile,json
ROOT=pathlib.Path(__file__).resolve().parent/'runtime'
VERSION='2.5.16'
NAME=f'hyperledger-fabric-linux-amd64-{VERSION}.tar.gz'
DIGEST='18c91e7f2f11b601e6622cc70454d568af897707ee9adf111e9fa91a233881bf'
URL=f'https://github.com/hyperledger/fabric/releases/download/v{VERSION}/{NAME}'
if platform.system()!='Linux' or platform.machine() not in ('x86_64','amd64'):raise SystemExit('This development setup currently supports Linux amd64.')
ROOT.mkdir(parents=True,exist_ok=True)
archive=ROOT/NAME
if not archive.exists() or hashlib.sha256(archive.read_bytes()).hexdigest()!=DIGEST:
 subprocess.run(['curl','--fail','--location','--retry','3','--continue-at','-','--output',str(archive),URL],check=True)
if hashlib.sha256(archive.read_bytes()).hexdigest()!=DIGEST:raise SystemExit('Official Fabric release digest mismatch; refusing extraction.')
with tarfile.open(archive) as tar:tar.extractall(ROOT,filter='data')
(ROOT/'release.json').write_text(json.dumps({'version':VERSION,'asset':URL,'digest':'sha256:'+DIGEST},indent=2))
print(f'Verified official Fabric {VERSION} binaries installed in {ROOT}')
