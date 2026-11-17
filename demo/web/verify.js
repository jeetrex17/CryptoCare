const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const label=value=>String(value).toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase());
async function refresh(){
 const host=document.getElementById('verification');
 try{
  const response=await fetch('/api/public/chain',{cache:'no-store'});if(!response.ok)throw new Error('Local verification is unavailable. This view is enabled only on a loopback server.');
  const data=await response.json();if(typeof data.integrity?.valid!=='boolean'||!Array.isArray(data.events))throw new Error('Unexpected verification response.');
  const good=data.integrity.valid;
  host.innerHTML=`<article class="card"><div class="card-body"><div class="integrity-big ${good?'':'bad'}">${good?'Current-store checks pass.':'Mismatch detected.'}</div><p class="helper">Server-reported local checks. No independent anchoring.</p><details><summary>Scope and limitations</summary><p class="helper">${escape(data.integrity.warning)}</p><p class="helper">Read-only redacted events. No case/note IDs, actors or records.</p></details><button class="button secondary" id="refresh">Recheck local chain</button></div></article><section class="notes-area">${data.events.length?data.events.map(e=>`<article class="card chain-event"><div class="card-body"><h3>${e.seq}. ${escape(label(e.event_type))}</h3><p class="helper">${escape(new Date(e.timestamp).toLocaleString())}</p><div class="hash-short">${escape(e.event_hash.slice(0,10))} ← ${escape(e.previous_hash.slice(0,10))}</div><details><summary>Full hashes</summary><pre class="code">Previous: ${escape(e.previous_hash)}\nEvent: ${escape(e.event_hash)}\nAdapter: ${escape(e.adapter)}</pre></details></div></article>`).join(''):'<p class="empty">No events recorded.</p>'}</section><details><summary>Redacted verification response</summary><pre class="code">${escape(JSON.stringify(data,null,2))}</pre></details>`;
  document.getElementById('refresh').onclick=refresh;
 }catch(error){host.textContent=error.message;}
}
refresh();
