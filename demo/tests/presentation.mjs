// Read-only acceptance check for a populated presentation server.
import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
import {readFile,mkdir} from 'node:fs/promises';
const base=process.argv[2]||'http://localhost:8080';
const {records}=JSON.parse(await readFile('data/presentation/db.json.prepared.json','utf8'));
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium'});
const context=await browser.newContext({viewport:{width:1440,height:1000}}),page=await context.newPage();page.setDefaultTimeout(20000);const errors=[];page.on('pageerror',e=>errors.push(e.message));
async function settled(){await page.waitForFunction(()=>document.body.dataset.mode==='workspace'&&!document.querySelector('#workspace').inert);}
async function login(id,password){await page.goto(base);await page.waitForFunction(()=>['login','workspace'].includes(document.body.dataset.mode));if(await page.locator('#logout-btn').isVisible())await page.locator('#logout-btn').click();await page.locator('#username').fill(id);await page.locator('#password').fill(password);await page.getByRole('button',{name:'Sign in',exact:true}).click();await settled();}
async function route(p){await page.goto(base+'/#'+p);await page.reload();await settled();}
try{
 await mkdir('evidence',{recursive:true});
 for(let n=1;n<=4;n++){const id=n===1?'counsellor':`counsellor-${n}`;await login(id,`demo-counsellor-0${n}`);for(const r of records.filter(r=>r.counsellor===id))await page.getByRole('link',{name:r.name,exact:true}).waitFor();assert.equal(await page.getByRole('link',{name:'Open case',exact:true}).count(),3);if(n===3)await page.screenshot({path:'evidence/presentation-counsellor.png',fullPage:true});}
 for(const [i,r] of records.entries()){
  await login(r.student,`demo-student-${String(i+1).padStart(2,'0')}`);await page.getByText('Your counsellor',{exact:true}).waitFor();assert((await page.locator('#identity-name').innerText()).includes(r.name));
  await route('/my-notes');assert.equal(await page.locator('.session-note').count(),3);assert((await page.locator('#workspace').innerText()).includes('Progress review:'));
  await route('/sharing');const approve=page.getByRole('button',{name:'Approve this referral',exact:true});if(['pending','revoked'].includes(r.stage))assert(await approve.isVisible());else assert.equal(await approve.count(),0);
  if(i===6){await page.screenshot({path:'evidence/presentation-student.png',fullPage:true});await page.setViewportSize({width:390,height:844});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await page.screenshot({path:'evidence/presentation-mobile.png',fullPage:true});await page.setViewportSize({width:1440,height:1000});}
 }
 await login('authority','demo-authority-01');assert.equal(await page.getByRole('link',{name:'Read referral',exact:true}).count(),3);const text=await page.locator('#workspace').innerText();for(const r of records){assert(!text.includes(r.name));assert(!text.includes(r.student_number));}await page.screenshot({path:'evidence/presentation-authority.png',fullPage:true});
 await page.locator('#logout-btn').click();assert.deepEqual(errors,[]);console.log('PASS presentation browser: 4 scoped counsellors, 12 students, 36 readable notes, correct sharing stages, anonymous Authority inbox, mobile layout.');
}finally{await browser.close();}
