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
const child=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_ADDR:'127.0.0.1:18876',CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_WEB:path.resolve('web')},stdio:['ignore','pipe','pipe']});
let logs='';child.stderr.on('data',b=>logs+=b);
for(let i=0;i<100;i++){try{await fetch(base);break;}catch{await new Promise(r=>setTimeout(r,50));}}
const browser=await chromium.launch({headless:true});
const context=await browser.newContext({viewport:{width:1440,height:1050}});const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
let record,referral;
page.on('response',async response=>{if(response.request().method()==='POST'&&response.ok()){const endpoint=new URL(response.url()).pathname;if(endpoint==='/api/case')record=response.request().postDataJSON();if(endpoint==='/api/referral')referral=response.request().postDataJSON();}});
try{
 await mkdir('evidence',{recursive:true});
 await page.goto(base);await page.getByRole('button',{name:'Enter Counsellor'}).waitFor();await page.screenshot({path:'evidence/role-cards-desktop.png',fullPage:true});await page.getByRole('button',{name:'Enter Counsellor'}).click();await page.getByRole('button',{name:'Encrypt & create case'}).waitFor();
 await page.screenshot({path:'evidence/live-counsellor-desktop.png',fullPage:true});
 await page.getByRole('button',{name:'Encrypt & create case'}).click();await page.getByText('Student consent needed before sharing.').waitFor();
 assert(!JSON.stringify(record).includes('Maya'));assert(!JSON.stringify(record).includes('coursework'));assert.deepEqual(Object.keys(record.envelope.wrapped_keys).sort(),['counsellor','student']);
 await page.locator('[data-role="authority"]').click();await page.getByText('No referral, no access.').waitFor();await page.getByRole('button',{name:'Try to open the full case'}).click();await page.getByText('Server returned HTTP 403.').waitFor();
 await page.locator('[data-role="student"]').click();await page.getByText('Maya Raman (fictional)').waitFor();await page.getByRole('button',{name:'Approve anonymous referral'}).click();await page.getByRole('button',{name:'Revoke consent before referral release'}).waitFor();
 await page.locator('[data-role="counsellor"]').click();await page.locator('#reviewed').check();await page.getByRole('button',{name:'Encrypt & send anonymous referral'}).click();await page.getByText('Referral delivered. Full case remains private.').waitFor();
 assert.deepEqual(Object.keys(referral.envelope.wrapped_keys).sort(),['authority','counsellor']);assert.notEqual(record.envelope.wrapped_keys.counsellor,referral.envelope.wrapped_keys.counsellor);
 await page.locator('[data-role="authority"]').click();await page.getByText('A currently enrolled student needs short-term academic support.',{exact:false}).waitFor();assert.equal(await page.getByText('Maya Raman (fictional)').count(),0);
 await page.screenshot({path:'evidence/live-authority-desktop.png',fullPage:true});
 const cryptoResult=await page.evaluate(async({record,referral})=>{const {loadKeyring,open}=await import('/app.js');const k=await loadKeyring();let unauthorized=false,tampered=false;try{await open(record.envelope,'authority',k);}catch{unauthorized=true;}const altered=structuredClone(referral.envelope);const raw=atob(altered.ciphertext);altered.ciphertext=btoa(String.fromCharCode(raw.charCodeAt(0)^1)+raw.slice(1));try{await open(altered,'authority',k);}catch{tampered=true;}return {unauthorized,tampered,privateExportable:k.authority.privateKey.extractable};},{record,referral});
 assert.deepEqual(cryptoResult,{unauthorized:true,tampered:true,privateExportable:false});
 await page.reload();await page.getByRole('button',{name:'Enter Counsellor'}).click();await page.getByText('Maya Raman (fictional)').waitFor();
 await page.locator('[data-role="oversight"]').click();await page.getByText('Hashes match.').waitFor();await page.screenshot({path:'evidence/live-audit-desktop.png',fullPage:true});
 await page.locator('[data-role="case-admin"]').click();await page.getByText('Off-chain storage inspection').waitFor();assert.equal(await page.getByText('Maya Raman (fictional)').count(),0);
 await page.setViewportSize({width:390,height:844});await page.locator('[data-role="authority"]').click();await page.getByText('Academic support request',{exact:true}).waitFor();await page.screenshot({path:'evidence/live-authority-mobile.png',fullPage:true});
 assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 assert.deepEqual(errors,[]);console.log('PASS: real Go-backed E2E flow, encrypted payloads, consent/referral, role denial, IDB reload, nonextractable private keys, denied Authority key access, AES-GCM tamper rejection, mobile overflow. Core audit/restart/atomicity regressions covered by Go tests.');
}catch(error){console.error('PAGE_ERRORS',errors);console.error(await page.locator('body').innerText());await page.screenshot({path:'evidence/live-failure.png',fullPage:true});throw error;}finally{await browser.close();child.kill();await rm(tmp,{recursive:true,force:true});}
