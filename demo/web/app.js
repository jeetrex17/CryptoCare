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
  const key = await crypto.subtle.unwrapKey('raw',unb64(envelope.wrapped_keys[role]),keyring[account].privateKey,{name:'RSA-OAEP'},{name:'AES-GCM',length:256},false,['decrypt']);
  return JSON.parse(dec.decode(await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(envelope.iv)},key,unb64(envelope.ciphertext))));
}
async function loadAccountKeys(password) {
  const directory=await api('keys/public'); const ring={};
  for(const [name,spki] of Object.entries(directory.public_keys)) ring[name]={publicKey:await crypto.subtle.importKey('spki',unb64(spki),{name:'RSA-OAEP',hash:'SHA-256'},true,['wrapKey'])};
  if(role==='student'||role==='counsellor'||role==='authority'){
    const {key,role:owner,account_id:keyAccount}=await api('keys/me');if(owner!==role||keyAccount!==account)throw new Error('Account key mismatch.');
    const material=await crypto.subtle.importKey('raw',enc.encode(password),'PBKDF2',false,['deriveKey']);
    const unlock=await crypto.subtle.deriveKey({name:'PBKDF2',salt:unb64(key.salt),iterations:key.iterations,hash:'SHA-256'},material,{name:'AES-GCM',length:256},false,['decrypt']);
    const raw=await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(key.iv),additionalData:enc.encode(account)},unlock,unb64(key.encrypted_private_key));
    try{ring[account].privateKey=await crypto.subtle.importKey('pkcs8',raw,{name:'RSA-OAEP',hash:'SHA-256'},false,['unwrapKey']);}finally{new Uint8Array(raw).fill(0);}
  }
  return ring;
}


let role='', account='', selectedCaseID='', token='', state={}, keys, currentCase,sessionTimer,rendering=false;
const personas={counsellor:['✧','Counsellor','Assigned care provider','Assigned case'],student:['◉','Student','Case participant','Your case'],authority:['▣','Authority','Academic support office','Support referrals'],oversight:['⌘','Oversight','Audit reviewer','Local audit'],'case-admin':['▤','Case admin','Ciphertext storage operator','Encrypted storage']};
const $=id=>document.getElementById(id);
const escape=text=>String(text??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const pretty=obj=>escape(JSON.stringify(obj,null,2));
async function api(path, data) {
  const r=await fetch('/api/'+path+(data===undefined&&['state','case','referral','referral-preview','consent-request'].includes(path)&&selectedCaseID?'?case_id='+encodeURIComponent(selectedCaseID):''),{method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(token?{'Authorization':'Bearer '+token}:{})},...(data===undefined?{}:{body:JSON.stringify(data)})});
  const value=await r.json();if(r.status===401&&token){showLogin();}if(!r.ok){const e=new Error(value.error||'Request failed');e.status=r.status;throw e;}return value;
}
function showError(error){const n=$('notice');if(!n)return; n.hidden=false;n.className='error';n.textContent=error.message||String(error);}
function tell(text){$('notice').hidden=false;$('notice').className='';$('notice').textContent=text;}
async function busy(button, fn){button.disabled=true;const original=button.textContent;button.textContent='Working securely…';try{await fn();}catch(e){showError(e);}finally{button.disabled=false;button.textContent=original;}}
async function start(){
  document.querySelector('.close').onclick=()=>$('limits').close();
  $('limits-btn').onclick=()=>$('limits').showModal();
  // Retire the previous all-persona browser vault. It is never read or imported.
  indexedDB.deleteDatabase('cryptocare-synthetic-demo-v1');
  showLogin();
}
function showLogin(){
  clearTimeout(sessionTimer);
  token='';role='';account='';selectedCaseID='';keys=undefined;currentCase=undefined;state={};
  $('page-title').textContent='Sign in to your workspace';$('identity-name').textContent='Signed out';$('identity-description').textContent='';$('avatar').textContent='C';
  $('roles').innerHTML='<a class="role-button" href="/verify.html">Verify local chain</a>';
  document.querySelector('.progress').hidden=true;
  $('workspace').innerHTML=card('Account sign in','',`<form id="login-form"><div class="field"><label for="username">Username</label><input id="username" autocomplete="username" required placeholder="Username"></div><div class="field"><label for="password">Password</label><div class="password-field"><input id="password" type="password" autocomplete="current-password" required placeholder="Password"><button class="button secondary password-toggle" type="button" id="password-toggle" aria-controls="password" aria-pressed="false" aria-label="Show password">Show</button></div></div><button class="button" type="submit">Sign in</button></form>`);
  $('password-toggle').onclick=()=>{const shown=$('password').type==='password';$('password').type=shown?'text':'password';$('password-toggle').textContent=shown?'Hide':'Show';$('password-toggle').setAttribute('aria-label',shown?'Hide password':'Show password');$('password-toggle').setAttribute('aria-pressed',String(shown));};
  $('login-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{
    let password=$('password').value;
    try{
      const session=await api('login',{username:$('username').value.trim(),password});token=session.token;role=session.role;account=session.account_id;
      keys=await loadAccountKeys(password);$('password').value='';sessionTimer=setTimeout(()=>{if(token){api('logout',{}).catch(()=>{});showLogin();tell('Presentation session ended. Sign in again.');}},60*60*1000);
      const p=personas[role];const profile=session.profile;$('identity-name').textContent=profile.name+(profile.student_number?' · '+profile.student_number:'');$('identity-description').textContent=p[1];$('avatar').textContent=profile.name.split(' ').map(x=>x[0]).slice(0,2).join('');$('page-title').textContent=p[3];
      $('roles').innerHTML=`<div class="role-button active">${escape(p[1])} workspace</div><div class="account-actions" role="group" aria-label="Workspace actions"><button class="role-button" id="refresh-btn">Refresh</button><a class="role-button" href="/verify.html">Verify</a><button class="role-button" id="logout-btn">Log out</button></div>`;
      $('logout-btn').onclick=async()=>{try{await api('logout',{});location.replace('/');}catch(err){showError(new Error('Logout could not be confirmed. Retry before leaving this shared device.'));}};
      $('refresh-btn').onclick=e=>busy(e.currentTarget,render);
      document.querySelector('.progress').hidden=false;$('notice').hidden=true;await render();
    }catch(err){if(token)try{await api('logout',{});}catch{}showLogin();throw err;}finally{password='';}
  });};
}
async function render(){
 if(rendering)return;rendering=true;$('workspace').inert=true;try{
  state=await api('state');
  if(!selectedCaseID&&state.cases.length){selectedCaseID=state.cases[0].case_id;state=await api('state');}
  document.querySelector('.progress').hidden=true;
  if(role==='counsellor'){await counsellor();await counsellorRequestInbox();}
  if(role==='student')await student();
  if(role==='authority')await authority();
  if(role==='oversight')await auditView();
  if(role==='case-admin')await storageView();
  if(['counsellor','student','authority'].includes(role)&&state.cases.length){
    const picker=document.createElement('div');picker.className='field';picker.innerHTML='<label for="case-picker">Case</label><select id="case-picker">'+state.cases.map(c=>`<option value="${escape(c.case_id)}" ${c.case_id===selectedCaseID?'selected':''}>${escape(c.student_name?c.student_name+' · '+c.student_number:c.case_id)}</option>`).join('')+(role==='counsellor'?`<option value="new" ${selectedCaseID==='new'?'selected':''}>Create case for another assigned student</option>`:'')+'</select>';
    $('workspace').prepend(picker);$('case-picker').onchange=e=>{selectedCaseID=e.target.value;render().catch(showError);};
  }
 }finally{rendering=false;$('workspace').inert=false;}
}
const aside=(title,body,items)=>`<aside class="aside-card"><div class="aside-icon">✳</div><h2>${title}</h2><p>${body}</p><div class="boundary">${items.map(([yes,text])=>`<div><span class="${yes?'':'no'}">${yes?'✓':'×'}</span>${text}</div>`).join('')}</div></aside>`;
const card=(title,tag,body)=>`<article class="card"><div class="card-head"><h3>${title}</h3>${tag?`<span class="tag">${tag}</span>`:""}</div><div class="card-body">${body}</div></article>`;
function caseContent(record){return `<div class="record-label">Student</div><p class="record-value">${escape(record.name)}</p><div class="record-label">Student ID</div><p class="record-value">${escape(record.student_id)}</p><div class="record-label">Initial case summary</div><p class="record-value">${escape(record.note)}</p>`;}
async function counsellor(){
  let body;
  if(!state.has_case){
    const directory=await api('students');
    if(!directory.students.length){$('workspace').innerHTML=card('Assigned students','','<p>No assigned students are eligible for a new case. Select an existing case above.</p>');return;}
    body=`<form id="create-form"><div class="field"><label for="student-select">STUDENT</label><select id="student-select" required>${directory.students.map(st=>`<option value="${escape(st.id)}">${escape(st.name)} · ${escape(st.student_number)}</option>`).join('')}</select></div><div class="field"><label for="note">INITIAL CASE SUMMARY</label><textarea id="note" required maxlength="2000" placeholder="Summarize why this case was opened. Add dated follow-ups in Meeting notes."></textarea></div><button class="button" type="submit">Encrypt & create case <span>↗</span></button><div class="mini-note">Student identity comes from your assigned roster. One case per student.</div></form>`;
    $('workspace').innerHTML=`<div class="columns">${card('Create a protected case','DEVICE ENCRYPTION',body)}${aside('The case stays in the care relationship.','The support office does not need a student\'s full story to offer help.',[[true,'Student and counsellor can decrypt the case.'],[false,'Authority receives no case key.'],[false,'Server receives no readable note or raw key.']])}</div>`;
    $('create-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const chosen=directory.students.find(st=>st.id===$('student-select').value);if(!chosen)throw new Error('Select an assigned student.');currentCase={name:chosen.name,student_id:chosen.student_number,note:$('note').value};const envelope=await seal(currentCase,[chosen.id,account],keys);const case_id='case_'+crypto.randomUUID().replaceAll('-','');await api('case',{case_id,student_id:chosen.id,envelope});selectedCaseID=case_id;await render();tell('Case saved privately. A referral starts only after an Authority request and your explicit consent request to this student.');});};return;
  }
  const record=await api('case');currentCase=await open(record.envelope,account,keys);
  const context=await loadProposal();const {proposal,draft}=context;
  const consent=state.consent?.granted===true;let approvedEnvelope;
  if(consent&&proposal&&!state.has_referral){approvedEnvelope=(await api('referral-preview')).envelope;const approved=await open(approvedEnvelope,account,keys);if(JSON.stringify(approved)!==JSON.stringify(draft))throw new Error('Approved referral does not match the requested draft.');}
  let referral='';
  if(state.has_referral){const r=await api('referral');const plain=await open(r.envelope,account,keys);referral=`<div class="alert">Referral delivered. Full case remains private.</div><p class="record-value">${escape(plain.request)}</p>`;}
  else if(!proposal){
    const owner=state.cases.find(c=>c.case_id===record.case_id).student_id;const incoming=(await api('authority-requests')).requests.filter(r=>r.student_id===owner);
    referral=incoming.length?`<p class="helper">Choose the Authority request for this student, then write only the information needed for its stated purpose. The student will review this exact draft before anything is released.</p><form id="ask-consent-form"><div class="field"><label for="authority-request">Authority request</label><select id="authority-request">${incoming.map(r=>`<option value="${escape(r.request_id)}">${escape(r.message)}</option>`).join('')}</select></div><div class="field"><label for="referral-draft">Response for this student</label><textarea id="referral-draft" required maxlength="2000" placeholder="Describe this student's support need without their name, ID, contact details or full case history."></textarea></div><label class="check"><input type="checkbox" id="draft-reviewed" required><span>I removed student names, IDs, contact details and unnecessary case history from this draft.</span></label><button class="button" type="submit">Ask student for consent</button></form>`:'<div class="empty-state"><h4>No Authority request for this student</h4><p>This case is private. There is no referral or consent request to act on.</p></div>';
  }else if(!consent){referral=`<div class="status-banner">Waiting for the student’s decision</div><div class="record-label">Draft sent for review</div><p class="record-value">${escape(draft.request)}</p><p class="helper">Nothing has been shared with Authority. The student can approve or leave this request unapproved.</p>`;}
  else{referral=`<div class="alert">Student consent granted.</div><form id="referral-form"><div class="field"><label for="request">Approved referral · read only</label><textarea id="request" readonly>${escape(draft.request)}</textarea></div><label class="check"><input type="checkbox" id="reviewed" required><span>I reviewed the approved text for direct and indirect identifying details.</span></label><button class="button" type="submit">Release approved referral</button><p class="mini-note">The approved content cannot be changed during release.</p></form>`;}
  const stage=state.has_referral?3:consent&&proposal?2:proposal?1:0;
  $('workspace').innerHTML=`${journey(stage)}<div class="columns"><div>${card('Assigned case','PRIVATE',`<details open><summary>View confidential case details</summary><div class="case-id">${escape(record.case_id)}</div>${caseContent(currentCase)}</details>`)}<div class="section-gap"></div>${card('Referral workflow',state.has_referral?'RELEASED':proposal?consent?'READY TO RELEASE':'AWAITING CONSENT':'NOT STARTED',referral)}</div>${aside('Your next step',state.has_referral?'The approved referral is available to Authority.':proposal?consent?'Review and release the student-approved text.':'Wait for this student’s decision.':'Use an incoming Authority request to prepare a case-specific draft.',[[true,'Only your assigned student can consent.'],[true,'Consent applies to this exact draft.'],[false,'Case details stay private.']])}</div>`;
  await notesView(record.case_id,true);
  if($('ask-consent-form'))$('ask-consent-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const request=$('referral-draft').value.trim();if(!request)throw new Error('Write a referral for this case.');reviewAnonymous(request,currentCase);const authority_request_id=$('authority-request').value;const proposal_id='proposal_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({request,authority_request_id},[state.cases.find(c=>c.case_id===record.case_id).student_id,account],keys);await api('consent-request',{case_id:record.case_id,proposal_id,authority_request_id,envelope});await render();tell('Consent request sent. Only this student and you can read the draft until release.');});};
  if($('referral-form'))$('referral-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{reviewAnonymous(draft.request,currentCase);await api('referral',{case_id:record.case_id,envelope:approvedEnvelope});await render();tell('The exact approved referral has been released to Authority.');});};
}
function reviewAnonymous(request,record){const normalized=request.toLowerCase();const identifiers=[record.name,record.student_id].filter(x=>typeof x==='string'&&x.trim().length>2);if(identifiers.some(x=>normalized.includes(x.trim().toLowerCase()))||/[\w.+-]+@[\w.-]+\.[a-z]{2,}/i.test(request))throw new Error('The draft appears to contain a name, student ID or email address. Remove direct identifiers before requesting consent. This check is limited; human privacy review is still required.');}
async function loadProposal(){const {request:proposal}=await api('consent-request');if(!proposal)return {proposal:null,draft:null};const draft=await open(proposal.envelope,account,keys);if(typeof draft.request!=='string'||!draft.request.trim()||draft.authority_request_id!==proposal.authority_request.request_id)throw new Error('Invalid consent request.');return {proposal,draft};}
function journey(stage){const labels=['Authority request','Student consent','Counsellor release','Shared with Authority'];return `<ol class="flow-steps" aria-label="Referral status">${labels.map((text,i)=>`<li class="${i<stage?'complete':i===stage?'current':''}" ${i===stage?'aria-current="step"':''}><span>${i<stage?'✓':i+1}</span>${text}</li>`).join('')}</ol>`;}
function counsellorCard(){const c=state.assigned_counsellor;return c?card('Your counsellor','ASSIGNED',`<div class="care-contact"><div class="avatar">${escape(c.name.split(' ').slice(1).map(x=>x[0]).join(''))}</div><div><strong>${escape(c.name)}</strong><p>Your assigned care provider</p></div></div><p class="helper">Your case and session notes are shared only with you and this counsellor. Authority receives case information only through the approved response process.</p>`):'';}
async function student(){
  const contact=counsellorCard();
  if(!state.has_case){$('workspace').innerHTML=contact+'<div class="section-gap"></div>'+card('Your case','NOT STARTED','<div class="empty-state"><h4>No case yet</h4><p>Your assigned counsellor has not created a case for you. There is no consent request to review.</p></div>');return;}
  const record=await api('case');const plain=await open(record.envelope,account,keys);const {proposal,draft}=await loadProposal();const granted=state.consent?.granted===true;
  const consent=state.has_referral?'<div class="alert">Your approved referral has been released. Already disclosed information cannot be recalled.</div>':!proposal?'<div class="empty-state"><h4>No consent request</h4><p>Your counsellor has not asked to share anything. Your case remains private, and there is nothing to approve.</p></div>':`<p class="helper">Authority has requested information about you and already knows your identity. Your counsellor asks permission to share the response below. Review the text carefully: it should exclude your name, student ID, contact details and full case history.</p><div class="request-context"><div class="record-label">Authority’s request to your counsellor</div><p>${escape(proposal.authority_request.message)}</p></div><div class="record-label">Exact referral you are being asked to approve</div><p class="record-value consent-preview">${escape(draft.request)}</p><button class="button ${granted?'secondary':''}" id="consent-btn">${granted?'Revoke consent before referral release':'Approve this referral'}</button><p class="mini-note">${granted?'Approved, awaiting release. You can still revoke.':'Approval is optional. Nothing is shared unless you approve and your counsellor releases it.'}</p>`;
  $('workspace').innerHTML=`${journey(state.has_referral?3:granted&&proposal?2:proposal?1:0)}<div class="columns"><div>${card('Sharing requests',proposal?granted?'APPROVED':'YOUR DECISION':'NONE',consent)}<div class="section-gap"></div>${card('Your case','PRIVATE',`<details open><summary>View your confidential case</summary><div class="case-id">${escape(record.case_id)}</div>${caseContent(plain)}</details>`)}</div><aside>${contact}</aside></div>`;
  await notesView(record.case_id,false);
  if($('consent-btn'))$('consent-btn').onclick=e=>busy(e.currentTarget,async()=>{const counsellorID=state.cases.find(c=>c.case_id===record.case_id).counsellor_id;if(!granted)reviewAnonymous(draft.request,plain);const envelope=granted?undefined:await seal(draft,['authority',counsellorID],keys);await api('consent',{case_id:record.case_id,proposal_id:proposal.proposal_id,granted:!granted,envelope});await render();tell(granted?'Consent revoked. Nothing has been released.':'Approved. Your counsellor can now review and release this exact referral.');});
}

function validSessionDate(value){
  return /^\d{4}-\d{2}-\d{2}$/.test(value)&&!Number.isNaN(Date.parse(value+'T00:00:00Z'))&&new Date(value+'T00:00:00Z').toISOString().slice(0,10)===value;
}
async function notesView(caseID,canWrite){
  const result=await api('notes?case_id='+encodeURIComponent(caseID));
  const notes=await Promise.all(result.notes.map(async(record,index)=>({index,...await open(record.envelope,account,keys)})));
  for(const n of notes)if(!validSessionDate(n.date)||typeof n.text!=='string')throw new Error('Invalid decrypted note format.');
  notes.sort((a,b)=>b.date.localeCompare(a.date)||a.index-b.index);
  let previous='';
  const rows=notes.map(n=>{const heading=n.date!==previous?`<h4 class="note-date">${escape(new Date(n.date+'T12:00:00').toLocaleDateString(undefined,{day:'2-digit',month:'short',year:'numeric'}))}</h4>`:'';previous=n.date;return heading+`<p class="session-note">${escape(n.text)}</p>`;}).join('')||'<p class="empty">No meeting notes yet.</p>';
  const today=new Date();const localDate=[today.getFullYear(),String(today.getMonth()+1).padStart(2,'0'),String(today.getDate()).padStart(2,'0')].join('-');
  const form=canWrite?`<form id="session-note-form"><div class="field"><label for="session-date">MEETING DATE</label><input type="date" id="session-date" required value="${localDate}"></div><div class="field"><label for="session-text">MEETING NOTE</label><textarea id="session-text" required maxlength="4000" placeholder="Add a confidential meeting note"></textarea></div><button class="button" type="submit">Encrypt & append note</button><p class="mini-note">Append-only. Student and counsellor can read. Session dates are encrypted.</p></form>`:'';
  const area=document.createElement('section');area.className='notes-area';area.innerHTML=card('Meeting notes','PRIVATE',`<p class="helper">Dated follow-ups after each meeting. You and the assigned counsellor can read these; Authority cannot access them.</p>`+rows+form);$('workspace').append(area);
  if(canWrite)$('session-note-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const date=$('session-date').value,text=$('session-text').value.trim();if(!validSessionDate(date))throw new Error('Choose a valid session date.');if(!text)throw new Error('Enter a session note.');const note_id='note_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({date,text},[state.cases.find(c=>c.case_id===caseID).student_id,account],keys);await api('notes',{case_id:caseID,note_id,envelope});await render();tell('Encrypted session note appended.');});};
}
async function authority(){
  let content;
  if(!state.has_referral)content='<div class="locked"><div class="lock-icon">▣</div><h2>No referral, no access.</h2><p>No approved referral has been shared with this office.</p><button class="button secondary" id="probe">Try to open the full case</button><div id="probe-result"></div></div>';
  else {const record=await api('referral');const plain=await open(record.envelope,account,keys);const known=state.cases.find(c=>c.case_id===record.case_id);const source=(await api('authority-requests')).requests.find(r=>r.request_id===record.authority_request_id);content=`${known?.student_name?`<div class="record-label">Response for</div><p id="response-student" class="record-value">${escape(known.student_name)} · ${escape(known.student_number)}</p>`:''}<div class="case-id">${escape(record.case_id)}</div>${source?`<div class="request-context"><div class="record-label">Request being answered</div><p>${escape(source.message)}</p></div>`:''}<div class="record-label">Approved response</div><p id="released-response" class="record-value">${escape(plain.request)}</p><details class="technical"><summary>Technical access check</summary><button class="button secondary" id="probe">Try to open the full case</button><div id="probe-result"></div></details><p class="mini-note">Respond through the counsellor using the case ID.</p>`;}
  $('workspace').innerHTML=`<div class="columns">${card('Support office inbox','REFERRAL ONLY',content)}${aside('Enough to help. Less to expose.','Authority access is deliberately narrow. The case remains in the care relationship.',[[true,'Approved response, only after release.'],[true,'The requested student is identified to your office.'],[false,'No full case or meeting notes.'],[false,'No access to confidential case or note keys.']])}</div>`;
  await authorityRequestForm();
  $('probe').onclick=e=>busy(e.currentTarget,async()=>{try{await api('case');throw new Error('Unexpected full-case access. Stop the demo and report this failure.');}catch(error){if(error.status!==403)throw error;$('probe-result').innerHTML='<div class="alert" style="margin-top:18px">✓ Server returned HTTP 403. Authority cannot retrieve the full case envelope. Independent key-recipient tests also check this boundary.</div>';}});
}
async function authorityRequestForm(){
  const [{requests},{students:roster}]=await Promise.all([api('authority-requests'),api('authority-students')]);
  const area=document.createElement('section');area.className='request-composer';area.innerHTML=card('Request information about a student','START HERE',`<p class="helper">Select the student and state the purpose. The request goes to that student's assigned counsellor. This identifies the student to your office; confidential case details and meeting notes stay private unless a specific response is approved and released.</p><form id="authority-request-form"><div class="field"><label for="request-student">Student</label><select id="request-student" required><option value="">Select a student</option>${roster.map(st=>`<option value="${escape(st.id)}">${escape(st.student_number)} · ${escape(st.name)}</option>`).join('')}</select></div><div class="request-routing" id="request-routing" role="status">Select a student to see the assigned counsellor.</div><div class="field"><label for="authority-message">Purpose and information requested</label><textarea id="authority-message" required maxlength="1000" placeholder="Explain why you need a response and the minimum information required. Do not request the full confidential case or meeting notes."></textarea></div><button class="button" type="submit">Send request to counsellor</button></form>${requests.length?`<details class="sent-requests"><summary>Sent requests (${requests.length})</summary>${requests.map(r=>{const st=roster.find(x=>x.id===r.student_id);return `<div class="request-context"><strong>${escape(st?st.student_number+' · '+st.name:'Legacy general request — cannot authorize new sharing')}</strong><p>${escape(r.message)}</p></div>`;}).join('')}</details>`:''}`);$('workspace').prepend(area);
 $('request-student').onchange=()=>{const st=roster.find(x=>x.id===$('request-student').value);$('request-routing').textContent=st?'Routes to '+st.counsellor.name+' · assigned counsellor':'Select a student to see the assigned counsellor.';};
 $('authority-request-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const message=$('authority-message').value.trim(),student_id=$('request-student').value;if(!message||!student_id)throw new Error('Select a student and enter the purpose.');await api('authority-requests',{request_id:'request_'+crypto.randomUUID().replaceAll('-',''),student_id,message});await render();tell('Request sent to this student’s assigned counsellor. It does not grant access to confidential case details.');});};
}
async function counsellorRequestInbox(){
 const {requests}=await api('authority-requests');const targeted=requests.filter(r=>r.student_id);if(!targeted.length)return;
 const profile=id=>{const c=state.cases.find(c=>c.student_id===id);return c?c.student_name+' · '+c.student_number:id;};
 const roster=(await api('students')).students;const label=id=>{const st=roster.find(x=>x.id===id);return st?st.name+' · '+st.student_number:profile(id);};
 const inbox=document.createElement('section');inbox.className='request-inbox';inbox.innerHTML=card('Incoming Authority requests',String(targeted.length),targeted.map(r=>{const c=state.cases.find(c=>c.student_id===r.student_id);return `<div class="request-context"><strong>${escape(label(r.student_id))}</strong><p>${escape(r.message)}</p><button class="button secondary" type="button" data-request-student="${escape(r.student_id)}">${c?'Open this student’s case':'Create this student’s case'}</button></div>`;}).join(''));$('workspace').prepend(inbox);
 inbox.querySelectorAll('[data-request-student]').forEach(button=>button.onclick=async()=>{try{const id=button.dataset.requestStudent,c=state.cases.find(c=>c.student_id===id);selectedCaseID=c?c.case_id:'new';await render();if(!c&&$('student-select')){$('student-select').value=id;$('note').focus();}}catch(error){showError(error);}});
}
async function auditView(){
  const data=await api('audit');const good=data.integrity.valid;
  const timeline=data.events.length?`<div class="timeline">${data.events.map((event,index)=>`<div class="event"><b>${index+1}. ${escape(event.event_type.toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase()))}</b><small>${escape(event.actor_role)} · ${escape(new Date(event.timestamp).toLocaleString())}</small><div class="case-id">Current ${escape(event.event_hash?.slice(0,12))} · Previous ${escape(event.previous_hash?.slice(0,12))}</div><details><summary>Full hashes</summary><div class="code">Event ${escape(event.event_hash)}\nPrevious ${escape(event.previous_hash)}\nRecord ${escape(event.ciphertext_hash||'No ciphertext change')}</div></details></div>`).join('')}</div>`:'<p class="empty">No audit events yet. Create the synthetic case to begin.</p>';
  $('workspace').innerHTML=`<div class="columns">${card('Local audit history','LOCAL HASH CHAIN',`<div class="case-id">${escape(data.events[0]?.case_id||'No case')}</div>${timeline}`)}<aside class="aside-card audit-integrity"><p class="eyebrow">CIPHERTEXT INTEGRITY</p><div class="integrity-big ${good?'':'bad'}">${good?'Hashes match.':'Mismatch detected.'}</div><p>${good?'Stored records match their recorded hashes.':'At least one stored record or audit link changed.'}</p><p>Server-reported local check. An administrator can rewrite both records and audit history.</p><details><summary>Technical checks</summary><div class="code">${pretty(data.integrity.checks)}</div><p>Local hash chain, not Fabric or external anchoring.</p></details><button class="button secondary" id="recheck">Recheck integrity</button></aside></div>`;
  $('recheck').onclick=()=>auditView().catch(showError);
}
async function storageView(){
  const data=await api('storage');
  $('workspace').innerHTML=`<div class="columns">${card('Off-chain storage inspection','CIPHERTEXT ONLY',`<p class="helper">Encrypted records held by the server. Only authorized accounts can fetch their own password-encrypted key fixture.</p><pre class="code" style="max-height:470px">${pretty(data)}</pre>`)}${aside('The server stores locked records.','No raw AES keys, RSA private keys, synthetic name or readable counselling note should appear in this storage response.',[[true,'Random case ID and encrypted bytes.'],[true,'Wrapped keys, not raw keys.'],[false,'No readable case or referral content.']])}</div>`;
}

if (typeof document !== 'undefined') start().catch(showError);

if(typeof document!=='undefined'){window.addEventListener('pagehide',()=>{token='';role='';account='';selectedCaseID='';keys=undefined;currentCase=undefined;state={};$('workspace').replaceChildren();});}
