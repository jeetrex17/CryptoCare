import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp,rm,mkdir} from 'node:fs/promises';
import {createServer} from 'node:net';
import os from 'node:os';
import path from 'node:path';
const tmp=await mkdtemp(path.join(os.tmpdir(),'cryptocare-usability-'));
const reservation=createServer();await new Promise(r=>reservation.listen(0,'127.0.0.1',r));const port=reservation.address().port;await new Promise(r=>reservation.close(r));
const base='http://127.0.0.1:'+port;
const child=spawn('./bin/cryptocare-server',[],{env:{...process.env,CRYPTOCARE_DB:path.join(tmp,'db.json'),CRYPTOCARE_ADDR:'127.0.0.1:'+port,CRYPTOCARE_WEB:path.resolve('web')},stdio:'ignore'});
let browser;
try{
 let ready=false;for(let i=0;i<200;i++){try{await fetch(base);ready=true;break;}catch{await new Promise(r=>setTimeout(r,50));}}assert(ready,'server startup');
 browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});
 const page=await browser.newPage({viewport:{width:1440,height:1000}});const errors=[];page.on('pageerror',e=>errors.push(e.message));await mkdir('evidence',{recursive:true});
 await page.goto(base);await page.locator('#login-form').waitFor();assert.equal(await page.locator('#roles a').count(),0);
 // The password control must be next to its label, not at the far edge of a stretched field.
 for(const width of [320,390,768,1024,1440,1920]){
  await page.setViewportSize({width,height:900});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  const card=await page.locator('.access-card').boundingBox(),password=await page.locator('#password').boundingBox(),toggle=await page.locator('#password-toggle').boundingBox();
  assert(card.width<=445);assert(toggle.x-password.x<135);assert(toggle.y<password.y);assert.equal(await page.locator('#workspace img, #workspace svg, #workspace canvas').count(),0);
 }
 await page.setViewportSize({width:1440,height:1000});
 await page.locator('#username').fill('counsellor');await page.locator('#password').fill('wrong-demo-password');await page.locator('#access-hint').getByText('Ready. Press Enter to sign in.',{exact:true}).waitFor();
 await page.locator('#password').evaluate(el=>{el.focus();el.setSelectionRange(2,5);});await page.locator('#password-toggle').click();
 assert.equal(await page.locator('#password').getAttribute('type'),'text');assert.equal(await page.locator(':focus').getAttribute('id'),'password');assert.deepEqual(await page.locator('#password').evaluate(el=>[el.selectionStart,el.selectionEnd]),[2,5]);
 await page.locator('#password-toggle').click();assert.equal(await page.locator('#password').getAttribute('type'),'password');
 await page.locator('#password').dispatchEvent('keydown',{key:'CapsLock',modifierCapsLock:true});assert(await page.locator('#caps-lock').isVisible());await page.locator('#password').dispatchEvent('keyup',{key:'CapsLock',modifierCapsLock:false});assert(await page.locator('#caps-lock').isHidden());
 await page.locator('#password').press('Enter');await page.locator('#notice[role=alert]').waitFor();assert.equal(await page.locator('#username').inputValue(),'counsellor');assert.equal(await page.locator('#password').inputValue(),'');assert.equal(await page.locator(':focus').getAttribute('id'),'password');
 // Crypto exports must use the supplied account/keyring, independent of the page's login state.
 assert(await page.evaluate(async()=>{const {makeKeyPair,seal,open}=await import('/app.js');const ring={standalone:await makeKeyPair()};const e=await seal({text:'isolated crypto round trip'},['standalone'],ring);return (await open(e,'standalone',ring)).text==='isolated crypto round trip';}));
 await page.locator('#password').fill('demo-counsellor-01');await page.locator('#password').press('Enter');await page.locator('#create-form').waitFor();
 assert.equal(await page.locator('#identity-name').innerText(),'Dr. Asha Mehta');assert.equal(await page.locator('#refresh-btn').count(),0);
 await page.locator('#note').fill('Unsent case summary.');
 const nativePrompt=page.waitForEvent('dialog');const reloadAttempt=page.reload().catch(()=>{});const leaveDialog=await nativePrompt;assert.equal(leaveDialog.type(),'beforeunload');await leaveDialog.dismiss();await reloadAttempt;assert.equal(await page.locator('#note').inputValue(),'Unsent case summary.');
 await page.locator('.brand').click();await page.locator('#discard-dialog').waitFor();await page.locator('#keep-editing').click();assert.equal(await page.locator('#note').inputValue(),'Unsent case summary.');
 await page.locator('.brand').click();await page.locator('#discard-changes').click();await page.waitForFunction(()=>document.querySelector('#note')?.value==='');
 await page.locator('#note').fill('Saved initial case summary.');await page.getByRole('button',{name:'Create case',exact:true}).click();await page.getByText('Saved initial case summary.',{exact:true}).waitFor();const firstCase=await page.locator('#case-picker').inputValue();assert.equal(await page.locator('.flow-steps').count(),0);
 await page.locator('#session-text').fill('Keep this unsent meeting draft.');await page.locator('#new-case-btn').click();await page.locator('#discard-dialog').waitFor();await page.locator('#keep-editing').click();assert.equal(await page.locator('#session-text').inputValue(),'Keep this unsent meeting draft.');assert.equal(await page.locator('#case-picker').inputValue(),firstCase);
 // Escape cancels navigation without discarding the actual form data.
 await page.locator('#new-case-btn').click();await page.keyboard.press('Escape');assert.equal(await page.locator('#session-text').inputValue(),'Keep this unsent meeting draft.');
 await page.locator('#new-case-btn').click();await page.locator('#discard-changes').click();await page.locator('#create-form').waitFor();assert.equal(await page.locator('#case-picker').inputValue(),'new');assert(await page.locator('#new-case-btn').isDisabled());
 await page.locator('#note').fill('Another unsent summary.');await page.locator('#case-picker').selectOption(firstCase);await page.locator('#discard-dialog').waitFor();await page.locator('#keep-editing').click();assert.equal(await page.locator('#case-picker').inputValue(),'new');assert.equal(await page.locator('#note').inputValue(),'Another unsent summary.');
 await page.locator('#case-picker').selectOption(firstCase);await page.locator('#discard-changes').click();await page.locator('#session-text').waitFor();
 // A successful save resets the guard, so ordinary navigation does not prompt unnecessarily.
 await page.locator('#session-date').fill('2026-10-15');await page.locator('#session-text').fill('A saved meeting note.');await page.getByRole('button',{name:'Add meeting note',exact:true}).click();await page.getByText('A saved meeting note.',{exact:true}).waitFor();assert.equal(await page.locator('#session-date').inputValue(),'2026-10-15');assert.equal(await page.locator(':focus').getAttribute('id'),'session-text');await page.locator('.brand').click();await page.waitForFunction(()=>!document.querySelector('#workspace').inert);assert(await page.locator('#discard-dialog').isHidden());
 for(const width of [320,390,768,1024,1440,1920]){await page.setViewportSize({width,height:900});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert(await page.locator('.identity').isVisible());}
 await page.setViewportSize({width:1440,height:1000});await page.evaluate(()=>window.scrollTo(0,0));await page.screenshot({path:'evidence/redesign-counsellor-desktop.png',fullPage:true});await page.setViewportSize({width:390,height:844});await page.evaluate(()=>window.scrollTo(0,0));await page.screenshot({path:'evidence/redesign-counsellor-mobile.png',fullPage:true});
 await page.locator('#session-text').fill('Do not lose this during logout.');
 const popupReady=page.waitForEvent('popup');await page.locator('.account-actions a[href="/verify.html"]').click();const auditTab=await popupReady;await auditTab.getByRole('heading',{name:'Verify local chain',exact:true}).waitFor();assert(await auditTab.evaluate(()=>window.opener===null));assert.equal(await page.locator('#session-text').inputValue(),'Do not lose this during logout.');assert(await page.locator('#discard-dialog').isHidden());await auditTab.close();
 await page.locator('#logout-btn').click();await page.locator('#discard-dialog').waitFor();await page.locator('#keep-editing').click();assert.equal(await page.locator('#session-text').inputValue(),'Do not lose this during logout.');await page.locator('#logout-btn').click();await page.locator('#discard-changes').click();await page.locator('#login-form').waitFor();assert.equal(await page.locator('#username').inputValue(),'');assert.equal(await page.locator('#password').inputValue(),'');
 await page.emulateMedia({reducedMotion:'reduce'});const reduced=await page.locator('.sign-in-button').evaluate(el=>getComputedStyle(el).transitionDuration);assert(reduced.split(',').every(x=>parseFloat(x)===0));
 assert.deepEqual(errors,[]);console.log('PASS usability: compact reachable Show, pointer/keyboard password access, Caps Lock, retry without losing username, independent crypto, draft-safe browser reload/refresh/case switching/new case/logout, successful-save reset, separate audit tab without opener, reduced motion, 320–1920px layouts.');
}finally{if(browser)await browser.close();child.kill();await new Promise(r=>(child.exitCode!==null||child.signalCode!==null)?r():child.once('exit',r));await rm(tmp,{recursive:true,force:true});}
