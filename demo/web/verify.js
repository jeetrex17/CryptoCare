const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const label=value=>value==='AUTHORITY_REQUEST_CREATED'?'Authority request · historical':String(value).toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase());
const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
const host=document.getElementById('verification');
const button=document.getElementById('refresh');

function render(data){
 if(!Array.isArray(data?.events)||!data.integrity||typeof data.integrity.valid!=='boolean'||data.integrity.adapter!=='hyperledger-fabric'||data.integrity.verified_peers!==3||data.integrity.channel!=='cryptocare')throw new Error('Unexpected verification response. No result can be confirmed.');
 const events=data.events;
 if(events.some((e,i)=>!e||e.seq!==i+1||typeof e.event_type!=='string'||!e.event_type||typeof e.timestamp!=='string'||!Number.isFinite(Date.parse(e.timestamp))||!hash(e.event_hash)||!(hash(e.previous_hash)||e.previous_hash==='GENESIS')||e.adapter!=='hyperledger-fabric'||!hash(e.transaction_id)||!Number.isSafeInteger(e.block_number)||e.block_number<0||!Array.isArray(e.endorsing_msps)||!e.endorsing_msps.includes('CareMSP')||!e.endorsing_msps.includes('OversightMSP')))throw new Error('Unexpected event data. No result can be confirmed.');
 const checks=Array.isArray(data.integrity.checks)?data.integrity.checks:[];
 const malformed=!Array.isArray(data.integrity.checks)||checks.some(c=>!c||typeof c.valid!=='boolean'||typeof c.event_type!=='string'||(c.seq!==undefined&&(!Number.isInteger(c.seq)||c.seq<1||c.seq>events.length))||(c.seq===undefined&&c.event_type!=='COVERAGE_CHECK')||(c.seq!==undefined&&events[c.seq-1]?.event_type!==c.event_type));
 const statuses=events.map(e=>{
  const matches=checks.filter(c=>c?.seq===e.seq&&c.event_type===e.event_type);
  if(matches.some(c=>c.valid===false))return 'failed';
  return matches.length===1&&matches[0].valid===true?'passed':'unknown';
 });
 const failed=!data.integrity.valid||checks.some(c=>c?.valid===false);
 const unknown=malformed||statuses.includes('unknown');
 const state=failed?'failed':unknown?'unknown':'passed';
 const title=state==='failed'?'Mismatch detected.':state==='unknown'?'Check status unavailable.':'Fabric commits verified.';
 const explanation=state==='failed'?'A committed transaction, endorsement or encrypted-record coverage check failed.':state==='unknown'?'Missing or unexpected check data. Do not treat this chain as verified.':'Transaction validity, required endorsements and encrypted-record commitments match across three organization peers.';
 const extraChecks=checks.filter(c=>c?.seq===undefined&&c.event_type==='COVERAGE_CHECK'&&typeof c.valid==='boolean');
 host.innerHTML=`<div class="chain-summary ${state}" role="status"><span class="status-symbol" aria-hidden="true">${state==='passed'?'✓':state==='failed'?'!':'?'}</span><div><h3>${title}</h3><p>${explanation}</p><p class="ledger-small">${events.length} ${events.length===1?'event':'events'} · Fabric channel cryptocare</p></div></div>${extraChecks.some(c=>!c.valid)?'<p class="coverage-warning">Stored-record coverage mismatch: at least one current record lacks a matching audit event.</p>':''}<p class="chain-caption">Transactions are read from Fabric history and their committed blocks. Multiple transactions can share a block, and other channel activity can fall between these entries. This is a single-host development network.</p><div class="fabric-network" data-verified="${state==='passed'}"><span>Checked organization peers</span>${['Care','Administration','Oversight'].map(name=>`<div class="fabric-peer"><i aria-hidden="true"></i>${name}<small>MSP</small></div>`).join('')}</div>${events.length?`<div class="chain-navigation"><p>TRANSACTION TRAIL · Scroll to explore →</p><div class="chain-controls"><button type="button" id="chain-prev" aria-label="Previous transactions" aria-controls="fabric-trail">←</button><button type="button" id="chain-next" aria-label="Next transactions" aria-controls="fabric-trail">→</button></div></div><ol id="fabric-trail" class="ledger-chain" tabindex="0" aria-label="Committed Fabric transactions">${events.map((e,i)=>{
  const status=statuses[i];
  const text=status==='passed'?'Fabric commit valid':status==='failed'?'Fabric commit failed':'Check unavailable';
  return `<li class="ledger-block" data-seq="${e.seq}"><article><div class="block-heading"><h3><span class="block-index">${e.block_number}</span>${escape(label(e.event_type))}</h3>${typeof e.demo_case==="string"&&/^Demo case [0-9]{2,}$/.test(e.demo_case)?`<span class="block-status">${escape(e.demo_case)}</span>`:""}<span class="block-status ${status}">${text}</span></div>${typeof e.demo_case_id==="string"&&/^case_[0-9a-f]{32}$/.test(e.demo_case_id)?`<p class="ledger-small">Case ID: <code>${escape(e.demo_case_id)}</code></p>`:""}<p class="block-time">Transaction time <time datetime="${escape(e.timestamp)}">${escape(new Date(e.timestamp).toLocaleString())}</time></p><dl class="block-hashes"><div><dt>Previous hash</dt><dd>${e.previous_hash==='GENESIS'?'<span class="genesis">GENESIS · Start of chain</span>':`<code>${escape(e.previous_hash.slice(0,12))}...</code>`}</dd></div><div><dt>Fabric block hash</dt><dd><code>${escape(e.event_hash.slice(0,12))}...</code></dd></div></dl><details class="block-details"><summary>Transaction, endorsements &amp; block proof</summary><dl><div><dt>Fabric transaction ID</dt><dd><code>${escape(e.transaction_id)}</code></dd></div><div><dt>Endorsing organizations</dt><dd>${escape(e.endorsing_msps.join(', '))}</dd></div><div><dt>Previous block hash</dt><dd><code>${escape(e.previous_hash)}</code></dd></div><div><dt>Fabric block hash</dt><dd><code>${escape(e.event_hash)}</code></dd></div><div><dt>Append timestamp (UTC)</dt><dd><code>${escape(e.timestamp)}</code></dd></div></dl></details></article></li>`;
 }).join('')}</ol>`:'<p class="empty">No events recorded. Create a fictional case in the Counsellor workspace to begin.</p>'}`;
 const trail=document.getElementById('fabric-trail');
 if(trail){
  const prev=document.getElementById('chain-prev'),next=document.getElementById('chain-next');
  const update=()=>{prev.disabled=trail.scrollLeft<2;next.disabled=trail.scrollLeft+trail.clientWidth>=trail.scrollWidth-2;};
  const step=direction=>trail.scrollBy({left:direction*(trail.querySelector('li').getBoundingClientRect().width+32),behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'});
  prev.onclick=()=>step(-1);next.onclick=()=>step(1);trail.addEventListener('scroll',update,{passive:true});
  trail.addEventListener('keydown',e=>{if(e.target===trail&&(e.key==='ArrowRight'||e.key==='ArrowLeft')){e.preventDefault();step(e.key==='ArrowRight'?1:-1);}});
  new ResizeObserver(update).observe(trail);update();
 }
}

async function refresh(){
 if(button.disabled)return;
 button.disabled=true;button.textContent='Checking...';host.setAttribute('aria-busy','true');
 // Remove stale green results while a recheck is in flight or fails.
 host.innerHTML='<p class="helper">Checking current records...</p>';
 try{
  const response=await fetch('/api/public/chain',{cache:'no-store',signal:AbortSignal.timeout(10000)});
  if(!response.ok)throw new Error('Fabric verification is unavailable. No local fallback or cached success is used.');
  render(await response.json());
 }catch(error){
  host.innerHTML='<div class="chain-summary unknown" role="status"><span class="status-symbol" aria-hidden="true">?</span><div><h3>Verification unavailable.</h3><p id="verification-error"></p></div></div>';
  document.getElementById('verification-error').textContent=error.name==='TimeoutError'?'Fabric verification did not respond. Recheck when it is available.':error instanceof SyntaxError?'Unexpected verification response. No result can be confirmed.':error.message;
 }finally{button.disabled=false;button.textContent='Recheck Fabric ledger';host.setAttribute('aria-busy','false');}
}
button.addEventListener('click',refresh);
refresh();
