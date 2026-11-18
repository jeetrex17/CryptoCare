import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp,rm,mkdir} from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
const tmp=await mkdtemp(path.join(os.tmpdir(),'cryptocare-ledger-'));
const base='http://127.0.0.1:18877';
const server=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_FABRIC_CONFIG:process.env.CRYPTOCARE_FABRIC_CONFIG||path.resolve('../network/.state/client.json'),CRYPTOCARE_ADDR:'127.0.0.1:18877',CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_WEB:path.resolve('web')},stdio:'ignore'});
const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});
const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
const a='a'.repeat(64),b='b'.repeat(64);
const fixture={events:[{seq:1,event_type:'CASE_CREATED',timestamp:'2026-11-17T15:00:00Z',previous_hash:'GENESIS',event_hash:a,adapter:'hyperledger-fabric'},{seq:2,event_type:'CASE_NOTE_ADDED',timestamp:'2026-11-17T15:01:00Z',previous_hash:a,event_hash:b,adapter:'hyperledger-fabric'}],integrity:{valid:true,checks:[{seq:1,event_type:'CASE_CREATED',valid:true},{seq:2,event_type:'CASE_NOTE_ADDED',valid:true}],adapter:'hyperledger-fabric',warning:'Single-host Fabric development network',verified_peers:3,channel:'cryptocare'}};
fixture.events.forEach((e,i)=>Object.assign(e,{transaction_id:(i?'c':'d').repeat(64),block_number:i+2,endorsing_msps:['CareMSP','OversightMSP']}));
try{
 for(let i=0;i<100;i++){try{await fetch(base);break;}catch{await new Promise(r=>setTimeout(r,50));}}
 await mkdir('evidence',{recursive:true});
 const requests=[];page.on('request',r=>{if(r.url().includes('/api/'))requests.push(r.url());});
 await page.goto(base+'/verify.html');await page.getByText('Fabric commits verified.',{exact:true}).waitFor();assert.equal(await page.locator('.ledger-block').count(),1);await page.screenshot({path:'evidence/ledger-empty.png',fullPage:true});
 for(const role of ['student','counsellor','authority','oversight','case-admin']){
  const password=role==='case-admin'?'demo-admin-01':`demo-${role}-01`;
  const login=await fetch(base+'/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:role,password})}).then(r=>r.json());assert(login.token);
  const audit=await fetch(base+'/api/audit',{headers:{Authorization:'Bearer '+login.token}});assert.equal(audit.status,['counsellor','oversight'].includes(role)?200:403);
  await fetch(base+'/api/logout',{method:'POST',headers:{Authorization:'Bearer '+login.token}});
 }
 let payload=structuredClone(fixture),mode='json';let release;
 await page.route('**/api/public/chain',async route=>{
  if(mode==='delay')await new Promise(r=>release=r);
  if(mode==='503')return route.fulfill({status:503,body:'unavailable'});
  if(mode==='invalid')return route.fulfill({contentType:'application/json',body:'{bad json'});
  await route.fulfill({contentType:'application/json',body:JSON.stringify(payload)});
 });
 async function recheck(){await page.getByRole('button',{name:'Recheck Fabric ledger'}).click();await page.locator('#verification[aria-busy="false"]').waitFor();}
 await recheck();await page.getByText('Fabric commits verified.',{exact:true}).waitFor();assert.equal(await page.locator('ol.ledger-chain > li').count(),2);assert.deepEqual(await page.locator('.block-status').allTextContents(),['Fabric commit valid','Fabric commit valid']);
 assert.equal(await page.locator('.ledger-block').nth(1).locator('.block-hashes code').first().innerText(),a.slice(0,12)+'...');
 await page.locator('.block-details summary').first().focus();await page.keyboard.press('Enter');assert.equal(await page.locator('.block-details').first().evaluate(e=>e.open),true);assert((await page.locator('.block-details').first().innerText()).includes(a));await page.keyboard.press('Enter');
 const dom=await page.locator('body').innerText();for(const text of ['Maya Raman','STU-1042','case_','note_','encrypted_private_key','demo-authority-01','First encrypted session entry.'])assert(!dom.includes(text),text);
 for(const width of [320,390,768,1440]){await page.setViewportSize({width,height:1000});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),String(width));}
 await page.setViewportSize({width:390,height:1000});await page.emulateMedia({reducedMotion:'reduce'});const trail=page.locator('#fabric-trail');assert(await trail.evaluate(e=>e.scrollWidth>e.clientWidth));await page.getByRole('button',{name:'Next transactions',exact:true}).click();await page.waitForFunction(()=>document.getElementById('fabric-trail').scrollLeft>0);await trail.focus();await page.keyboard.press('ArrowLeft');await page.waitForFunction(()=>document.getElementById('fabric-trail').scrollLeft<2);await page.screenshot({path:'evidence/ledger-horizontal-mobile.png',fullPage:true});await page.setViewportSize({width:1366,height:900});await page.screenshot({path:'evidence/ledger-horizontal-desktop.png',fullPage:true});
 assert.equal(await page.locator('.permission-grid > div').count(),5);assert((await page.locator('.ledger-limits').innerText()).includes('single host'));
 await page.getByRole('button',{name:'Recheck Fabric ledger'}).focus();await page.keyboard.press('Enter');await page.locator('#verification[aria-busy="false"]').waitFor();
 payload.integrity.checks.push({event_type:'COVERAGE_CHECK',valid:false});payload.integrity.valid=false;await recheck();await page.getByText('Mismatch detected.',{exact:true}).waitFor();await page.locator('.coverage-warning').waitFor();assert.equal(await page.locator('.block-status.passed').count(),2);await page.setViewportSize({width:390,height:1000});await page.screenshot({path:'evidence/ledger-coverage-failure.png',fullPage:true});
 payload=structuredClone(fixture);payload.integrity.checks[1].valid=false;payload.integrity.valid=false;await recheck();assert.equal(await page.locator('.block-status.failed').count(),1);
 payload=structuredClone(fixture);payload.integrity.checks.pop();await recheck();await page.getByText('Check status unavailable.',{exact:true}).waitFor();assert.equal(await page.locator('.block-status.unknown').count(),1);
 payload=structuredClone(fixture);delete payload.integrity.checks;await recheck();assert.equal(await page.locator('.block-status.unknown').count(),2);
 payload=structuredClone(fixture);payload.integrity.checks.push({...payload.integrity.checks[0]});await recheck();assert.equal(await page.locator('.block-status.unknown').count(),1);
 payload=structuredClone(fixture);payload.integrity.checks.push({seq:1,event_type:'CASE_NOTE_ADDED',valid:true});await recheck();await page.getByText('Check status unavailable.',{exact:true}).waitFor();
 payload=structuredClone(fixture);payload.integrity.checks[0].valid='true';await recheck();await page.getByText('Check status unavailable.',{exact:true}).waitFor();
 payload=structuredClone(fixture);payload.events[0].event_hash='bad';await recheck();await page.getByText('Verification unavailable.',{exact:true}).waitFor();assert.equal(await page.locator('.block-status.passed').count(),0);
 mode='invalid';await recheck();await page.getByText('Verification unavailable.',{exact:true}).waitFor();
 mode='503';await recheck();await page.getByText('Verification unavailable.',{exact:true}).waitFor();assert.equal(await page.getByRole('button',{name:'Recheck Fabric ledger'}).isEnabled(),true);
 mode='json';payload=structuredClone(fixture);await recheck();mode='delay';await page.getByRole('button',{name:'Recheck Fabric ledger'}).click();await page.getByRole('button',{name:'Checking...'}).waitFor();assert.equal(await page.locator('.block-status.passed').count(),0);while(!release)await new Promise(r=>setTimeout(r,10));release();await page.locator('#verification[aria-busy="false"]').waitFor();
 mode='json';payload=structuredClone(fixture);payload.events[0].event_type='AUTHORITY_REQUEST_CREATED';payload.integrity.checks[0].event_type='AUTHORITY_REQUEST_CREATED';await recheck();await page.getByRole('heading',{name:'Authority request · historical',exact:false}).waitFor();
 assert(requests.every(url=>new URL(url).pathname==='/api/public/chain'));assert.deepEqual(errors,[]);
 console.log('PASS Ledger UI: empty/success/per-block failure/coverage-only failure/missing/duplicate/malformed checks, invalid response/network error/recovery/in-flight stale-state removal; keyboard; 320-1440px; redacted-only fetch; protected all-role audit permissions unchanged.');
}finally{await browser.close();server.kill();await rm(tmp,{recursive:true,force:true});}
