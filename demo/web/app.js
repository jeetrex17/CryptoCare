import {saveSession,readSession,clearSession} from '/session.js';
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


let caseSearch='', role='', account='', selectedCaseID='', token='', state={}, keys, currentCase,sessionTimer,rendering=false,allowPageLeave=false,pendingNavigation,route='',profile;
const formSnapshots=new WeakMap();
const personas={counsellor:['✧','Counsellor','Assigned care provider','Assigned case'],student:['◉','Student','Case participant','Your case'],authority:['▣','Authority','Academic support office','Support referrals'],oversight:['⌘','Oversight','Audit reviewer','Local audit'],'case-admin':['▤','Case admin','Ciphertext storage operator','Encrypted storage']};
const $=id=>document.getElementById(id);
const escape=text=>String(text??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const pretty=obj=>escape(JSON.stringify(obj,null,2));
async function api(path, data) {
  const r=await fetch('/api/'+path+(data===undefined&&['state','case','referral','referral-preview','consent-request'].includes(path)&&selectedCaseID?'?case_id='+encodeURIComponent(selectedCaseID):''),{method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(token?{'Authorization':'Bearer '+token}:{})},...(data===undefined?{}:{body:JSON.stringify(data)})});
  const value=await r.json();if(r.status===401&&token){showLogin();}if(!r.ok){const e=new Error(value.error||'Request failed');e.status=r.status;throw e;}return value;
}
function showError(error){const n=$('notice');if(!n)return; n.hidden=false;n.className='error';n.setAttribute('role','alert');n.textContent=error.message||String(error);}
function tell(text){$('notice').hidden=false;$('notice').className='';$('notice').setAttribute('role','status');$('notice').textContent=text;}
async function busy(button,fn){
 const formID=button.closest('form')?.id,meetingDate=formID==='session-note-form'?$('session-date').value:null;
 button.disabled=true;const original=button.textContent;button.textContent=formID==='login-form'?'Signing in…':'Working…';button.setAttribute('aria-busy','true');let saved=false;
 try{await fn();saved=true;}catch(error){showError(error);}finally{button.disabled=false;button.textContent=original;button.removeAttribute('aria-busy');
  if(saved&&!button.isConnected&&document.body.dataset.mode==='workspace'){
   if(formID==='session-note-form'&&$('session-text')){$('session-date').value=meetingDate;snapshotForms();$('session-text').focus();}
   else if(formID==='authority-request-form'&&$('request-student'))$('request-student').focus();
   else if(formID==='login-form')$('page-title').focus();
   else if(document.activeElement===document.body)$('workspace').focus({preventScroll:true});
  }
 }
}
async function start(){
  document.querySelector('.close').onclick=()=>$('limits').close();
  $('limits-btn').onclick=()=>$('limits').showModal();
 $('keep-editing').onclick=()=>{$('discard-dialog').close();pendingNavigation=undefined;};
 $('discard-changes').onclick=()=>{const action=pendingNavigation;pendingNavigation=undefined;$('discard-dialog').close();action?.();};
 $('discard-dialog').addEventListener('cancel',()=>{pendingNavigation=undefined;});
 window.addEventListener('beforeunload',e=>{if(token&&!allowPageLeave&&hasUnsavedChanges()){e.preventDefault();e.returnValue='';}});
  // Retire the previous all-persona browser vault. It is never read or imported.
  indexedDB.deleteDatabase('cryptocare-synthetic-demo-v1');
  document.querySelector('.brand').onclick=e=>{if(token){e.preventDefault();go(defaultRoute());}};
  document.addEventListener('click',e=>{const link=e.target.closest('a[data-route]');if(link&&!e.ctrlKey&&!e.metaKey&&!e.shiftKey&&e.button===0){e.preventDefault();go(link.dataset.route);}});
  window.addEventListener('popstate',()=>{if(!token)return;const next=location.hash.slice(1);history.replaceState(null,'','#'+route);navigate(async()=>{route=validRoute(next);history.replaceState(null,'','#'+route);await render();focusPage();});});
  document.body.dataset.mode='loading';$('page-title').textContent='Opening your workspace…';
  try{const saved=await readSession();if(saved){token=saved.token;const session=await api('session');if(session.account_id!==saved.account||session.role!==saved.role)throw new Error('Session account mismatch.');keys=saved.keys;role=session.role;account=session.account_id;profile=session.profile;const privateKey=keys[account]?.privateKey;if(['student','counsellor','authority'].includes(role)&&(!privateKey||privateKey.extractable))throw new Error('Session key unavailable.');activate(session,saved.expires);route=validRoute(location.hash.slice(1));history.replaceState(null,'','#'+route);await render();return;}}catch{await clearSession().catch(()=>{});}
  showLogin();
}
function showLogin(username=''){
 clearSession().catch(()=>{});route='';profile=undefined;caseSearch='';
 document.body.dataset.mode='login';allowPageLeave=false;pendingNavigation=undefined;if($('discard-dialog').open)$('discard-dialog').close();$('notice').hidden=true;
  clearTimeout(sessionTimer);
  token='';role='';account='';selectedCaseID='';keys=undefined;currentCase=undefined;state={};
  $('page-title').textContent='Sign in.';$('page-subtitle').textContent='Your account. Your care workspace.';$('identity-name').textContent='Signed out';$('identity-description').textContent='';$('avatar').textContent='C';
  $('roles').replaceChildren();
  document.querySelector('.progress').hidden=true;
  $('workspace').innerHTML=`<article class="card access-card"><div class="access-heading"><span class="micro-label">Account access</span><span class="access-status" id="access-status" aria-hidden="true"><i></i><i></i></span></div><div class="card-body"><form id="login-form"><div class="field"><label for="username">Username</label><input id="username" autocomplete="username" autocapitalize="none" spellcheck="false" required placeholder="Your assigned username"></div><div class="field password-section"><label for="password">Password</label><div class="password-field"><input id="password" type="password" autocomplete="current-password" required placeholder="Your password"><button class="button secondary password-toggle" type="button" id="password-toggle" aria-controls="password" aria-pressed="false" aria-label="Show password">Show</button></div><p id="caps-lock" class="field-hint" hidden>Caps Lock is on.</p></div><button class="button sign-in-button" type="submit">Sign in <span aria-hidden="true">↗</span></button></form></div><div class="access-receipt"><span class="receipt-marker" aria-hidden="true">↳</span><span id="access-hint" aria-live="polite">Enter your account to begin.</span><kbd>Enter ↵</kbd></div></article>`;
  $('username').value=typeof username==='string'?username:'';
  const updateAccess=()=>{const entered=Boolean($('username').value.trim()),passwordEntered=Boolean($('password').value);$('access-status').dataset.account=String(entered);$('access-status').dataset.password=String(passwordEntered);const next=!entered?'Enter your account to begin.':!passwordEntered?'Account entered. Add your password.':'Ready. Press Enter to sign in.';if($('access-hint').textContent!==next)$('access-hint').textContent=next;};
  $('username').oninput=updateAccess;$('password').oninput=updateAccess;updateAccess();
  $('password').addEventListener('keydown',e=>{$('caps-lock').hidden=!e.getModifierState('CapsLock');});$('password').addEventListener('keyup',e=>{$('caps-lock').hidden=!e.getModifierState('CapsLock');});$('password').addEventListener('blur',()=>{$('caps-lock').hidden=true;});
  $('password-toggle').onclick=e=>{const field=$('password'),start=field.selectionStart,end=field.selectionEnd,shown=field.type==='password';field.type=shown?'text':'password';$('password-toggle').textContent=shown?'Hide':'Show';$('password-toggle').setAttribute('aria-label',shown?'Hide password':'Show password');$('password-toggle').setAttribute('aria-pressed',String(shown));if(e.detail>0){field.focus({preventScroll:true});field.setSelectionRange(start,end);}};
  $('login-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{
    let password=$('password').value;const attemptedUsername=$('username').value.trim();
    try{
      const session=await api('login',{username:attemptedUsername,password});token=session.token;role=session.role;account=session.account_id;
      keys=await loadAccountKeys(password);$('password').value='';const expires=await saveSession(session,keys);activate(session,expires);route=validRoute(location.hash.slice(1));history.replaceState(null,'','#'+route);$('notice').hidden=true;await render();
    }catch(err){if(token)try{await api('logout',{});}catch{}showLogin(attemptedUsername);if(attemptedUsername)$('password').focus();throw err;}finally{password='';}
  });};
}
function formValue(form){return JSON.stringify([...form.querySelectorAll('input,textarea,select')].filter(el=>!el.readOnly).map(el=>[el.id,el.type==='checkbox'?el.checked:el.value]));}
function snapshotForms(){document.querySelectorAll('#workspace form').forEach(form=>formSnapshots.set(form,formValue(form)));}
function hasUnsavedChanges(){if(!token)return false;return [...document.querySelectorAll('#workspace form')].some(form=>formSnapshots.has(form)&&[...form.querySelectorAll('textarea:not([readonly])')].some(el=>el.getClientRects().length&&el.value.trim())&&formSnapshots.get(form)!==formValue(form));}
async function performNavigation(action){$('notice').hidden=true;try{await action();if(document.activeElement===document.body&&document.body.dataset.mode==='workspace')$('workspace').focus({preventScroll:true});}catch(error){showError(error);}}
function navigate(action){if(rendering)return;if(!hasUnsavedChanges())return performNavigation(action);pendingNavigation=()=>performNavigation(action);$('discard-dialog').showModal();}
const navItems={counsellor:[['/cases','Students & cases']],student:[['/my-case','My case'],['/my-notes','Meeting notes'],['/sharing','Sharing requests']],authority:[['/referrals','Anonymous referrals']],oversight:[['/audit','Integrity check'],['/audit/events','Event history']],'case-admin':[['/storage','Storage overview'],['/storage/records','Encrypted records']]};
const defaultRoute=()=>navItems[role]?.[0][0]||'';
function validRoute(value){const path=value?.split('?')[0];if(navItems[role]?.some(([p])=>p===path)||role==='counsellor'&&(/^\/case\/case_[0-9a-f]{32}\/(overview|notes|sharing)$/.test(path)||path==='/cases/new')||role==='authority'&&/^\/responses\/case_[0-9a-f]{32}$/.test(path))return path;return defaultRoute();}
const link=(path,text,cls='button secondary')=>`<a class="${cls}" data-route="${escape(path)}" href="#${escape(path)}">${text}</a>`;
function focusPage(){window.scrollTo(0,0);$('page-title').focus({preventScroll:true});}
function activate(session,expires){
 role=session.role;account=session.account_id;profile=session.profile;document.body.dataset.mode='workspace';
 $('identity-name').textContent=profile.name+(profile.student_number?' · '+profile.student_number:'');$('identity-description').textContent=personas[role][1];$('avatar').textContent=profile.name.split(' ').map(x=>x[0]).slice(0,2).join('');
 clearTimeout(sessionTimer);sessionTimer=setTimeout(()=>{if(token){api('logout',{}).catch(()=>{});showLogin();tell('Session ended. Sign in again.');}},Math.max(0,expires-Date.now()));
}
const navDescriptions={'/cases':'Your assigned students','/my-case':'Your care summary','/my-notes':'Notes from your meetings','/sharing':'Review what may be shared','/referrals':'Released support referrals','/audit':'Check record integrity','/audit/events':'Browse committed activity','/storage':'Record counts and access','/storage/records':'Inspect stored ciphertext'};
const navSymbols={'/cases':'▦','/my-case':'▤','/my-notes':'≡','/sharing':'↗','/referrals':'▥','/audit':'✓','/audit/events':'≡','/storage':'▦','/storage/records':'▤'};
function navigation(){
 $('roles').innerHTML=`<p class="nav-caption">${escape(personas[role][1])} workspace</p><div class="page-links">${navItems[role].map(([path,label])=>`<a class="role-button${route===path||path==='/cases'&&route.startsWith('/case/')?' active':''}" aria-label="${escape(label)}" data-route="${path}" href="#${path}"><span class="nav-symbol" aria-hidden="true">${navSymbols[path]}</span><span><strong>${label}</strong><small>${navDescriptions[path]}</small></span></a>`).join('')}</div><div class="account-actions" role="group" aria-label="Workspace actions"><a class="role-button" href="/verify.html" target="_blank" rel="noopener" aria-label="Verify audit (opens in a new tab)"><span aria-hidden="true">✓</span><span class="verify-label">Verify<span class="verify-long"> ledger</span></span><span aria-hidden="true">↗</span></a><button class="role-button" id="logout-btn"><span aria-hidden="true">↪</span>Log out</button></div>`;
 document.querySelectorAll('.page-links .active').forEach(el=>el.setAttribute('aria-current','page'));
 $('logout-btn').onclick=()=>navigate(async()=>{try{await api('logout',{});await clearSession();allowPageLeave=true;location.replace('/');}catch{showError(new Error('Logout could not be confirmed. Retry before leaving this device.'));}});
}
function breadcrumbs(){
 const parts=route.split('/'),items=[];
 if(role==='counsellor'&&route!=='/cases')items.push(link('/cases','All students','breadcrumb-link'));
 else if(role==='authority'&&parts[1]==='responses')items.push(link('/referrals','All referrals','breadcrumb-link'));
 else items.push(`<span>${escape(personas[role][1])} workspace</span>`);
 if(parts[1]==='case'&&state.has_case){const c=state.cases.find(c=>c.case_id===selectedCaseID);if(c)items.push(`<span>${escape(c.student_name)}</span>`);}
 items.push(`<span aria-current="page">${escape($('page-title').textContent)}</span>`);
 document.querySelector('.breadcrumb').innerHTML=`<ol>${items.map(x=>`<li>${x}</li>`).join('')}</ol>`;
}

async function go(path){return navigate(async()=>{route=validRoute(path);history.pushState(null,'','#'+route);await render();focusPage();});}
async function render(){
 if(rendering)return;rendering=true;$('workspace').inert=true;$('workspace').setAttribute('aria-busy','true');try{
  route=validRoute(route||location.hash.slice(1));const parts=route.split('/');
  if(parts[1]==='case'||parts[1]==='responses')selectedCaseID=parts[2];else if(route==='/cases/new')selectedCaseID='new';else selectedCaseID='';
  state=await api('state');if(role==='student'&&state.cases.length){selectedCaseID=state.cases[0].case_id;state=await api('state');}
  navigation();$('workspace').replaceChildren();$('page-subtitle').textContent=({'/cases/new':'Choose one of your assigned students and add a private case summary.','/my-case':'Your care summary, shared only with you and your counsellor.','/my-notes':'Read the notes your counsellor has added after each meeting.','/sharing':'Review a referral and decide whether it can be shared.','/audit':'Confirm that encrypted records match their committed history.','/audit/events':'Browse the verified activity recorded on Fabric.','/storage':'An overview of encrypted records and their access boundaries.','/storage/records':'Inspect encrypted storage. This account cannot read case content.'})[route]||'';
  const titles={'/cases':'Students & cases','/cases/new':'Create a case','/referrals':'Anonymous referrals','/my-case':'My case','/my-notes':'Meeting notes','/sharing':'Sharing requests','/audit':'Integrity check','/audit/events':'Event history','/storage':'Storage overview','/storage/records':'Encrypted records'};
  $('page-title').textContent=titles[route]|| (parts[1]==='responses'?'Released response':parts[3]==='notes'?'Meeting notes':parts[3]==='sharing'?'Sharing request':'Case overview');
  if(role==='counsellor'){
   if(route==='/cases')await caseDirectory();else if(route==='/cases/new')await counsellor();
   else if(!state.has_case)$('workspace').innerHTML=card('Case unavailable','',empty('This case is unavailable','Choose a student assigned to you from Students & cases.'));
   else {await counsellor();const context=state.cases.find(c=>c.case_id===selectedCaseID);const toolbar=document.createElement('div');toolbar.className='case-context';toolbar.innerHTML=`<strong>${escape(context.student_name)} <span>${escape(context.student_number)}</span></strong><nav class="section-nav" aria-label="Case sections">${['overview','notes','sharing'].map(v=>{const title=v==='overview'?'Overview':v==='notes'?'Meeting notes':'Sharing',hint=v==='overview'?'Summary & background':v==='notes'?'Dated meeting records':'Consent & referrals';return `<a href="#/case/${selectedCaseID}/${v}" data-route="/case/${selectedCaseID}/${v}" class="section-link ${parts[3]===v?'active':''}" aria-label="${title}"><strong>${title}</strong><small>${hint}</small></a>`;}).join('')}</nav>`;$('workspace').prepend(toolbar);}
  }
  if(role==='student')await student();
  if(role==='authority'){if(route==='/referrals')await requestDirectory();else await authority();}
  if(role==='oversight'){await auditView();if(route==='/audit')$('workspace').querySelector('.card')?.remove();else $('workspace').querySelector('.audit-integrity')?.remove();}
  if(role==='case-admin'){await storageView();if(route==='/storage')$('workspace').querySelector('details')?.remove();else $('workspace').querySelector('.storage-counts')?.remove();}
  breadcrumbs();document.querySelectorAll('.section-nav .active').forEach(el=>el.setAttribute('aria-current','page'));snapshotForms();document.title=$('page-title').textContent+' | CryptoCare';
 }finally{rendering=false;$('workspace').inert=false;$('workspace').setAttribute('aria-busy','false');}
}
function empty(title,text){return `<div class="empty-state"><h3>${title}</h3><p>${text}</p></div>`;}
async function caseDirectory(){
 const {students:eligible}=await api('students');$('page-subtitle').textContent='Find a student, open their case, then choose meeting notes or sharing.';
 $('workspace').innerHTML=card('Your assigned students',`${state.cases.length} ${state.cases.length===1?'case':'cases'}`,`<div class="directory-tools"><div class="search-field"><label for="case-search">Find a student</label><input type="search" id="case-search" autocomplete="off" placeholder="Search by name or student ID" value="${escape(caseSearch)}" aria-controls="case-results"></div>${link('/cases/new','+ New case','button')}</div><p id="search-count" class="result-count" role="status"></p><div id="case-results" class="task-list"></div>`)+(eligible.length?`<p class="mini-note">${eligible.length} assigned student${eligible.length===1?'':'s'} ${eligible.length===1?'does':'do'} not have a case yet. Choose <strong>+ New case</strong> to get started.</p>`:'');
 const draw=()=>{const query=$('case-search').value.trim().toLowerCase();caseSearch=$('case-search').value;const found=state.cases.filter(c=>[c.student_name,c.student_number].some(x=>x.toLowerCase().includes(query)));$('search-count').textContent=`${found.length} of ${state.cases.length} cases`;$('case-results').innerHTML=found.length?found.map(c=>`<div class="task-row"><div class="student-row"><span class="student-avatar" aria-hidden="true">${escape(c.student_name.split(' ').map(n=>n[0]).slice(0,2).join(''))}</span><div><strong>${link('/case/'+c.case_id+'/overview',escape(c.student_name),'record-link')}</strong><p>${escape(c.student_number)}</p></div></div>${link('/case/'+c.case_id+'/overview','Open case')}</div>`).join(''):query?empty('No matching students','Try another name or student ID.')+`<button class="text-button" id="clear-search" type="button">Clear search</button>`:empty('No cases yet','Create a case for one of your assigned students.');if($('clear-search'))$('clear-search').onclick=()=>{$('case-search').value='';draw();$('case-search').focus();};};
 $('case-search').oninput=draw;draw();
}

async function requestDirectory(){
 $('page-subtitle').textContent='Only student-approved referrals released by a counsellor appear here.';
 $('workspace').innerHTML=card('Released referrals',String(state.cases.length),state.cases.length?'<div class="task-list">'+state.cases.map(c=>`<div class="task-row"><div><strong>Confidential support referral</strong><p class="case-id">Reference · ${escape(c.case_id)}</p></div>${link('/responses/'+c.case_id,'Read referral')}</div>`).join('')+'</div>':empty('No referrals yet','A counsellor can prepare a referral, obtain the student’s consent and release it here. Student identities, pending drafts and case notes are not available to this office.'));
}
function validateAnonymousReferral(text){
 const value=text.toLowerCase();
 const names=state.cases.flatMap(c=>(c.student_name||'').split(/\s+/)).filter(n=>n.length>2);
 if(/stu[- ]?\d+/i.test(text)||/[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}/i.test(text)||/(?:\+?\d[\d ()-]{7,}\d)/.test(text)||names.some(n=>new RegExp('\\b'+n.toLowerCase()+'\\b','i').test(value)))throw new Error('Remove the student’s name, student ID and contact details. Describe only the support need.');
}
const aside=(title,body,items)=>`<aside class="context-note"><h3>${title}</h3><p>${body}</p><ul>${items.map(([yes,text])=>`<li>${text}</li>`).join('')}</ul></aside>`;
const card=(title,tag,body)=>`<article class="card"><div class="card-head"><h2>${title}</h2>${tag?`<span class="tag">${tag}</span>`:""}</div><div class="card-body">${body}</div></article>`;
function caseContent(record){return `<div class="record-label">Student</div><p class="record-value">${escape(record.name)}</p><div class="record-label">Student ID</div><p class="record-value">${escape(record.student_id)}</p><div class="record-label">Initial case summary</div><p class="record-value">${escape(record.note)}</p>`;}
async function counsellor(){
  state.displayed_request_ids=[];let body;
  if(!state.has_case){
    const directory=await api('students');
    if(!directory.students.length){$('workspace').innerHTML=card('Assigned students','',empty('Every assigned student has a case','Return to Students & cases to open an existing case.')+link('/cases','Back to students'));return;}
    body=`<form id="create-form"><div class="field"><label for="student-select">Student</label><select id="student-select" required>${directory.students.map(st=>`<option value="${escape(st.id)}">${escape(st.name)} · ${escape(st.student_number)}</option>`).join('')}</select></div><div class="field"><label for="note">Initial case summary</label><textarea id="note" required maxlength="2000" placeholder="Summarize why this case was opened. Add dated follow-ups in Meeting notes."></textarea></div><button class="button" type="submit">Create case <span aria-hidden="true">↗</span></button><div class="mini-note">Student identity comes from your assigned roster. One case per student.</div></form>`;
    $('workspace').innerHTML=`<div class="columns">${card('Create a case','PRIVATE',body)}${aside('The case stays in the care relationship.','The support office does not need a student\'s full story to offer help.',[[true,'Student and counsellor can decrypt the case.'],[false,'Authority receives no case key.'],[false,'Server receives no readable note or raw key.']])}</div>`;
    $('create-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const chosen=directory.students.find(st=>st.id===$('student-select').value);if(!chosen)throw new Error('Select an assigned student.');const note=$('note').value.trim();if(!note)throw new Error('Enter an initial case summary.');currentCase={name:chosen.name,student_id:chosen.student_number,note};const envelope=await seal(currentCase,[chosen.id,account],keys);const case_id='case_'+crypto.randomUUID().replaceAll('-','');await api('case',{case_id,student_id:chosen.id,envelope});selectedCaseID=case_id;route='/case/'+case_id+'/overview';history.pushState(null,'','#'+route);await render();tell('Case saved privately. You can prepare an anonymous referral and ask this student for consent when support is needed.');});};return;
  }
  const record=await api('case');currentCase=await open(record.envelope,account,keys);
  const section=route.split('/')[3];
  if(section==='notes'){await notesView(record.case_id,true);return;}
  if(section==='overview'){$('workspace').innerHTML=card('Confidential case','PRIVATE',caseContent(currentCase)+`<div class="next-actions"><h3>What would you like to do?</h3>${link('/case/'+record.case_id+'/notes','Add a meeting note')}${link('/case/'+record.case_id+'/sharing','Manage referral')}</div><details class="record-reference"><summary>Record reference</summary><p class="case-id">${escape(record.case_id)}</p></details>`);return;}

  const context=await loadProposal();const {proposal,draft}=context;
  const consent=state.consent?.granted===true;let approvedEnvelope;
  if(consent&&proposal&&!proposal.legacy_identity_request&&!state.has_referral){approvedEnvelope=(await api('referral-preview')).envelope;const approved=await open(approvedEnvelope,account,keys);if(JSON.stringify(approved)!==JSON.stringify(draft))throw new Error('Approved referral does not match the requested draft.');}
  let referral='';
  if(state.has_referral){const r=await api('referral');const plain=await open(r.envelope,account,keys);referral=`<div class="alert">Referral delivered. Full case remains private.</div><p class="record-value">${escape(plain.request)}</p>`;}
  else if(!proposal){
    referral=`<p class="helper">Start a private support referral when a student needs help from Authority. Describe the concern and requested support without the student's name, student ID, contact details or identifying circumstances.</p><form id="ask-consent-form"><div class="field"><label for="referral-draft">Anonymous referral</label><textarea id="referral-draft" required maxlength="2000" placeholder="A student needs urgent wellbeing support. Please advise on available support and next steps."></textarea></div><label class="check"><input type="checkbox" id="draft-reviewed" required><span>I removed names, student IDs, contact details and unnecessary identifying details.</span></label><button class="button" type="submit">Ask student for consent</button><p class="mini-note">Private until the student approves this exact text and you release it. This referral is not an emergency response service.</p></form>`;
  }else if(!consent||proposal.legacy_identity_request){referral=`<div class="status-banner">${proposal.legacy_identity_request?'Earlier identity-based request · reissue as an anonymous referral':'Waiting for the student’s decision'}</div><section class="response-box" aria-label="Draft sent for review"><div class="record-label">Draft sent for review</div><p class="record-value">${escape(draft.request)}</p></section><p class="helper">Nothing has been shared with Authority. The student can approve or leave this request unapproved.</p>${consent?'':`<button class="button secondary" type="button" id="edit-draft">Edit response</button>`}<div id="revision-editor" hidden><form id="revise-consent-form"><div class="field"><label for="revised-draft">Revised response</label><textarea id="revised-draft" required maxlength="2000">${escape(draft.request)}</textarea></div><p class="helper">Sending a revision replaces the pending draft. The student must review and approve the revised text.</p><div class="action-row"><button class="button" type="submit">Send revised response for consent</button><button class="text-button" type="button" id="cancel-revision">Cancel editing</button></div></form></div>`;}
  else{referral=`<div class="alert">Student consent granted.</div><form id="referral-form"><div class="field"><label for="request">Approved referral · read only</label><textarea id="request" readonly>${escape(draft.request)}</textarea></div><label class="check"><input type="checkbox" id="reviewed" required><span>I checked that this is the exact student-approved response for this request.</span></label><button class="button" type="submit">Release approved referral</button><p class="mini-note">The approved content cannot be changed during release.</p></form>`;}
  const stage=state.has_referral?3:consent&&proposal?2:proposal?1:0;
  $('workspace').innerHTML=`${journey(stage)}<div class="columns"><div>${card('Sharing request',state.has_referral?'RELEASED':proposal?consent?'READY TO RELEASE':'AWAITING CONSENT':'NOT STARTED',referral)}</div>${aside('Your next step',state.has_referral?'The approved referral is available to Authority.':proposal?consent?'Review and release the student-approved text.':'Wait for this student’s decision.':'Prepare a referral without identifying the student.',[[true,'Only your assigned student can consent.'],[true,'Consent applies to this exact draft.'],[false,'Case details stay private.']])}</div>`;
  if($('ask-consent-form'))$('ask-consent-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const request=$('referral-draft').value.trim();if(!request)throw new Error('Write a referral for this case.');validateAnonymousReferral(request);const proposal_id='proposal_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({request},[state.cases.find(c=>c.case_id===record.case_id).student_id,account],keys);await api('consent-request',{case_id:record.case_id,proposal_id,envelope});await render();tell('Consent request sent. Only this student and you can read the draft until release.');});};
  if($('edit-draft')){
    $('edit-draft').onclick=()=>{$('revision-editor').hidden=false;$('edit-draft').hidden=true;$('revised-draft').focus();};
    $('cancel-revision').onclick=()=>{const cancel=()=>{$('revision-editor').hidden=true;$('edit-draft').hidden=false;$('revised-draft').value=draft.request;formSnapshots.set($('revise-consent-form'),formValue($('revise-consent-form')));$('edit-draft').focus();};if($('revised-draft').value!==draft.request){pendingNavigation=cancel;$('discard-dialog').showModal();}else cancel();};
    $('revise-consent-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const request=$('revised-draft').value.trim();if(!request)throw new Error('Write the revised response.');if(request===draft.request)throw new Error('Change the response before sending a revision.');validateAnonymousReferral(request);const proposal_id='proposal_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({request},[state.cases.find(c=>c.case_id===record.case_id).student_id,account],keys);await api('consent-request',{case_id:record.case_id,proposal_id,replaces_proposal_id:proposal.proposal_id,envelope});await render();tell('Revised response sent. The student must approve this new version before release.');});};
  }
  if($('referral-form'))$('referral-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{await api('referral',{case_id:record.case_id,envelope:approvedEnvelope});await render();tell('The exact approved referral has been released to Authority.');});};
}
async function loadProposal(){const {request:proposal}=await api('consent-request');if(!proposal)return {proposal:null,draft:null};const draft=await open(proposal.envelope,account,keys);if(typeof draft.request!=='string'||!draft.request.trim())throw new Error('Invalid consent request.');return {proposal,draft};}
function journey(stage){const labels=['Counsellor draft','Student consent','Counsellor release','Shared with Authority'];return `<ol class="flow-steps" aria-label="Referral status">${labels.map((text,i)=>`<li class="${i<stage?'complete':i===stage?'current':''}" ${i===stage?'aria-current="step"':''}><span>${i<stage?'✓':i+1}</span>${text}</li>`).join('')}</ol>`;}
function counsellorCard(){const c=state.assigned_counsellor;return c?`<section class="care-strip" aria-label="Your assigned counsellor"><div class="avatar" aria-hidden="true">${escape(c.name.split(' ').slice(1).map(x=>x[0]).join(''))}</div><div><span class="micro-label">Your counsellor</span><strong>${escape(c.name)}</strong></div><p>Your case and meeting notes stay between you and your counsellor.</p></section>`:'';}
async function student(){
  const contact=counsellorCard();
  if(!state.has_case){$('workspace').innerHTML=contact+card('Your case','NOT STARTED','<div class="empty-state"><h3>No case yet</h3><p>Your assigned counsellor has not created a case for you. There is no consent request to review.</p></div>');return;}
  const record=await api('case');
  if(route==='/my-notes'){await notesView(record.case_id,false);return;}
  const plain=await open(record.envelope,account,keys);
  if(route==='/my-case'){$('workspace').innerHTML=contact+card('Your confidential case','PRIVATE',caseContent(plain)+`<div class="next-actions"><h3>Continue your care</h3>${link('/my-notes','Read meeting notes')}${link('/sharing','Review sharing requests')}</div><details class="record-reference"><summary>Record reference</summary><p class="case-id">${escape(record.case_id)}</p></details>`);return;}
  const {proposal,draft}=await loadProposal();const granted=state.consent?.granted===true;
  const legacyNotice=proposal?.legacy_identity_request&&!state.has_referral?'<p class="status-banner">This earlier draft came from an identity-based Authority request. Revoke any pending approval and ask your counsellor to reissue it without identifying details. It cannot be newly approved or released.</p>':'';
  const consent=state.has_referral?'<div class="alert">Your approved referral has been released. Already disclosed information cannot be recalled.</div>':!proposal?'<div class="empty-state"><h3>No consent request</h3><p>Your counsellor has not asked to share anything. Your case remains private, and there is nothing to approve.</p></div>':`<p class="helper">Your counsellor proposes sharing the anonymous referral below with Authority. Your name, student ID, contact details, full case and meeting notes are not included automatically. Review the exact text for identifying details before deciding.</p><section class="response-box" aria-label="Response for your approval"><div class="record-label">Exact referral you are being asked to approve</div><p class="record-value consent-preview">${escape(draft.request)}</p></section><div class="action-row"><button class="button ${granted?'secondary':''}" id="consent-btn" ${proposal.legacy_identity_request&&!granted?'disabled':''}>${granted?'Revoke consent before referral release':proposal.legacy_identity_request?'Ask counsellor to reissue this draft':'Approve this referral'}</button></div><p class="mini-note">${granted?'Approved, awaiting release. You can still revoke.':'Approval is optional. Nothing is shared unless you approve and your counsellor releases it.'}</p>`;
  $('workspace').innerHTML=`${proposal||state.has_referral?journey(state.has_referral?3:granted?2:1):''}<div class="columns"><div>${card('Sharing requests',proposal?granted?'APPROVED':'YOUR DECISION':'NONE',legacyNotice+consent)}</div></div>`;
  if($('consent-btn'))$('consent-btn').onclick=e=>busy(e.currentTarget,async()=>{const counsellorID=state.cases.find(c=>c.case_id===record.case_id).counsellor_id;if(!granted)validateAnonymousReferral(draft.request);const envelope=granted?undefined:await seal({request:draft.request},['authority',counsellorID],keys);await api('consent',{case_id:record.case_id,proposal_id:proposal.proposal_id,granted:!granted,envelope});await render();tell(granted?'Consent revoked. Nothing has been released.':'Approved. Your counsellor can now review and release this exact referral.');});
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
  const rows=notes.map(n=>{const heading=n.date!==previous?`<h3 class="note-date">${escape(new Date(n.date+'T12:00:00').toLocaleDateString(undefined,{day:'2-digit',month:'short',year:'numeric'}))}</h3>`:'';previous=n.date;return heading+`<p class="session-note">${escape(n.text)}</p>`;}).join('')||'<p class="empty">No meeting notes yet.</p>';
  const today=new Date();const localDate=[today.getFullYear(),String(today.getMonth()+1).padStart(2,'0'),String(today.getDate()).padStart(2,'0')].join('-');
  const form=canWrite?`<form id="session-note-form"><div class="field"><label for="session-date">Meeting date</label><input type="date" id="session-date" required value="${localDate}"></div><div class="field"><label for="session-text">Meeting note</label><textarea id="session-text" required maxlength="4000" placeholder="Add a confidential meeting note"></textarea></div><button class="button" type="submit">Add meeting note</button><p class="mini-note">Saved notes cannot be edited. You and this student can read them.</p></form>`:'';
  const area=document.createElement('section');area.className='notes-area';area.innerHTML=card('Meeting notes','PRIVATE',`<p class="helper">Dated follow-ups after each meeting. You and the assigned counsellor can read these; Authority cannot access them.</p>`+rows+form);$('workspace').append(area);
  if(canWrite)$('session-note-form').onsubmit=e=>{e.preventDefault();busy(e.submitter,async()=>{const date=$('session-date').value,text=$('session-text').value.trim();if(!validSessionDate(date))throw new Error('Choose a valid session date.');if(!text)throw new Error('Enter a session note.');const note_id='note_'+crypto.randomUUID().replaceAll('-','');const envelope=await seal({date,text},[state.cases.find(c=>c.case_id===caseID).student_id,account],keys);await api('notes',{case_id:caseID,note_id,envelope});await render();tell('Meeting note added.');});};
}
async function authority(){
 if(!state.has_referral){$('workspace').innerHTML=card('Referral unavailable','',empty('No released referral','Only approved referrals released by a counsellor are available.'));return;}
 const record=await api('referral'),plain=await open(record.envelope,account,keys);
 $('workspace').innerHTML=card('Released support referral','RELEASED',`<p class="case-id">Reference · ${escape(record.case_id)}</p><section class="response-box" aria-label="Approved response"><div class="record-label">Student-approved referral</div><p id="released-response" class="record-value">${escape(plain.request)}</p></section><p class="mini-note">Follow up through the counsellor using this reference. Student identity metadata, confidential case and meeting notes are not provided.</p>`);
}

async function auditView(){
  const data=await api('audit');const good=data.integrity.valid;
  const timeline=data.events.length?`<div class="timeline">${data.events.map((event,index)=>`<div class="event"><b>${index+1}. ${escape(event.event_type.toLowerCase().replaceAll('_',' ').replace(/^./,c=>c.toUpperCase()))}</b><small>${escape(event.actor_role)} · ${escape(new Date(event.timestamp).toLocaleString())}</small><div class="case-id">Block ${escape(event.block_number)} · Transaction ${escape(event.transaction_id?.slice(0,12))}</div><details><summary>Fabric commit details</summary><div class="code">Transaction ${escape(event.transaction_id)}\nEndorsers ${escape(event.endorsing_msps?.join(', '))}\nBlock ${escape(event.event_hash)}\nPrevious ${escape(event.previous_hash)}\nRecord ${escape(event.ciphertext_hash||'No ciphertext change')}</div></details></div>`).join('')}</div>`:'<p class="empty">No audit events yet. Events appear as cases are created and updated.</p>';
  $('workspace').innerHTML=`<div class="columns"><section class="audit-integrity" aria-label="Audit consistency result"><p class="micro-label">FABRIC COMMIT VERIFICATION</p><h2 class="integrity-big ${good?'':'bad'}">${good?'Fabric commitments match.':'Mismatch detected.'}</h2><p>${good?'Encrypted records match committed Fabric state on all three organization peers.':'At least one stored record or audit link changed.'}</p><details><summary>Technical checks</summary><p>This development network runs separate organization processes on one host. Its operator controls the fixture identities.</p><div class="code">${pretty(data.integrity.checks)}</div><p>Fabric transaction validity, required organization endorsements and committed snapshot coverage are checked.</p></details><button class="button" id="recheck">Recheck integrity</button></section>${card('Fabric transaction history','FABRIC COMMITS',timeline)}</div>`;
  $('recheck').onclick=e=>busy(e.currentTarget,async()=>{document.querySelector('.integrity-big').textContent='Checking…';await render();});
}
async function storageView(){
  const data=await api('storage');
  const counts=[['Cases',data.cases?.length??(data.case?1:0)],['Meeting notes',data.notes?.length??0],['Released responses',data.referrals?.length??(data.referral?1:0)]];
  $('workspace').innerHTML=card('Off-chain storage inspection','CIPHERTEXT ONLY',`<p class="helper">Encrypted records held by the server. This account has no content decryption key.</p><dl class="storage-counts">${counts.map(([label,count])=>`<div><dt>${label}</dt><dd>${count}</dd></div>`).join('')}</dl><details><summary>Inspect encrypted records</summary><pre class="code">${pretty(data)}</pre></details>`);
}

if (typeof document !== 'undefined') start().catch(showError);
if(typeof window!=='undefined')window.addEventListener('pageshow',event=>{if(event.persisted)location.reload();});

if(typeof document!=='undefined'){window.addEventListener('pagehide',()=>{token='';role='';account='';selectedCaseID='';keys=undefined;currentCase=undefined;state={};$('workspace').replaceChildren();});}
