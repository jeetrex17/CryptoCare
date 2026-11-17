import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
import {createServer} from 'node:http';
import {readFile, mkdir} from 'node:fs/promises';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {mkdtemp,rm} from 'node:fs/promises';
import os from 'node:os';
const tmp=await mkdtemp(path.join(os.tmpdir(),'cryptocare-e2e-'));
const base='http://127.0.0.1:18876';
let child=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_ADDR:'127.0.0.1:18876',CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_WEB:path.resolve('web')},stdio:['ignore','pipe','pipe']});
let logs='';child.stderr.on('data',b=>logs+=b);
for(let i=0;i<100;i++){try{await fetch(base);break;}catch{await new Promise(r=>setTimeout(r,50));}}
const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});
const context=await browser.newContext({viewport:{width:1440,height:1050}});const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
let record,referral;const noteRequests=[];
page.on('response',async response=>{if(response.request().method()==='POST'&&response.ok()){const endpoint=new URL(response.url()).pathname;if(endpoint==='/api/case')record=response.request().postDataJSON();if(endpoint==='/api/referral')referral=response.request().postDataJSON();if(endpoint==='/api/notes')noteRequests.push(response.request().postDataJSON());}});
try{
 await mkdir('evidence',{recursive:true});
 const passwords={student:'demo-student-01',counsellor:'demo-counsellor-01',authority:'demo-authority-01',oversight:'demo-oversight-01','case-admin':'demo-admin-01'};
 async function login(role){
   if(await page.locator('#logout-btn').count()){await page.locator('#logout-btn').click();}
   await page.locator('#username').waitFor();await page.locator('#username').fill(role);await page.locator('#password').fill(passwords[role]);await page.getByRole('button',{name:'Sign in',exact:true}).click();await page.locator('#logout-btn').waitFor();
 }
 await page.goto(base);await page.locator('#login-form').waitFor();assert.equal(await page.locator('[data-role]').count(),0);
 // UI-only polish checks: semantic labels, keyboard toggle, state reset, limits, layout.
 assert.equal(await page.locator('label[for=username]').innerText(),'Username');assert.equal(await page.locator('label[for=password]').innerText(),'Password');
 await page.locator('#password').fill('synthetic-toggle-check');await page.locator('#password').focus();await page.keyboard.press('Tab');assert.equal(await page.locator(':focus').getAttribute('id'),'password-toggle');
 await page.keyboard.press('Space');assert.equal(await page.locator('#password').getAttribute('type'),'text');assert.equal(await page.locator('#password-toggle').getAttribute('aria-pressed'),'true');assert.equal(await page.locator('#password-toggle').getAttribute('aria-label'),'Hide password');assert.equal(await page.locator('#password').inputValue(),'synthetic-toggle-check');
 await page.keyboard.press('Enter');assert.equal(await page.locator('#password').getAttribute('type'),'password');assert.equal(await page.locator('#password-toggle').getAttribute('aria-pressed'),'false');assert.equal(await page.locator('#password-toggle').getAttribute('aria-label'),'Show password');assert.equal(await page.locator('#username').inputValue(),'');
 await page.locator('#limits-btn').focus();await page.keyboard.press('Enter');assert.equal(await page.locator('#limits').evaluate(e=>e.open),true);await page.keyboard.press('Escape');assert.equal(await page.locator('#limits').evaluate(e=>e.open),false);await page.locator('#password').fill('');
 for(const width of [320,390,768,1440]){await page.setViewportSize({width,height:844});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));}
 await page.setViewportSize({width:1440,height:1050});
 await page.screenshot({path:'evidence/login-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.screenshot({path:'evidence/login-mobile.png',fullPage:true});await page.setViewportSize({width:1440,height:1050});await login('counsellor');await page.getByRole('button',{name:'Encrypt & create case'}).waitFor();
 await page.screenshot({path:'evidence/live-counsellor-desktop.png',fullPage:true});
 await page.locator('#note').fill('Confidential synthetic counselling case.');await page.getByRole('button',{name:'Encrypt & create case'}).click();await page.getByText('No Authority request yet',{exact:true}).waitFor();
 assert(!JSON.stringify(record).includes('Maya'));assert(!JSON.stringify(record).includes('coursework'));assert.deepEqual(Object.keys(record.envelope.wrapped_keys).sort(),['counsellor','student']);
 for(const [date,text] of [['2026-11-11','First encrypted session entry.'],['2026-11-11','Second entry, same session date.'],['2026-10-20','Earlier follow-up session.']]){
  await page.locator('#session-date').fill(date);await page.locator('#session-text').fill(text);await page.getByRole('button',{name:'Encrypt & append note'}).click();await page.getByText(text,{exact:true}).waitFor();
 }
 await page.screenshot({path:'evidence/notes-counsellor-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.screenshot({path:'evidence/notes-counsellor-mobile.png',fullPage:true});await page.setViewportSize({width:1440,height:1050});
 assert.equal(noteRequests.length,3);for(const note of noteRequests){assert(!JSON.stringify(note).includes('2026-11-11'));assert(!JSON.stringify(note).includes('session entry'));assert.deepEqual(Object.keys(note.envelope.wrapped_keys).sort(),['counsellor','student']);}
 assert.equal(new Set(noteRequests.map(n=>n.envelope.iv)).size,3);assert.notEqual(noteRequests[0].envelope.wrapped_keys.student,noteRequests[1].envelope.wrapped_keys.student);
 const displayed=await page.locator('.session-note').allTextContents();assert.deepEqual(displayed,['First encrypted session entry.','Second entry, same session date.','Earlier follow-up session.']);
 await login('authority');await page.getByText('No referral, no access.').waitFor();if(await page.locator('.technical').count())await page.locator('.technical summary').click();await page.getByRole('button',{name:'Try to open the full case'}).click();await page.getByText('Server returned HTTP 403.').waitFor();
 const draftedReferral='A currently enrolled student needs short-term academic support. Please provide the process for requesting a flexible coursework plan. Reply through the counsellor using the random case ID.';
 await page.locator('#authority-message').fill('Please ask for consent to share an anonymous academic support referral.');await page.getByRole('button',{name:'Send request to counsellor'}).click();await page.getByText('Request sent to the counsellor.',{exact:false}).waitFor();
 await login('counsellor');await page.locator('#referral-draft').fill(draftedReferral);await page.locator('#draft-reviewed').check();await page.getByRole('button',{name:'Ask student for consent'}).click();await page.getByText('Waiting for the student’s decision',{exact:true}).waitFor();
 await login('student');await page.getByText('Maya Raman',{exact:true}).waitFor();await page.getByText('First encrypted session entry.',{exact:true}).waitFor();assert.equal(await page.locator('#session-note-form').count(),0);await page.screenshot({path:'evidence/notes-student-desktop.png',fullPage:true});await page.getByText('Exact referral you are being asked to approve',{exact:true}).waitFor();const approvedText=await page.locator('.consent-preview').innerText();await page.screenshot({path:'evidence/student-consent-preview-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.screenshot({path:'evidence/notes-student-mobile.png',fullPage:true});await page.setViewportSize({width:1440,height:1050});await page.getByRole('button',{name:'Approve this referral'}).click();await page.getByRole('button',{name:'Revoke consent before referral release'}).waitFor();
 await login('counsellor');assert.equal(await page.locator('#request').getAttribute('readonly'),'');assert.equal(await page.locator('#request').inputValue(),approvedText);await page.locator('#reviewed').check();await page.getByRole('button',{name:'Release approved referral'}).click();await page.getByText('Referral delivered. Full case remains private.').waitFor();
 assert.deepEqual(Object.keys(referral.envelope.wrapped_keys).sort(),['authority','counsellor']);assert.notEqual(record.envelope.wrapped_keys.counsellor,referral.envelope.wrapped_keys.counsellor);
 await login('authority');await page.getByText('A currently enrolled student needs short-term academic support.',{exact:false}).waitFor();assert.equal(await page.getByText('Maya Raman',{exact:true}).count(),0);
 await page.screenshot({path:'evidence/live-authority-desktop.png',fullPage:true});
 assert.equal(await page.locator('#roles #limits-btn').count(),0);assert.equal(await page.locator('.account-actions').getAttribute('aria-label'),'Workspace actions');assert.deepEqual(await page.locator('.account-actions .role-button').allTextContents(),['Refresh','Verify','Log out']);assert.equal(await page.locator('#workspace .alert').count(),0);
 await page.locator('#refresh-btn').focus();await page.keyboard.press('Enter');await page.locator('#refresh-btn:not([disabled])').waitFor();await page.getByText('Academic support request',{exact:true}).waitFor();await page.locator('#refresh-btn').focus();await page.keyboard.press('Tab');assert.equal(await page.locator(':focus').innerText(),'Verify');await page.keyboard.press('Tab');assert.equal(await page.locator(':focus').getAttribute('id'),'logout-btn');
 await page.locator('.technical summary').focus();await page.keyboard.press('Enter');await page.getByRole('button',{name:'Try to open the full case'}).click();await page.getByText('Server returned HTTP 403.').waitFor();await page.locator('.technical summary').click();
 await page.locator('#limits-btn').click();assert.equal(await page.locator('#limits').evaluate(e=>e.open),true);await page.keyboard.press('Escape');
 for(const width of [320,390,768,1440]){await page.setViewportSize({width,height:844});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert(await page.locator('.account-actions').isVisible());}
 await page.setViewportSize({width:1440,height:1050});
 assert.equal(await page.locator('.record-value').innerText(),approvedText);
 const cryptoResult=await page.evaluate(async({record,referral})=>{
 const {open,unb64}=await import('/app.js');
 const session=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'authority',password:'demo-authority-01'})}).then(r=>r.json());const headers={Authorization:'Bearer '+session.token};
 const {key}=await fetch('/api/keys/me',{headers}).then(r=>r.json());const material=await crypto.subtle.importKey('raw',new TextEncoder().encode('demo-authority-01'),'PBKDF2',false,['deriveKey']);const unlock=await crypto.subtle.deriveKey({name:'PBKDF2',salt:unb64(key.salt),iterations:key.iterations,hash:'SHA-256'},material,{name:'AES-GCM',length:256},false,['decrypt']);const raw=await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(key.iv),additionalData:new TextEncoder().encode('authority')},unlock,unb64(key.encrypted_private_key));const privateKey=await crypto.subtle.importKey('pkcs8',raw,{name:'RSA-OAEP',hash:'SHA-256'},false,['unwrapKey']);const k={authority:{privateKey}};
 let unauthorized=false,tampered=false;try{await open(record.envelope,'authority',k);}catch{unauthorized=true;}const altered=structuredClone(referral.envelope);const bytes=atob(altered.ciphertext);altered.ciphertext=btoa(String.fromCharCode(bytes.charCodeAt(0)^1)+bytes.slice(1));try{await open(altered,'authority',k);}catch{tampered=true;}
 const cross=(await fetch('/api/keys/me?role=student',{headers})).status;
 await fetch('/api/logout',{method:'POST',headers});const replay=(await fetch('/api/state',{headers})).status;
 return {unauthorized,tampered,privateExportable:privateKey.extractable,cross,replay};},{record,referral});
 assert.deepEqual(cryptoResult,{unauthorized:true,tampered:true,privateExportable:false,cross:403,replay:401});
 child.kill();await new Promise(r=>child.once('exit',r));child=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_ADDR:'127.0.0.1:18876',CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_WEB:path.resolve('web')},stdio:['ignore','pipe','pipe']});child.stderr.on('data',b=>logs+=b);for(let i=0;i<100;i++){try{await fetch(base);break;}catch{await new Promise(r=>setTimeout(r,50));}}
 await page.reload();await login('counsellor');await page.getByText('Maya Raman',{exact:true}).waitFor();
 await login('oversight');await page.getByText('Hashes match.').waitFor();await page.screenshot({path:'evidence/live-audit-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.screenshot({path:'evidence/live-audit-mobile.png',fullPage:true});await page.setViewportSize({width:1440,height:1050});
 await login('case-admin');await page.getByText('Off-chain storage inspection').waitFor();assert.equal(await page.getByText('Maya Raman',{exact:true}).count(),0);await page.screenshot({path:'evidence/storage-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.screenshot({path:'evidence/storage-mobile.png',fullPage:true});
 await page.setViewportSize({width:390,height:844});await login('authority');await page.getByText('Academic support request',{exact:true}).waitFor();await page.screenshot({path:'evidence/live-authority-mobile.png',fullPage:true});
 assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 const denied=await page.evaluate(async({caseID,note})=>{const login=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'authority',password:'demo-authority-01'})}).then(r=>r.json());const headers={'Authorization':'Bearer '+login.token,'Content-Type':'application/json'};return {get:(await fetch('/api/notes?case_id='+caseID,{headers})).status,post:(await fetch('/api/notes',{method:'POST',headers,body:JSON.stringify(note)})).status};},{caseID:record.case_id,note:noteRequests[0]});assert.deepEqual(denied,{get:403,post:403});
 const other=await browser.newContext();const studentPage=await other.newPage();await studentPage.goto(base);await studentPage.locator('#username').fill('student');await studentPage.locator('#password').fill('demo-student-01');await studentPage.getByRole('button',{name:'Sign in',exact:true}).click();await studentPage.getByText('Maya Raman',{exact:true}).waitFor();await studentPage.getByText('First encrypted session entry.',{exact:true}).waitFor();await studentPage.screenshot({path:'evidence/student-separate-browser.png',fullPage:true});await other.close();
 const pub=await page.evaluate(()=>fetch('/api/public/chain').then(r=>r.json()));assert.equal(pub.integrity.valid,true);assert.equal(pub.events.filter(e=>e.event_type==='CASE_NOTE_ADDED').length,3);const serialized=JSON.stringify(pub);for(const forbidden of ['case_','note_','ciphertext','wrapped','envelope','actor','token'])assert(!serialized.includes(forbidden),forbidden);
 const verify=await context.newPage();await verify.setViewportSize({width:1440,height:1000});await verify.goto(base+'/verify.html');await verify.getByText('Current-store checks pass.').waitFor();await verify.screenshot({path:'evidence/verify-desktop.png',fullPage:true});await verify.setViewportSize({width:390,height:844});assert(await verify.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await verify.screenshot({path:'evidence/verify-mobile.png',fullPage:true});await verify.close();
 const storeRaw=await readFile(path.join(tmp,'db.json'),'utf8');for(const plaintext of ['2026-11-11','First encrypted session entry.','Earlier follow-up session.',draftedReferral])assert(!storeRaw.includes(plaintext));
 for(const secret of ['demo-student-01','demo-authority-01','demo-counsellor-01','encrypted_private_key','Bearer '])assert(!logs.includes(secret));
 assert.deepEqual(errors,[]);console.log('PASS: real Go-backed E2E flow, encrypted payloads, consent/referral, role denial, login after reload, cross-browser key unlock, nonextractable private keys, denied Authority key access, AES-GCM tamper rejection, mobile overflow. Notes encryption/date grouping/recipient boundary, Authority notes403, redacted unauthenticated Verify and no plaintext date/text in persisted journal. Audit/restart/atomicity regressions also covered by Go tests.');
}catch(error){console.error('PAGE_ERRORS',errors);console.error(await page.locator('body').innerText());await page.screenshot({path:'evidence/live-failure.png',fullPage:true});throw error;}finally{await browser.close();child.kill();await rm(tmp,{recursive:true,force:true});}

// Keep the bounded Verify negative-state suite in the normal E2E run.
await import('./ledger.mjs');
