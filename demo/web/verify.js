const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const label=value=>String(value).toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase());
const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
const host=document.getElementById('verification');
const button=document.getElementById('refresh');

function render(data){
 if(!Array.isArray(data?.events)||!data.integrity||typeof data.integrity.valid!=='boolean'||data.integrity.adapter!=='local-hash-chain')throw new Error('Unexpected verification response. No result can be confirmed.');
 const events=data.events;
 if(events.some((e,i)=>!e||e.seq!==i+1||typeof e.event_type!=='string'||!e.event_type||typeof e.timestamp!=='string'||!Number.isFinite(Date.parse(e.timestamp))||!hash(e.event_hash)||!(hash(e.previous_hash)||e.previous_hash==='GENESIS')||e.adapter!=='local-hash-chain'))throw new Error('Unexpected event data. No result can be confirmed.');
 const checks=Array.isArray(data.integrity.checks)?data.integrity.checks:[];
 const knownTypes=new Set(events.map(e=>e.event_type));
 const malformed=!Array.isArray(data.integrity.checks)||checks.some(c=>!c||typeof c.valid!=='boolean'||typeof c.event_type!=='string'||(c.seq!==undefined&&(!Number.isInteger(c.seq)||c.seq<1||c.seq>events.length))||(c.seq===undefined&&c.event_type!=='COVERAGE_CHECK')||(c.seq!==undefined&&!knownTypes.has(c.event_type)));
 const statuses=events.map(e=>{
  const matches=checks.filter(c=>c?.seq===e.seq&&c.event_type===e.event_type);
  if(matches.some(c=>c.valid===false))return 'failed';
  return matches.length===1&&matches[0].valid===true?'passed':'unknown';
 });
 const failed=!data.integrity.valid||checks.some(c=>c?.valid===false);
 const unknown=malformed||statuses.includes('unknown');
 const state=failed?'failed':unknown?'unknown':'passed';
 const title=state==='failed'?'Mismatch detected.':state==='unknown'?'Check status unavailable.':'Current-store checks pass.';
 const explanation=state==='failed'?'A link, hash or stored-record coverage check failed. Individual blocks may still pass.':state==='unknown'?'Missing or unexpected check data. Do not treat this chain as verified.':'All reported event and current-store coverage checks passed.';
 const extraChecks=checks.filter(c=>c?.seq===undefined&&c.event_type==='COVERAGE_CHECK'&&typeof c.valid==='boolean');
 host.innerHTML=`<div class="chain-summary ${state}" role="status"><span class="status-symbol" aria-hidden="true">${state==='passed'?'✓':state==='failed'?'!':'?'}</span><div><h3>${title}</h3><p>${explanation}</p><p class="ledger-small">${events.length} ${events.length===1?'event':'events'} · Local server result</p></div></div>${extraChecks.some(c=>!c.valid)?'<p class="coverage-warning">Stored-record coverage mismatch: at least one current record lacks a matching audit event.</p>':''}<p class="chain-caption">Each block links to the previous event hash. Status is reported by the local server, not independently verified.</p>${events.length?`<ol class="ledger-chain" aria-label="Linked local audit events">${events.map((e,i)=>{
  const status=statuses[i];
  const text=status==='passed'?'Local check passed':status==='failed'?'Local check failed':'Check unavailable';
  return `<li class="ledger-block" data-seq="${e.seq}"><article><div class="block-heading"><h3><span class="block-index">${e.seq}</span>${escape(label(e.event_type))}</h3><span class="block-status ${status}">${text}</span></div><p class="block-time">Appended <time datetime="${escape(e.timestamp)}">${escape(new Date(e.timestamp).toLocaleString())}</time></p><dl class="block-hashes"><div><dt>Previous hash</dt><dd>${e.previous_hash==='GENESIS'?'<span class="genesis">GENESIS · Start of chain</span>':`<code>${escape(e.previous_hash.slice(0,12))}...</code>`}</dd></div><div><dt>Event hash</dt><dd><code>${escape(e.event_hash.slice(0,12))}...</code></dd></div></dl><details class="block-details"><summary>Full hashes &amp; timestamp</summary><dl><div><dt>Previous hash</dt><dd><code>${escape(e.previous_hash)}</code></dd></div><div><dt>Event hash</dt><dd><code>${escape(e.event_hash)}</code></dd></div><div><dt>Append timestamp (UTC)</dt><dd><code>${escape(e.timestamp)}</code></dd></div></dl></details></article></li>`;
 }).join('')}</ol>`:'<p class="empty">No events recorded. Create a fictional case in the Counsellor workspace to begin.</p>'}`;
}

async function refresh(){
 if(button.disabled)return;
 button.disabled=true;button.textContent='Checking...';host.setAttribute('aria-busy','true');
 // Remove stale green results while a recheck is in flight or fails.
 host.innerHTML='<p class="helper">Checking current records...</p>';
 try{
  const response=await fetch('/api/public/chain',{cache:'no-store',signal:AbortSignal.timeout(10000)});
  if(!response.ok)throw new Error('Local verification is unavailable. This view is enabled only on a loopback server.');
  render(await response.json());
 }catch(error){
  host.innerHTML='<div class="chain-summary unknown" role="status"><span class="status-symbol" aria-hidden="true">?</span><div><h3>Verification unavailable.</h3><p id="verification-error"></p></div></div>';
  document.getElementById('verification-error').textContent=error.name==='TimeoutError'?'The local server did not respond. Recheck when it is available.':error instanceof SyntaxError?'Unexpected verification response. No result can be confirmed.':error.message;
 }finally{button.disabled=false;button.textContent='Recheck local chain';host.setAttribute('aria-busy','false');}
}
button.addEventListener('click',refresh);
refresh();
