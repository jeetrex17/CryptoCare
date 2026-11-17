const enc = new TextEncoder(), dec = new TextDecoder();
export const b64 = bytes => btoa(String.fromCharCode(...new Uint8Array(bytes)));
export const unb64 = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));
export async function makeKeyPair() {
  return crypto.subtle.generateKey({name:'RSA-OAEP',modulusLength:2048,publicExponent:new Uint8Array([1,0,1]),hash:'SHA-256'},false,['wrapKey','unwrapKey']);
}
export async function seal(value, recipients, keyring) {
  const key = await crypto.subtle.generateKey({name:'AES-GCM',length:256},true,['encrypt','decrypt']);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const ciphertext = await crypto.subtle.encrypt({name:'AES-GCM',iv},key,enc.encode(JSON.stringify(value)));
  const wrapped_keys = {};
  for (const role of recipients) wrapped_keys[role] = b64(await crypto.subtle.wrapKey('raw',key,keyring[role].publicKey,{name:'RSA-OAEP'}));
  return {algorithm:'AES-256-GCM+RSA-OAEP-SHA256',iv:b64(iv),ciphertext:b64(ciphertext),wrapped_keys};
}
export async function open(envelope, role, keyring) {
  if (!envelope.wrapped_keys[role]) throw new Error('No encryption key was addressed to this role.');
  const key = await crypto.subtle.unwrapKey('raw',unb64(envelope.wrapped_keys[role]),keyring[role].privateKey,{name:'RSA-OAEP'},{name:'AES-GCM',length:256},false,['decrypt']);
  return JSON.parse(dec.decode(await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(envelope.iv)},key,unb64(envelope.ciphertext))));
}
export async function loadKeyring() {
  const db = await new Promise((resolve,reject) => { const r=indexedDB.open('cryptocare-synthetic-demo-v1',1);r.onupgradeneeded=()=>r.result.createObjectStore('keys');r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error); });
  const keyring={};
  for (const role of ['student','counsellor','authority']) {
    let key=await new Promise((resolve,reject)=>{const r=db.transaction('keys').objectStore('keys').get(role);r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error);});
    if(!key){key=await makeKeyPair();await new Promise((resolve,reject)=>{const tx=db.transaction('keys','readwrite');tx.objectStore('keys').put(key,role);tx.oncomplete=resolve;tx.onerror=()=>reject(tx.error);});}
    keyring[role]=key;
  }
  db.close();return keyring;
}

const referralRequest='A currently enrolled student needs short-term academic support. Please provide the process for requesting a flexible coursework plan. Reply through the counsellor using the random case ID.';
let role='counsellor', token='', state={}, keys, currentCase;
const personas={counsellor:['✧','Counsellor','Assigned care provider','Assigned case'],student:['◉','Student','Case participant','Your case'],authority:['▣','Authority','Academic support office','Support referrals'],oversight:['⌘','Oversight','Audit reviewer','Local audit'],'case-admin':['▤','Case admin','Ciphertext storage operator','Encrypted storage']};
const $=id=>document.getElementById(id);
const escape=text=>String(text??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const pretty=obj=>escape(JSON.stringify(obj,null,2));
async function api(path, data) {
  const r=await fetch('/api/'+path,{method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(token?{'Authorization':'Bearer '+token}:{})},...(data===undefined?{}:{body:JSON.stringify(data)})});
  const value=await r.json();if(!r.ok){const e=new Error(value.error||'Request failed');e.status=r.status;throw e;}return value;
}
function showError(error){const n=$('notice');if(!n)return; n.hidden=false;n.className='error';n.textContent=error.message||String(error);}
function tell(text){$('notice').hidden=false;$('notice').className='';$('notice').textContent=text;}
async function busy(button, fn){button.disabled=true;const original=button.textContent;button.textContent='Working securely…';try{await fn();}catch(e){showError(e);}finally{button.disabled=false;button.textContent=original;}}
async function start(){
  $('workspace').innerHTML='<div class="loading">Preparing the synthetic demo keyring…</div>';
  $('roles').innerHTML=Object.entries(personas).map(([key,p])=>`<button class="role-button" data-role="${key}"><span>${p[0]}</span>${p[1]}</button>`).join('');
  document.querySelectorAll('[data-role]').forEach(b=>b.onclick=()=>switchRole(b.dataset.role).catch(showError));
  document.querySelector('.close').onclick=()=>$('limits').close();
  keys=await loadKeyring();showEntry();
}
function showEntry(){
  token='';role='';$('page-title').textContent='Choose a workspace';$('identity-name').textContent='Workspaces';$('identity-description').textContent='Role entry';$('avatar').textContent='✳';
  document.querySelectorAll('[data-role]').forEach(b=>b.classList.remove('active'));
  const scopes={student:'Your protected case and sharing choice.',counsellor:'Assigned case and anonymous referrals.',authority:'Academic support referrals only.',oversight:'Local audit events and integrity.', 'case-admin':'Encrypted server records only.'};
  $('workspace').innerHTML='<div class="role-grid">'+Object.entries(personas).map(([key,p])=>`<article class="entry-card"><span class="entry-icon">${p[0]}</span><h2>${p[1]}</h2><p>${scopes[key]}</p><button class="button" data-enter="${key}">Enter ${p[1]}</button></article>`).join('')+'</div><p><a href="/verify.html" class="verify-link">Verify local chain</a></p>';
  document.querySelectorAll('[data-enter]').forEach(b=>b.onclick=()=>switchRole(b.dataset.enter).catch(showError));
}
async function switchRole(next){
  document.querySelectorAll('[data-role]').forEach(b=>b.disabled=true);
  $('workspace').innerHTML='<div class="loading">Opening the selected demo workspace…</div>';
  try {
  role=next;const session=await api('demo-session',{role});token=session.token;
  document.querySelectorAll('[data-role]').forEach(b=>b.classList.toggle('active',b.dataset.role===role));
  const p=personas[role];$('identity-name').textContent=p[1];$('identity-description').textContent=p[2];$('avatar').textContent=p[1][0];$('page-title').textContent=p[3];
  $('notice').hidden=true;await render();
  } finally { document.querySelectorAll('[data-role]').forEach(b=>b.disabled=false); }
}
async function render(){
  state=await api('state');
  for(const [id,done] of [['step-case',state.has_case],['step-referral',state.has_referral],['step-audit',state.has_case]])$(id).classList.toggle('done',done);
  if(role==='counsellor')await counsellor();
  if(role==='student')await student();
  if(role==='authority')await authority();
  if(role==='oversight')await auditView();
  if(role==='case-admin')await storageView();
}
const aside=(title,body,items)=>`<aside class="aside-card"><div class="aside-icon">✳</div><h2>${title}</h2><p>${body}</p><div class="boundary">${items.map(([yes,text])=>`<div><span class="${yes?'':'no'}">${yes?'✓':'×'}</span>${text}</div>`).join('')}</div></aside>`;
const card=(title,tag,body)=>`<article class="card"><div class="card-head"><h3>${title}</h3><span class="tag">${tag}</span></div><div class="card-body">${body}</div></article>`;
function caseContent(record){return `<div class="record-label">Student</div><p class="record-value">${escape(record.name)}</p><div class="record-label">Student ID</div><p class="record-value">${escape(record.student_id)}</p><div class="record-label">Confidential note</div><p class="record-value">${escape(record.note)}</p>`;}
async function counsellor(){
  let body;
  if(!state.has_case){
    body=`<form id="create-form"><div class="field-row"><div class="field"><label for="name">STUDENT NAME</label><input id="name" value="Maya Raman" required maxlength="80"></div><div class="field"><label for="student-id">STUDENT ID</label><input id="student-id" value="STU-1042" required maxlength="60"></div></div><div class="field"><label for="note">CONFIDENTIAL COUNSELLING NOTE</label><textarea id="note" required maxlength="2000">The student needs short-term academic support to manage a heavy coursework schedule. Discussed a study plan and follow-up meeting.</textarea></div><button class="button" type="submit">Encrypt & create case <span>↗</span></button><div class="mini-note">AES-256-GCM · Random case ID · Key copies for student and counsellor only</div></form>`;
    $('workspace').innerHTML=`<div class="columns">${card('Create a protected case','DEVICE ENCRYPTION',body)}${aside('The case stays in the care relationship.','The support office does not need a student\'s full story to offer help.',[[true,'Student and counsellor can decrypt the case.'],[false,'Authority receives no case key.'],[false,'Server receives no readable note or raw key.']])}</div>`;
    $('create-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{currentCase={name:$('name').value,student_id:$('student-id').value,note:$('note').value};const envelope=await seal(currentCase,['student','counsellor'],keys);const case_id='case_'+crypto.randomUUID().replaceAll('-','');await api('case',{case_id,envelope});await render();tell('Case encrypted in the browser and saved. Switch to Student to review and grant referral consent.');});};return;
  }
  const record=await api('case');currentCase=await open(record.envelope,role,keys);
  const consent=state.consent?.granted===true;
  let referral='';
  if(state.has_referral){const r=await api('referral');const plain=await open(r.envelope,role,keys);referral=`<div class="alert">Referral delivered. Full case remains private.</div><div class="record-label">Referral text</div><p class="record-value">${escape(plain.request)}</p>`;}
  else if(!consent){referral='<div class="alert">Student consent needed before sharing.</div>';}
  else{referral=`<div class="alert">Student consent granted.</div><form id="referral-form"><div class="field"><label for="request">MINIMUM SUPPORT REQUEST · NO IDENTITY</label><textarea id="request" readonly>${escape(referralRequest)}</textarea></div><label class="check"><input type="checkbox" id="reviewed" required><span>I reviewed this referral for direct and indirect identifying details. It includes no full notes, name, student ID or contact details.</span></label><button class="button" type="submit">Encrypt & send anonymous referral</button><p class="mini-note">A fresh referral key is wrapped only for Authority and counsellor. This does not grant identity access.</p></form>`;}
  $('workspace').innerHTML=`<div class="columns"><div>${card('Assigned case','DECRYPTED ON DEVICE',`<div class="case-id">${escape(record.case_id)}</div>${caseContent(currentCase)}`)}<div style="height:18px"></div>${card('Academic support referral',state.has_referral?'DELIVERED':consent?'CONSENT GRANTED':'CONSENT NEEDED',referral)}</div>${aside('Share the need. Keep the story.','The referral is a new encrypted record with a different key and fewer readers.',[[true,'Authority gets the anonymous request.'],[false,'No student name, ID or full counselling notes.'],[false,'No emergency identity-release shortcut.']])}</div>`;
  await notesView(record.case_id,true);
  if($('referral-form'))$('referral-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const request=referralRequest;const identifiers=[currentCase.name.replace(/\s*\(fictional\)/i,'').trim(),currentCase.student_id];if(identifiers.some(x=>x.length>2&&request.toLowerCase().includes(x.toLowerCase()))||/[\w.+-]+@[\w.-]+\.[a-z]{2,}/i.test(request))throw new Error('Possible direct identifier found. Remove names, student IDs and email addresses from the referral. This check is limited; human review is still required.');const envelope=await seal({request},['authority','counsellor'],keys);await api('referral',{case_id:record.case_id,envelope});await render();tell('Referral encrypted with a separate key and delivered. Switch to Authority to demonstrate the boundary.');});};
}
async function student(){
  if(!state.has_case){$('workspace').innerHTML=card('Your protected case','STUDENT VIEW','<div class="locked"><div class="lock-icon">◉</div><h2>No case has been created.</h2><p>In the demo, start with the Counsellor to create the synthetic case.</p></div>');return;}
  const record=await api('case');const plain=await open(record.envelope,role,keys);const granted=state.consent?.granted===true;
  const consent=state.has_referral?'<div class="alert">You approved the anonymous referral and it has been released. Already disclosed information cannot be recalled. No identity or full case was included by this demo flow.</div>':`<p class="helper">To: Authority / academic support office. Only the request below and random case ID are shared. Your name, student ID, full case and session notes are excluded.</p><p class="record-value consent-preview">${escape(referralRequest)}</p><button class="button ${granted?'secondary':''}" id="consent-btn">${granted?'Revoke consent before referral release':'Approve anonymous referral'}</button><p class="mini-note">${granted?'Consent granted. You may revoke it until the referral is released.':'No referral has been released. The Authority has no referral to read.'}</p>`;
  $('workspace').innerHTML=`<div class="columns"><div>${card('Your case','DECRYPTED ON DEVICE',`<div class="case-id">${escape(record.case_id)}</div>${caseContent(plain)}`)}<div style="height:18px"></div>${card('Your sharing choice',granted?'CONSENT GRANTED':'PRIVATE',consent)}</div>${aside('You stay in the loop.','In a real deployment this would be your private device. Here, the identity picker is a presentation tool.',[[true,'Your own case is encrypted for you.'],[true,'Consent is scoped to an anonymous referral.'],[false,'Approval does not release your identity.']])}</div>`;
  await notesView(record.case_id,false);
  if($('consent-btn'))$('consent-btn').onclick=e=>busy(e.currentTarget,async()=>{await api('consent',{case_id:record.case_id,granted:!granted});await render();tell(granted?'Consent revoked before release.':'Consent recorded. Switch to Counsellor to review and publish the anonymous referral.');});
}
function validSessionDate(value){
  return /^\d{4}-\d{2}-\d{2}$/.test(value)&&!Number.isNaN(Date.parse(value+'T00:00:00Z'))&&new Date(value+'T00:00:00Z').toISOString().slice(0,10)===value;
}
async function notesView(caseID,canWrite){
  const result=await api('notes?case_id='+encodeURIComponent(caseID));
  const notes=await Promise.all(result.notes.map(async(record,index)=>({index,...await open(record.envelope,role,keys)})));
  for(const n of notes)if(!validSessionDate(n.date)||typeof n.text!=='string')throw new Error('Invalid decrypted note format.');
  notes.sort((a,b)=>b.date.localeCompare(a.date)||a.index-b.index);
  let previous='';
  const rows=notes.map(n=>{const heading=n.date!==previous?`<h4 class="note-date">${escape(new Date(n.date+'T12:00:00').toLocaleDateString(undefined,{day:'2-digit',month:'short',year:'numeric'}))}</h4>`:'';previous=n.date;return heading+`<p class="session-note">${escape(n.text)}</p>`;}).join('')||'<p class="empty">No session notes yet.</p>';
  const today=new Date();const localDate=[today.getFullYear(),String(today.getMonth()+1).padStart(2,'0'),String(today.getDate()).padStart(2,'0')].join('-');
  const form=canWrite?`<form id="session-note-form"><div class="field"><label for="session-date">SESSION DATE</label><input type="date" id="session-date" required value="${localDate}"></div><div class="field"><label for="session-text">SESSION NOTE</label><textarea id="session-text" required maxlength="4000" placeholder="Add a confidential session note"></textarea></div><button class="button" type="submit">Encrypt & append note</button><p class="mini-note">Append-only. Student and counsellor can read. Session dates are encrypted.</p></form>`:'';
  const area=document.createElement('section');area.className='notes-area';area.innerHTML=card('Session notes','ENCRYPTED',rows+form);$('workspace').append(area);
  if(canWrite)$('session-note-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const date=$('session-date').value,text=$('session-text').value.trim();if(!validSessionDate(date))throw new Error('Choose a valid session date.');if(!text)throw new Error('Enter a session note.');const note_id='note_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({date,text},['student','counsellor'],keys);await api('notes',{case_id:caseID,note_id,envelope});await render();tell('Encrypted session note appended.');});};
}
async function authority(){
  let content;
  if(!state.has_referral)content='<div class="locked"><div class="lock-icon">▣</div><h2>No referral, no access.</h2><p>No approved referral has been shared with this office.</p><button class="button secondary" id="probe">Try to open the full case</button><div id="probe-result"></div></div>';
  else {const record=await api('referral');const plain=await open(record.envelope,role,keys);content=`<div class="case-id">${escape(record.case_id)}</div><div class="alert">Referral only. No case or identity key.</div><div class="record-label">Academic support request</div><p class="record-value">${escape(plain.request)}</p><details class="technical"><summary>Technical access check</summary><button class="button secondary" id="probe">Try to open the full case</button><div id="probe-result"></div></details><p class="mini-note">Respond through the counsellor using the case ID. Authority response workflow is outside this minimum demo.</p>`;}
  $('workspace').innerHTML=`<div class="columns">${card('Support office inbox','REFERRAL ONLY',content)}${aside('Enough to help. Less to expose.','Authority access is deliberately narrow. The case remains in the care relationship.',[[true,'Anonymous referral, only after release.'],[false,'No student identity or counselling notes.'],[false,'No case key or identity lookup endpoint.']])}</div>`;
  $('probe').onclick=e=>busy(e.currentTarget,async()=>{try{await api('case');throw new Error('Unexpected full-case access. Stop the demo and report this failure.');}catch(error){if(error.status!==403)throw error;$('probe-result').innerHTML='<div class="alert" style="margin-top:18px">✓ Server returned HTTP 403. Authority cannot retrieve the full case envelope. Independent key-recipient tests also check this boundary.</div>';}});
}
async function auditView(){
  const data=await api('audit');const good=data.integrity.valid;
  const timeline=data.events.length?`<div class="timeline">${data.events.map((event,index)=>`<div class="event"><b>${index+1}. ${escape(event.event_type.toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase()))}</b><small>${escape(event.actor_role)} · ${escape(new Date(event.timestamp).toLocaleString())}</small><div class="case-id">Current ${escape(event.event_hash?.slice(0,12))} · Previous ${escape(event.previous_hash?.slice(0,12))}</div><details><summary>Full hashes</summary><div class="code">Event ${escape(event.event_hash)}\nPrevious ${escape(event.previous_hash)}\nRecord ${escape(event.ciphertext_hash||'No ciphertext change')}</div></details></div>`).join('')}</div>`:'<p class="empty">No audit events yet. Create the synthetic case to begin.</p>';
  $('workspace').innerHTML=`<div class="columns">${card('Local audit history','LOCAL HASH CHAIN',`<div class="case-id">${escape(data.events[0]?.case_id||'No case')}</div>${timeline}`)}<aside class="aside-card audit-integrity"><p class="eyebrow">CIPHERTEXT INTEGRITY</p><div class="integrity-big ${good?'':'bad'}">${good?'Hashes match.':'Mismatch detected.'}</div><p>${good?'Stored records match their recorded hashes.':'At least one stored record or audit link changed.'}</p><p>Server-reported local check. An administrator can rewrite both records and audit history.</p><details><summary>Technical checks</summary><div class="code">${pretty(data.integrity.checks)}</div><p>Local hash chain, not Fabric or external anchoring.</p></details><button class="button secondary" id="recheck">Recheck integrity</button></aside></div>`;
  $('recheck').onclick=()=>auditView().catch(showError);
}
async function storageView(){
  const data=await api('storage');
  $('workspace').innerHTML=`<div class="columns">${card('Off-chain storage inspection','CIPHERTEXT ONLY',`<p class="helper">Encrypted records held by the server. Keys stay in this browser.</p><pre class="code" style="max-height:470px">${pretty(data)}</pre>`)}${aside('The server stores locked records.','No raw AES keys, RSA private keys, synthetic name or readable counselling note should appear in this storage response.',[[true,'Random case ID and encrypted bytes.'],[true,'Wrapped keys, not raw keys.'],[false,'No readable case or referral content.']])}</div>`;
}

if (typeof document !== 'undefined') start().catch(showError);
