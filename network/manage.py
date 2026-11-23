#!/usr/bin/env python3
"""Loopback-only native Fabric development network; no Docker or root required.
State is retained across down/up. This is not a production deployment.
"""
import fcntl,argparse,hashlib,json,os,pathlib,signal,socket,subprocess,sys,tarfile,time,urllib.request
ROOT=pathlib.Path(__file__).resolve().parent
RUNTIME=ROOT/'runtime'; STATE=ROOT/'.state'; BIN=RUNTIME/'bin'
ORGS=[('care','CareMSP',7051,9991,17),('administration','AdministrationMSP',8051,9992,1),('oversight','OversightMSP',9051,9993,1)]
CHANNEL='cryptocare'; NAME='cryptocare'

def run(args,env=None,quiet=False):
 result=subprocess.run([str(x) for x in args],env={**os.environ,**(env or {})},text=True,capture_output=True,timeout=90)
 if result.returncode or 'Status: 400' in result.stdout or 'Status: 500' in result.stdout:
  raise RuntimeError('Command failed: '+str(args[0])+' '+str(args[1])+'\n'+result.stdout[-2000:]+result.stderr[-3000:])
 if not quiet: print(result.stdout.strip())
 return result.stdout

def crypto(org): return STATE/'organizations/peerOrganizations'/f'{org}.cryptocare.local'
def peerpath(org): return crypto(org)/'peers'/f'peer0.{org}.cryptocare.local'
def orderpath(): return STATE/'organizations/ordererOrganizations/cryptocare.local/orderers/orderer.cryptocare.local'
def orgenv(org,msp,port,user='Admin'):
 return {'FABRIC_CFG_PATH':str(STATE/'config'/org),'CORE_PEER_LOCALMSPID':msp,'CORE_PEER_MSPCONFIGPATH':str(crypto(org)/'users'/f'{user}@{org}.cryptocare.local/msp'),'CORE_PEER_ADDRESS':f'127.0.0.1:{port}','CORE_PEER_TLS_ENABLED':'true','CORE_PEER_TLS_ROOTCERT_FILE':str(peerpath(org)/'tls/ca.crt'),'FABRIC_LOGGING_SPEC':'warning'}
def write(path,data): path.parent.mkdir(parents=True,exist_ok=True);path.write_text(json.dumps(data,indent=2));os.chmod(path,0o600)
def start(name,args,env):
 registry=STATE/'processes.json';procs=json.loads(registry.read_text()) if registry.exists() else {}
 if name in procs:
  try:
   pid=procs[name]['pid'];cmd=pathlib.Path(f'/proc/{pid}/cmdline').read_bytes()
   if cmd.split(b'\0')[0]==os.fsencode(args[0]):
    if hashlib.sha256(pathlib.Path(f'/proc/{pid}/exe').read_bytes()).digest()==hashlib.sha256(pathlib.Path(args[0]).read_bytes()).digest():return
    os.kill(pid,signal.SIGTERM)
    for _ in range(100):
     if not pathlib.Path(f'/proc/{pid}/cmdline').exists() or not pathlib.Path(f'/proc/{pid}/cmdline').read_bytes():break
     time.sleep(.05)
    else:raise RuntimeError('Previous network binary has not stopped')
  except (OSError,KeyError):pass
 log=(STATE/'logs'/f'{name}.log');log.parent.mkdir(parents=True,exist_ok=True)
 with log.open('ab') as out:p=subprocess.Popen([str(x) for x in args],env={**os.environ,**env},stdout=out,stderr=out,start_new_session=True)
 procs[name]={'pid':p.pid,'exe':str(args[0])};write(registry,procs)
 time.sleep(.25)
 if p.poll() is not None: raise RuntimeError(f'{name} exited; see {log}')
def waitport(port):
 for _ in range(120):
  try:
   with socket.create_connection(('127.0.0.1',port),timeout=.2):return
  except OSError:time.sleep(.25)
 raise RuntimeError(f'port {port} not ready; inspect {STATE}/logs')
def policies(msp,peer=False):
 p={key:{'Type':'Signature','Rule':f"OR('{msp}.{role}')"} for key,role in [('Readers','member'),('Writers','member'),('Admins','admin')]}
 if peer:p['Endorsement']={'Type':'Signature','Rule':f"OR('{msp}.peer')"}
 return p

def generate():
 STATE.mkdir(parents=True,exist_ok=True,mode=0o700);os.chmod(STATE,0o700)
 if not (STATE/'organizations').exists():
  spec={'OrdererOrgs':[{'Name':'Orderer','Domain':'cryptocare.local','Specs':[{'Hostname':'orderer','SANS':['localhost','127.0.0.1']}]}],'PeerOrgs':[{'Name':msp,'Domain':f'{org}.cryptocare.local','EnableNodeOUs':True,'Specs':[{'Hostname':'peer0','SANS':['localhost','127.0.0.1']}],'Users':{'Count':users}} for org,msp,port,cc,users in ORGS]}
  write(STATE/'crypto-config.yaml',spec);run([BIN/'cryptogen','generate','--config',STATE/'crypto-config.yaml','--output',STATE/'organizations'])
 else:
  spec=json.loads((STATE/'crypto-config.yaml').read_text())
  care=next(org for org in spec['PeerOrgs'] if org['Domain']=='care.cryptocare.local')
  if not (crypto('care')/'users/User17@care.cryptocare.local/msp').is_dir():
   care['Users']['Count']=17
   write(STATE/'crypto-config.yaml',spec)
   run([BIN/'cryptogen','extend','--config',STATE/'crypto-config.yaml','--input',STATE/'organizations'])
 # Configured external builders claim only this explicit service package type.
 original=(RUNTIME/'config/core.yaml').read_text()
 for org,msp,port,cc,users in ORGS:
  config=STATE/'config'/org;config.mkdir(parents=True,exist_ok=True)
  start=original.index('    externalBuilders:');end=original.index('    # The maximum duration',start)
  text=original[:start]+f'    externalBuilders:\n      - name: cryptocare-service\n        path: {ROOT}/builder\n\n'+original[end:]
  (config/'core.yaml').write_text(text)
 orderorg={'Name':'OrdererOrg','ID':'OrdererMSP','MSPDir':str(STATE/'organizations/ordererOrganizations/cryptocare.local/msp'),'Policies':policies('OrdererMSP')}
 orgs=[{'Name':org,'ID':msp,'MSPDir':str(crypto(org)/'msp'),'Policies':policies(msp,True),'AnchorPeers':[{'Host':'127.0.0.1','Port':port}]} for org,msp,port,cc,users in ORGS]
 imp=lambda rule,sub:{'Type':'ImplicitMeta','Rule':rule+' '+sub}
 app={'Organizations':orgs,'Policies':{'Readers':imp('ANY','Readers'),'Writers':imp('ANY','Writers'),'Admins':imp('MAJORITY','Admins'),'LifecycleEndorsement':imp('MAJORITY','Endorsement'),'Endorsement':imp('MAJORITY','Endorsement')},'Capabilities':{'V2_0':True}}
 tls=orderpath()/'tls'
 order={'OrdererType':'etcdraft','Addresses':['127.0.0.1:7050'],'BatchTimeout':'500ms','BatchSize':{'MaxMessageCount':10,'AbsoluteMaxBytes':'99 MB','PreferredMaxBytes':'512 KB'},'EtcdRaft':{'Consenters':[{'Host':'127.0.0.1','Port':7050,'ClientTLSCert':str(tls/'server.crt'),'ServerTLSCert':str(tls/'server.crt')}]},'Organizations':[orderorg],'Policies':{'Readers':imp('ANY','Readers'),'Writers':imp('ANY','Writers'),'Admins':imp('MAJORITY','Admins'),'BlockValidation':imp('ANY','Writers')},'Capabilities':{'V2_0':True}}
 profile={'Orderer':order,'Application':app,'Policies':{'Readers':imp('ANY','Readers'),'Writers':imp('ANY','Writers'),'Admins':imp('MAJORITY','Admins')},'Capabilities':{'V2_0':True}}
 write(STATE/'config/configtx.yaml',{'Organizations':[orderorg]+orgs,'Profiles':{'CryptoCare':profile}})
 identities={}
 accounts={'counsellor':('care','CareMSP','User1'),'counsellor-2':('care','CareMSP','User2'),'student':('care','CareMSP','User3'),'student-2':('care','CareMSP','User4'),'student-3':('care','CareMSP','User5'),'case-admin':('care','CareMSP','User6'),'authority':('administration','AdministrationMSP','User1'),'oversight':('oversight','OversightMSP','User1'),'migration-admin':('care','CareMSP','Admin')}
 accounts.update({'counsellor-3':('care','CareMSP','User7'),'counsellor-4':('care','CareMSP','User8')})
 accounts.update({f'student-{n}':('care','CareMSP',f'User{n+5}') for n in range(4,13)})
 for account,(org,msp,user) in accounts.items():
  path=crypto(org)/'users'/f'{user}@{org}.cryptocare.local/msp'
  identities[account]={'msp':msp,'certificate':str(next((path/'signcerts').glob('*'))),'private_key':str(next((path/'keystore').glob('*')))}
 write(STATE/'client.json',{'channel':CHANNEL,'chaincode':NAME,'peers':[{'name':org,'address':f'127.0.0.1:{port}','tls_root':str(peerpath(org)/'tls/ca.crt'),'server_name':f'peer0.{org}.cryptocare.local'} for org,msp,port,cc,users in ORGS],'identities':identities,'endorsement_roots':{msp:str(next((crypto(org)/'msp/cacerts').glob('*'))) for org,msp,port,cc,users in ORGS}})
 if not (STATE/'channel.block').exists():run([BIN/'configtxgen','-configPath',STATE/'config','-profile','CryptoCare','-channelID',CHANNEL,'-outputBlock',STATE/'channel.block'])

def up():
 if not (BIN/'peer').exists():raise RuntimeError('Install the verified Fabric binaries first: python3 network/install.py')
 generate();tls=orderpath()/'tls'
 env={'FABRIC_CFG_PATH':str(RUNTIME/'config'),'FABRIC_LOGGING_SPEC':'warning','ORDERER_GENERAL_LISTENADDRESS':'127.0.0.1','ORDERER_GENERAL_LISTENPORT':'7050','ORDERER_GENERAL_LOCALMSPID':'OrdererMSP','ORDERER_GENERAL_LOCALMSPDIR':str(orderpath()/'msp'),'ORDERER_GENERAL_BOOTSTRAPMETHOD':'none','ORDERER_CHANNELPARTICIPATION_ENABLED':'true','ORDERER_CONSENSUS_WALDIR':str(STATE/'ledgers/orderer-raft/wal'),'ORDERER_CONSENSUS_SNAPDIR':str(STATE/'ledgers/orderer-raft/snapshots'),'ORDERER_FILELEDGER_LOCATION':str(STATE/'ledgers/orderer'),'ORDERER_GENERAL_TLS_ENABLED':'true','ORDERER_GENERAL_TLS_PRIVATEKEY':str(tls/'server.key'),'ORDERER_GENERAL_TLS_CERTIFICATE':str(tls/'server.crt'),'ORDERER_GENERAL_TLS_ROOTCAS':'['+str(tls/'ca.crt')+']','ORDERER_ADMIN_LISTENADDRESS':'127.0.0.1:7053','ORDERER_ADMIN_TLS_ENABLED':'true','ORDERER_ADMIN_TLS_CLIENTAUTHREQUIRED':'true','ORDERER_ADMIN_TLS_PRIVATEKEY':str(tls/'server.key'),'ORDERER_ADMIN_TLS_CERTIFICATE':str(tls/'server.crt'),'ORDERER_ADMIN_TLS_CLIENTROOTCAS':'['+str(tls/'ca.crt')+']','ORDERER_OPERATIONS_LISTENADDRESS':'127.0.0.1:9443'}
 start('orderer',[BIN/'orderer'],env);waitport(7053)
 listing=run([BIN/'osnadmin','channel','list','-o','127.0.0.1:7053','--ca-file',tls/'ca.crt','--client-cert',tls/'server.crt','--client-key',tls/'server.key'],quiet=True)
 if CHANNEL not in listing:run([BIN/'osnadmin','channel','join','--channelID',CHANNEL,'--config-block',STATE/'channel.block','-o','127.0.0.1:7053','--ca-file',tls/'ca.crt','--client-cert',tls/'server.crt','--client-key',tls/'server.key'])
 for i,(org,msp,port,cc,users) in enumerate(ORGS):
  env=orgenv(org,msp,port);env.update({'CORE_PEER_ID':'peer0.'+org,'CORE_PEER_MSPCONFIGPATH':str(peerpath(org)/'msp'),'CORE_PEER_LISTENADDRESS':f'127.0.0.1:{port}','CORE_PEER_CHAINCODEADDRESS':f'127.0.0.1:{port+1}','CORE_PEER_CHAINCODELISTENADDRESS':f'127.0.0.1:{port+1}','CORE_PEER_FILESYSTEMPATH':str(STATE/'ledgers'/org),'CORE_PEER_TLS_CERT_FILE':str(peerpath(org)/'tls/server.crt'),'CORE_PEER_TLS_KEY_FILE':str(peerpath(org)/'tls/server.key'),'CORE_PEER_GOSSIP_EXTERNALENDPOINT':f'127.0.0.1:{port}','CORE_PEER_GOSSIP_USELEADERELECTION':'false','CORE_PEER_GOSSIP_ORGLEADER':'true','CORE_LEDGER_SNAPSHOTS_ROOTDIR':str(STATE/'snapshots'/org),'CORE_LEDGER_STATE_STATEDATABASE':'goleveldb','CORE_OPERATIONS_LISTENADDRESS':f'127.0.0.1:{9444+i}'})
  start('peer-'+org,[BIN/'peer','node','start'],env);waitport(port)
  joined=run([BIN/'peer','channel','list'],orgenv(org,msp,port),quiet=True)
  if CHANNEL not in joined:run([BIN/'peer','channel','join','-b',STATE/'channel.block'],orgenv(org,msp,port))
 for _ in range(30):
  try:
   run([BIN/'peer','channel','fetch','newest',STATE/'ready.block','-c',CHANNEL,'-o','127.0.0.1:7050','--tls','--cafile',orderpath()/'tls/ca.crt'],orgenv(*ORGS[0][:3]),quiet=True);break
  except RuntimeError:time.sleep(.25)
 else:raise RuntimeError('Raft orderer is not ready to serve the committed channel')
 print('Fabric channel running with three separate organization peers and one Raft orderer.')

def deploy():
 version='2.1'
 definitions=json.loads(run([BIN/'peer','lifecycle','chaincode','querycommitted','--channelID',CHANNEL,'--output','json'],orgenv(*ORGS[0][:3]),quiet=True)).get('chaincode_definitions',[])
 current=next((d for d in definitions if d['name']==NAME),None)
 if current and current['version'] not in ['1.0','2.0',version]:raise RuntimeError('Unexpected chaincode version; refusing an implicit downgrade')
 needs_commit=current is None or current['version']!=version
 sequence=str((current['sequence']+1) if current and needs_commit else current['sequence'] if current else 1)
 executable=ROOT.parent/'demo/bin/cryptocare-chaincode'
 if not executable.exists():raise RuntimeError('Build demo/bin/cryptocare-chaincode first')
 for org,msp,port,cc,users in ORGS:
  package=STATE/'packages'/org;package.mkdir(parents=True,exist_ok=True)
  write(package/'connection.json',{'address':f'127.0.0.1:{cc}','dial_timeout':'10s','tls_required':False})
  write(package/'metadata.json',{'path':'','type':'ccaas','label':'cryptocare_'+org})
  # Deterministic package IDs on repeated up/deploy.
  import io,gzip
  def archive(path,files):
   with path.open('wb') as raw,gzip.GzipFile(fileobj=raw,mode='wb',mtime=0) as gz,tarfile.open(fileobj=gz,mode='w') as tar:
    for file in files:
     b=file.read_bytes();info=tarfile.TarInfo(file.name);info.size=len(b);info.mode=0o600;tar.addfile(info,io.BytesIO(b))
  archive(package/'code.tar.gz',[package/'connection.json']);archive(package/'chaincode.tar.gz',[package/'metadata.json',package/'code.tar.gz'])
  packageid='cryptocare_'+org+':'+hashlib.sha256((package/'chaincode.tar.gz').read_bytes()).hexdigest()
  env=orgenv(org,msp,port)
  installed=run([BIN/'peer','lifecycle','chaincode','queryinstalled'],env,quiet=True)
  if packageid not in installed:run([BIN/'peer','lifecycle','chaincode','install',package/'chaincode.tar.gz'],env)
  start('chaincode-'+org,[executable],{'CHAINCODE_ID':packageid,'CHAINCODE_ADDRESS':f'127.0.0.1:{cc}'})
  waitport(cc)
  args=[BIN/'peer','lifecycle','chaincode','approveformyorg','-o','127.0.0.1:7050','--tls','--cafile',orderpath()/'tls/ca.crt','--channelID',CHANNEL,'--name',NAME,'--version',version,'--package-id',packageid,'--sequence',sequence,'--signature-policy',"AND('CareMSP.peer','OversightMSP.peer')"]
  try:approved=run([BIN/'peer','lifecycle','chaincode','queryapproved','--channelID',CHANNEL,'--name',NAME,'--sequence',sequence],env,quiet=True)
  except RuntimeError:approved=''
  if packageid not in approved:run(args,env)
 if needs_commit:
  args=[BIN/'peer','lifecycle','chaincode','commit','-o','127.0.0.1:7050','--tls','--cafile',orderpath()/'tls/ca.crt','--channelID',CHANNEL,'--name',NAME,'--version',version,'--sequence',sequence,'--signature-policy',"AND('CareMSP.peer','OversightMSP.peer')"]
  for org,msp,port,cc,users in ORGS:args+=['--peerAddresses',f'127.0.0.1:{port}','--tlsRootCertFiles',peerpath(org)/'tls/ca.crt']
  run(args,orgenv(*ORGS[0][:3]));(STATE/'deployed').write_text('1\n')
 for org,msp,port,cc,users in ORGS:
  definition=run([BIN/'peer','lifecycle','chaincode','querycommitted','--channelID',CHANNEL,'--name',NAME],orgenv(org,msp,port),quiet=True)
  if 'Version: '+version not in definition or 'Sequence: '+sequence not in definition:raise RuntimeError('Unexpected committed chaincode definition')
  health=json.loads(run([BIN/'peer','chaincode','query','-C',CHANNEL,'-n',NAME,'-c',json.dumps({'Args':['Health']})],orgenv(org,msp,port,'User1'),quiet=True))
  if health.get('adapter')!='hyperledger-fabric' or health.get('policy')!='cryptocare-v2':raise RuntimeError('Unexpected chaincode service')
 print('Real external chaincode services installed, endorsed and committed.')
def down():
 registry=STATE/'processes.json'
 if not registry.exists():return
 for name,p in reversed(list(json.loads(registry.read_text()).items())):
  try:
   cmd=pathlib.Path(f"/proc/{p['pid']}/cmdline").read_bytes()
   if cmd.split(b'\0')[0]!=os.fsencode(p['exe']):raise RuntimeError('PID identity mismatch: '+name)
   os.kill(p['pid'],signal.SIGTERM)
  except ProcessLookupError:pass
  except FileNotFoundError:pass
 for _ in range(100):
  if all(not pathlib.Path(f"/proc/{p['pid']}/cmdline").exists() or not pathlib.Path(f"/proc/{p['pid']}/cmdline").read_bytes() for p in json.loads(registry.read_text()).values()):break
  time.sleep(.05)
 else:raise RuntimeError('Network process has not exited')
 registry.unlink();print('Stopped only this network’s processes. Ledgers and identities retained.')
def status():
 for org,msp,port,cc,users in ORGS:print(org,run([BIN/'peer','channel','getinfo','-c',CHANNEL],orgenv(org,msp,port),quiet=True).strip())
if __name__=='__main__':
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('action',choices=['up','deploy','down','status']);args=parser.parse_args()
 STATE.mkdir(parents=True,exist_ok=True,mode=0o700)
 lock=(STATE/'manage.lock').open('a');fcntl.flock(lock,fcntl.LOCK_EX)
 try:globals()[args.action]()
 except Exception as e:print(str(e),file=sys.stderr);sys.exit(1)
