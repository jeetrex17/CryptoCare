// Fictional presentation records. All mutations use normal authenticated APIs;
// encryption and per-account consent match the browser's protocol.
import {webcrypto as crypto} from 'node:crypto';
import {writeFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
const [base,marker]=process.argv.slice(2);
if(!base||!marker||!/^http:\/\/(localhost|127\.0\.0\.1):\d+$/.test(base))throw Error('Local server URL and completion marker required');
const enc=new TextEncoder(), b64=b=>Buffer.from(b).toString('base64'), unb64=s=>Buffer.from(s,'base64');
const students=[
 ['student','Maya Raman','STU-1042','counsellor','released','Settling into a demanding semester while balancing coursework and family responsibilities. The student would like support with prioritising tasks and rebuilding a consistent study routine.','Please explain the process for requesting a short extension on coursework while a student works on a manageable study plan.'],
 ['student-2','Arjun Shah','STU-1043','counsellor','pending','Experiencing presentation anxiety in group seminars. The student is motivated to practise speaking in smaller settings and develop confidence through gradual participation.','Please advise whether a smaller presentation setting or an alternative participation format can be considered for an upcoming assessment.'],
 ['student-3','Leena Rao','STU-1044','counsellor-2','approved','Adjusting to campus life after moving away from home. The student is exploring ways to build social connections while maintaining healthy sleep and study habits.','Please share the process for accessing peer mentoring and small group transition support without requiring disclosure of counselling records.'],
 ['student-4','Aarav Menon','STU-1045','counsellor','private','Finding it difficult to balance laboratory deadlines with club commitments. The student wants to set realistic weekly goals and protect time for rest.',null],
 ['student-5','Isha Patel','STU-1046','counsellor-2','released','Managing examination stress and a tendency to postpone difficult revision tasks. The student is developing a short daily revision routine and practising grounding techniques.','Please provide information about quiet revision spaces and the process for requesting a brief academic planning consultation.'],
 ['student-6','Kabir Sethi','STU-1047','counsellor-2','revoked','Returning to classes after a period of personal difficulty. The student is reviewing workload expectations and prefers to decide carefully what support information is shared.','Please explain the options for a phased return to regular coursework and a flexible submission schedule.'],
 ['student-7','Ananya Bose','STU-1048','counsellor-3','pending','Feeling overwhelmed by competing deadlines in the first semester. The student is working on breaking large assignments into smaller steps and asking for help earlier.','Please advise on arranging a brief study skills consultation and the procedure for discussing overlapping assignment deadlines.'],
 ['student-8','Rohan Nair','STU-1049','counsellor-3','private','Seeking support with confidence after a disappointing assessment result. The student is identifying strengths and creating a realistic plan for the next assessment.',null],
 ['student-9','Meera Joshi','STU-1050','counsellor-3','approved','Balancing academic responsibilities with a long commute. The student is exploring practical routines to reduce fatigue and make better use of time on campus.','Please explain whether access to recorded teaching materials or a more flexible tutorial slot can be considered.'],
 ['student-10','Dev Malhotra','STU-1051','counsellor-4','released','Preparing for placement interviews while completing final year coursework. The student would like support with time management and maintaining a sustainable routine.','Please share the process for booking a career preparation appointment and discussing a coursework deadline that overlaps with an interview.'],
 ['student-11','Sara Khan','STU-1052','counsellor-4','pending','Working on assertive communication during group projects. The student wants to express boundaries clearly and take part in resolving disagreements constructively.','Please provide information about facilitated group project discussions and the process for requesting mediation support.'],
 ['student-12','Neel Deshmukh','STU-1053','counsellor-4','private','Rebuilding study habits after changing courses. The student is identifying learning strategies that suit the new subject and establishing a steady weekly timetable.',null],
];
const progress=[
 ['Created a weekly task list with protected rest time. The student has started separating urgent tasks from tasks that can wait.','The student completed the first two planned study blocks and feels more confident asking for help with deadlines.'],
 ['Practised a two-minute introduction in a supportive setting and identified a breathing exercise to use before speaking.','The student contributed one point during a group discussion and wants to build on that progress gradually.'],
 ['Identified two campus activities that match the student’s interests and agreed on a consistent bedtime target.','The student attended a small group activity and found it easier to maintain regular contact with a peer.'],
 ['Mapped laboratory deadlines against club commitments and agreed to reduce one optional activity this week.','The student reported fewer last-minute tasks and is keeping one evening free for recovery.'],
 ['Built a revision plan using short timed blocks and practised a grounding exercise before a sample question.','The student completed several short revision sessions and is reviewing progress without comparing it with peers.'],
 ['Discussed a phased workload plan and the student’s preference to review any referral wording before sharing.','The student withdrew approval of the proposed referral. We agreed that no release will occur while consent is withdrawn and that any revision needs a new review.'],
 ['Broke an upcoming assignment into research, outline and draft milestones with realistic target dates.','The student completed the outline on time and identified a peer study session as a useful source of accountability.'],
 ['Reviewed feedback from the last assessment and identified specific skills to practise before the next one.','The student completed a practice task and was able to recognise improvement rather than focusing only on the earlier result.'],
 ['Reviewed the weekly commute and identified a practical study window between campus appointments.','The student reported less fatigue after changing one travel routine and preparing materials the evening before.'],
 ['Scheduled interview practice alongside coursework and agreed on a clear stopping time for preparation each evening.','The student completed a mock interview and found that a realistic daily schedule reduced last-minute pressure.'],
 ['Practised stating a boundary and making a clear request during a simulated group project discussion.','The student used an agreed communication phrase in a project meeting and reported a more constructive response from peers.'],
 ['Compared revision methods for the new course and selected retrieval practice for two short sessions this week.','The student is following a steadier timetable and can identify which study methods help with the new subject.']
];
const counsellors={counsellor:'Dr. Asha Mehta','counsellor-2':'Dr. Rohan Desai','counsellor-3':'Dr. Nisha Kapoor','counsellor-4':'Dr. Vikram Sen'};
const cache=new Map();
async function api(path,token,data){const r=await fetch(base+'/api/'+path,{method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(token?{Authorization:'Bearer '+token}:{})},...(data===undefined?{}:{body:JSON.stringify(data)})});const v=await r.json();if(!r.ok)throw Error(`${path}: ${r.status} ${v.error}`);return v;}
async function login(id){if(cache.has(id))return cache.get(id);const n=id.includes('-')?id.split('-').at(-1):'1';const password=`demo-${id.startsWith('counsellor')?'counsellor':'student'}-${n.padStart(2,'0')}`;const session=await api('login',null,{username:id,password});const token=session.token;const {public_keys}=await api('keys/public',token);const keys={};for(const [owner,spki] of Object.entries(public_keys))keys[owner]={publicKey:await crypto.subtle.importKey('spki',unb64(spki),{name:'RSA-OAEP',hash:'SHA-256'},true,['wrapKey'])};const {key}=await api('keys/me',token);const material=await crypto.subtle.importKey('raw',enc.encode(password),'PBKDF2',false,['deriveKey']);const unlock=await crypto.subtle.deriveKey({name:'PBKDF2',salt:unb64(key.salt),iterations:key.iterations,hash:'SHA-256'},material,{name:'AES-GCM',length:256},false,['decrypt']);const raw=await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(key.iv),additionalData:enc.encode(id)},unlock,unb64(key.encrypted_private_key));try{keys[id].privateKey=await crypto.subtle.importKey('pkcs8',raw,{name:'RSA-OAEP',hash:'SHA-256'},false,['unwrapKey']);}finally{new Uint8Array(raw).fill(0);}const s={token,keys};cache.set(id,s);return s;}
async function seal(value,recipients,s){const key=await crypto.subtle.generateKey({name:'AES-GCM',length:256},true,['encrypt','decrypt']);const iv=crypto.getRandomValues(new Uint8Array(12));const ciphertext=await crypto.subtle.encrypt({name:'AES-GCM',iv},key,enc.encode(JSON.stringify(value)));const wrapped_keys={};for(const id of recipients)wrapped_keys[id]=b64(await crypto.subtle.wrapKey('raw',key,s.keys[id].publicKey,{name:'RSA-OAEP'}));return {algorithm:'AES-256-GCM+RSA-OAEP-SHA256',iv:b64(iv),ciphertext:b64(ciphertext),wrapped_keys};}
async function open(envelope,id,s){const key=await crypto.subtle.unwrapKey('raw',unb64(envelope.wrapped_keys[id]),s.keys[id].privateKey,{name:'RSA-OAEP'},{name:'AES-GCM',length:256},false,['decrypt']);return JSON.parse(new TextDecoder().decode(await crypto.subtle.decrypt({name:'AES-GCM',iv:unb64(envelope.iv)},key,unb64(envelope.ciphertext))));}
const random=kind=>kind+'_'+crypto.randomUUID().replaceAll('-','');
for(let i=0;i<300;i++){try{const r=await fetch(base);if(r.ok)break;}catch{}if(i===299)throw Error('Presentation server failed to start');await new Promise(r=>setTimeout(r,100));}
// Refuse to seed over any existing content, even if the completion marker is lost.
for(const id of Object.keys(counsellors)){const s=await login(id),state=await api('state',s.token);assert.equal(state.cases.length,0,'Presentation database already has records; refusing to overwrite or duplicate them');}
const manifest=[];
const today=new Date();const date=days=>new Date(today.getTime()-days*86400000).toISOString().slice(0,10);
for(const [index,[id,name,number,counsellor,stage,summary,request]] of students.entries()){
 const c=await login(counsellor),case_id=random('case');const recipients=[id,counsellor];
 await api('case',c.token,{case_id,student_id:id,envelope:await seal({name,student_id:number,note:summary},recipients,c)});
 const notes=[
 `Initial meeting: ${summary} We agreed to focus on one achievable change this week. The student chose to track their routine and note which situations feel most manageable.`,
 'Follow-up meeting: '+progress[index][0],
 'Progress review: '+progress[index][1]+' We agreed to review the plan at the next appointment.'
 ];
 for(let n=0;n<3;n++)await api('notes',c.token,{case_id,note_id:random('note'),envelope:await seal({date:date(21-n*7+index%3),text:notes[n]},recipients,c)});
 if(request){const proposal_id=random('proposal');await api('consent-request',c.token,{case_id,proposal_id,envelope:await seal({request},recipients,c)});
  if(['approved','released','revoked'].includes(stage)){const st=await login(id);await api('consent',st.token,{case_id,proposal_id,granted:true,envelope:await seal({request},['authority',counsellor],st)});if(stage==='revoked')await api('consent',st.token,{case_id,proposal_id,granted:false});if(stage==='released'){const approved=await api('referral-preview?case_id='+case_id,c.token);await api('referral',c.token,{case_id,envelope:approved.envelope});}}
 }
 // Verify every student's own view and encrypted content before calling it ready.
 const st=await login(id),record=await api('case?case_id='+case_id,st.token);assert.deepEqual(await open(record.envelope,id,st),{name,student_id:number,note:summary});
 const notesView=await api('notes?case_id='+case_id,st.token);assert.equal(notesView.notes.length,3);for(const [n,entry] of notesView.notes.entries()){assert.equal((await open(entry.envelope,id,st)).text,notes[n]);}
 manifest.push({student:id,name,student_number:number,counsellor,stage,case_id});console.log(`Prepared ${name}: ${stage}`);
}
// Verify all four assignments and cross-counsellor isolation.
for(const [id] of Object.entries(counsellors)){const c=await login(id),state=await api('state',c.token);assert.equal(state.cases.length,3);assert(state.cases.every(x=>x.counsellor_id===id));const other=manifest.find(x=>x.counsellor!==id);const r=await fetch(base+'/api/case?case_id='+other.case_id,{headers:{Authorization:'Bearer '+c.token}});assert.equal(r.status,404);}
// Authority must have exactly the three released referrals and no identity fields.
const authority=await api('login',null,{username:'authority',password:'demo-authority-01'});const visible=await api('state',authority.token);assert.equal(visible.cases.length,3);assert(visible.cases.every(x=>Object.keys(x).join(',')==='case_id'));
for(const s of cache.values())await api('logout',s.token,{});await api('logout',authority.token,{});
await writeFile(marker,JSON.stringify({fictional:true,created:new Date().toISOString(),students:12,counsellors:4,notes:36,records:manifest},null,2),{flag:'wx',mode:0o600});
console.log('Presentation verified: 12 cases, 36 notes, 3 awaiting consent, 2 approved, 3 released, 1 revoked and 3 private.');
