import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
import {mkdtemp,rm,mkdir} from 'node:fs/promises';
import {spawn} from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import {createServer} from 'node:net';
const tmp=await mkdtemp(path.join(os.tmpdir(),'cryptocare-ownership-'));
const reservation=createServer();await new Promise(r=>reservation.listen(0,'127.0.0.1',r));const port=reservation.address().port;await new Promise(r=>reservation.close(r));
const base='http://127.0.0.1:'+port;
const child=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_ADDR:'127.0.0.1:'+port,CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_WEB:path.resolve('web')},stdio:'ignore'});
let browser;
try{
 let ready=false;for(let i=0;i<200;i++){try{await fetch(base);ready=true;break;}catch{await new Promise(r=>setTimeout(r,50));}}
 assert(ready,'server startup');
 browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});
 await mkdir('evidence',{recursive:true});const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
 async function login(username,password){await page.goto(base);await page.locator('#username').fill(username);await page.locator('#password').fill(password);await page.getByRole('button',{name:'Sign in',exact:true}).click();await page.locator('#logout-btn').waitFor();}
 async function logout(){await page.locator('#logout-btn').click();await page.locator('#login-form').waitFor();}
 async function create(student,note){await page.locator('#student-select').selectOption(student);await page.locator('#note').fill(note);await page.getByRole('button',{name:'Create case'}).click();await page.getByText(note,{exact:true}).waitFor();}
 await login('counsellor','demo-counsellor-01');
 assert.equal(await page.locator('#name').count(),0);assert.equal(await page.locator('#student-id').count(),0);
 assert.deepEqual(await page.locator('#student-select option').evaluateAll(es=>es.map(e=>e.value)),['student','student-2']);
 await create('student','Maya private case');
 const first=await page.locator('#case-picker').inputValue();
 await page.locator('#new-case-btn').click();await page.locator('#student-select').waitFor();
 assert.deepEqual(await page.locator('#student-select option').evaluateAll(es=>es.map(e=>e.value)),['student-2']);
 await create('student-2','Arjun private case');const second=await page.locator('#case-picker').inputValue();assert.notEqual(first,second);
 await page.locator('#session-text').fill('Only Arjun and assigned counsellor can read this session.');await page.getByRole('button',{name:'Add meeting note'}).click();await page.getByText('Only Arjun and assigned counsellor can read this session.',{exact:true}).waitFor();
 await page.locator('#case-picker').selectOption(first);await page.getByText('Maya private case',{exact:true}).waitFor();assert.equal(await page.getByText('Arjun private case',{exact:true}).count(),0);
 await logout();await login('counsellor-2','demo-counsellor-02');assert.deepEqual(await page.locator('#student-select option').evaluateAll(es=>es.map(e=>e.value)),['student-3']);await create('student-3','Leena private case');const third=await page.locator('#case-picker').inputValue();await logout();
 // Neither case creation nor a general Authority request automatically asks the student for consent.
 await login('student','demo-student-01');await page.getByText('No consent request',{exact:true}).waitFor();assert.equal(await page.locator('#consent-btn').count(),0);assert.equal(await page.locator('#identity-name').innerText(),'Maya Raman · STU-1042');assert.equal(await page.locator('#identity-description').innerText(),'Student');await page.getByText('Dr. Asha Mehta',{exact:true}).waitFor();await page.screenshot({path:'evidence/student-no-request.png',fullPage:true});await logout();
 await login('authority','demo-authority-01');for(const id of ['student-2','student-3']){await page.locator('#request-student').selectOption(id);await page.locator('#authority-message').fill('Please seek consent for an anonymous support update.');await page.getByRole('button',{name:'Send request to counsellor'}).click();await page.getByText('Request sent to this student’s assigned counsellor.',{exact:false}).waitFor();}await logout();
 await login('counsellor','demo-counsellor-01');await page.locator('#case-picker').selectOption(second);await page.locator('#referral-draft').fill('Please provide a two-week coursework extension.');await page.locator('#draft-reviewed').check();await page.getByRole('button',{name:'Ask student for consent'}).click();await page.getByText('Waiting for the student’s decision',{exact:true}).waitFor();await logout();
 await login('counsellor-2','demo-counsellor-02');assert.equal(await page.locator('#identity-name').innerText(),'Dr. Rohan Desai');await page.locator('#referral-draft').fill('Please provide access to the wellbeing support process.');await page.locator('#draft-reviewed').check();await page.getByRole('button',{name:'Ask student for consent'}).click();await page.getByText('Waiting for the student’s decision',{exact:true}).waitFor();await logout();
 await login('student-2','demo-student-02');await page.getByText('Arjun Shah',{exact:true}).waitFor();await page.getByText('Arjun private case',{exact:true}).waitFor();await page.getByText('Only Arjun and assigned counsellor can read this session.',{exact:true}).waitFor();assert.equal(await page.locator('#case-picker option').count(),1);assert.equal(await page.getByText('Maya Raman',{exact:true}).count(),0);
 assert.equal(await page.locator('.consent-preview').innerText(),'Please provide a two-week coursework extension.');await page.screenshot({path:'evidence/student-custom-referral.png',fullPage:true});for(const width of [320,390,768,1440]){await page.setViewportSize({width,height:900});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert(await page.locator('.identity').isVisible());}await page.screenshot({path:'evidence/student-custom-referral-wide.png',fullPage:true});await page.getByRole('button',{name:'Approve this referral'}).click();await page.getByRole('button',{name:'Revoke consent before referral release'}).waitFor();
 // Revoke makes the pending envelope unavailable; approving again uses a fresh envelope.
 await page.getByRole('button',{name:'Revoke consent before referral release'}).click();await page.getByRole('button',{name:'Approve this referral'}).waitFor();await page.getByRole('button',{name:'Approve this referral'}).click();await page.getByRole('button',{name:'Revoke consent before referral release'}).waitFor();await logout();
 await login('counsellor','demo-counsellor-01');await page.locator('#case-picker').waitFor();await page.locator('#case-picker').selectOption(second);await page.locator('#reviewed').check();await page.getByRole('button',{name:'Release approved referral'}).click();await page.getByText('Referral delivered. Full case remains private.').waitFor();await logout();
 await login('authority','demo-authority-01');await page.getByText('Approved response',{exact:true}).waitFor();assert.equal(await page.locator('#case-picker option').count(),1);assert((await page.locator('#workspace').innerText()).includes('Arjun Shah'));assert((await page.locator('#workspace').innerText()).includes('STU-1043'));for(const hidden of ['Arjun private case','Only Arjun and assigned counsellor can read this session.'])assert(!(await page.locator('#workspace').innerText()).includes(hidden));await logout();
 await login('student-3','demo-student-03');await page.getByText('Leena private case',{exact:true}).waitFor();assert.equal(await page.locator('.consent-preview').innerText(),'Please provide access to the wellbeing support process.');assert.equal(await page.getByText('Arjun private case',{exact:true}).count(),0);await page.getByRole('button',{name:'Approve this referral'}).click();await page.getByRole('button',{name:'Revoke consent before referral release'}).waitFor();await logout();
 await login('counsellor-2','demo-counsellor-02');await page.locator('#reviewed').check();await page.getByRole('button',{name:'Release approved referral'}).click();await page.getByText('Referral delivered. Full case remains private.').waitFor();await logout();
 await login('authority','demo-authority-01');await page.getByText('Approved response',{exact:true}).waitFor();assert.equal(await page.locator('#case-picker option').count(),2);for(const id of [second,third]){await page.locator('#case-picker').selectOption(id);await page.waitForFunction(id=>document.querySelector('#case-picker')?.value===id&&!document.querySelector('#workspace').inert,id);await page.getByText('Approved response',{exact:true}).waitFor();assert.equal(await page.locator('#case-picker').inputValue(),id);}await logout();
 await login('oversight','demo-oversight-01');await page.getByText('Hashes match.').waitFor();assert.deepEqual(errors,[]);
 console.log('PASS multi-account browser: roster selection, two cases for one counsellor, independent second counsellor, per-account RSA unlock/decryption, isolated student cases/notes, revoke/reapprove, exact approved referral release, redacted Authority inbox, full-store audit.');
}finally{if(browser)await browser.close();child.kill();await new Promise(r=>(child.exitCode!==null||child.signalCode!==null)?r():child.once('exit',r));await rm(tmp,{recursive:true,force:true});}
