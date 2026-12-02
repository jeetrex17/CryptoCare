import {chromium} from '@playwright/test';
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
const state=JSON.parse(await fs.readFile(process.argv[2]||new URL('../data/presentation-share.json',import.meta.url),'utf8'));
const browser=await chromium.launch({executablePath:'/usr/bin/chromium',headless:true});
const context=await browser.newContext({extraHTTPHeaders:{'tunnl-skip-browser-warning':'1'}});const page=await context.newPage();page.setDefaultTimeout(30000);const errors=[];page.on('pageerror',e=>errors.push(e.message));
try{
 await page.goto(state.url,{waitUntil:'domcontentloaded'});
 await page.getByLabel('Presentation access code').waitFor();console.log('PASS gate reachable');
 assert.equal((await context.request.get(state.url+'/api/state')).status(),401);
 await page.getByLabel('Presentation access code').fill('wrong-code');await page.getByRole('button',{name:'Continue',exact:true}).click();await page.getByText('Incorrect access code. Try again.').waitFor();console.log('PASS wrong code rejected');
 await page.getByLabel('Presentation access code').fill(state.access_code);await page.getByRole('button',{name:'Continue',exact:true}).click();await page.locator('#username').waitFor();
 assert(await page.evaluate(()=>isSecureContext&&!!crypto.subtle));
 const cookies=await context.cookies();const cookie=cookies.find(x=>x.name==='__Host-cryptocare-presentation');assert(cookie?.secure&&cookie?.httpOnly);
 await page.locator('#username').fill('counsellor');await page.locator('#password').fill('demo-counsellor-01');await page.getByRole('button',{name:'Sign in',exact:true}).click();await page.waitForFunction(()=>document.body.dataset.mode==='workspace'&&!document.querySelector('#workspace').inert);
 await page.getByRole('link',{name:'Maya Raman',exact:true}).waitFor();assert.equal(await page.getByRole('link',{name:'Open case',exact:true}).count(),3);console.log('PASS counsellor login and assigned roster');
 await page.getByRole('link',{name:'Maya Raman',exact:true}).click();await page.waitForFunction(()=>!document.querySelector('#workspace').inert);await page.getByRole('link',{name:'Add a meeting note',exact:true}).click();await page.locator('.session-note').first().waitFor();assert.equal(await page.locator('.session-note').count(),3);
 console.log('PASS decrypted notes');await page.reload();await page.locator('.session-note').first().waitFor();assert.equal(await page.locator('.session-note').count(),3);
 await page.locator('#logout-btn').click();await page.locator('#username').waitFor();
 await page.locator('#username').fill('student-7');await page.locator('#password').fill('demo-student-07');await page.getByRole('button',{name:'Sign in',exact:true}).click();await page.waitForFunction(()=>document.body.dataset.mode==='workspace'&&!document.querySelector('#workspace').inert);await page.getByText('Dr. Nisha Kapoor',{exact:true}).waitFor();
 await page.getByRole('link',{name:'Sharing requests',exact:true}).click();await page.getByRole('button',{name:'Approve this referral',exact:true}).waitFor();
 await page.locator('#logout-btn').click();await page.locator('#username').waitFor();assert.deepEqual(errors,[]);
 console.log('PASS public HTTPS: access gate, wrong-code rejection, unauthenticated API blocked, secure browser crypto, counsellor login, 3 decrypted case notes, reload decryption, student login and pending consent, logout. No case records changed.');
}finally{await browser.close();}
