import {randomBytes} from 'node:crypto'
// Run against a built Jinhuan website checkout. No credentials or databases
// from the checkout are used. Both the server and test users are disposable.
import http from 'node:http'
import {spawn} from 'node:child_process'
import {once} from 'node:events'
import {symlinkSync,mkdtempSync,mkdirSync,readFileSync,writeFileSync,readdirSync,rmSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join,resolve} from 'node:path'
import {createServer} from 'node:net'
import {DatabaseSync} from 'node:sqlite'
import {setTimeout as delay} from 'node:timers/promises'
import {pathToFileURL} from 'node:url'

const site=resolve(process.argv[2])
const password=await import(pathToFileURL(join(site,'src/services/password.ts')))
const {TITLE_COLLECTION}=await import(pathToFileURL(join(site,'src/shared/title-collection.ts')))
const host='127.0.0.1'
const listener=createServer().listen(0,host)
await once(listener,'listening')
const port=listener.address().port
await new Promise(done=>listener.close(done))
const origin='http://'+host+':'+port
const root=mkdtempSync(join(tmpdir(),'jinhuan-test-'))
const pepper='local-disposable-test-pepper-for-fixture'
let server,db,proxy
try {
 mkdirSync(join(root,'config'))
 mkdirSync(join(root,'logs'))
 mkdirSync(join(root,'data/db'),{recursive:true})
 writeFileSync(join(root,'config/.env'),['PASSWORD_PEPPER='+pepper,'RATE_LIMIT=off','MAIN_ACTIVATION=off','ADMIN_USER_IDS=701','LDC_ENCRYPTION_KEY='+randomBytes(32).toString('base64'),'AI_BASE_URL=https://guess-fixture.invalid/v1','AI_MODEL=fixture','AI_API_KEY=fixture',''].join('\n'))
 const {R2Bucket}=await import(pathToFileURL(join(site,'server/r2.mjs')))
 const bucket=new R2Bucket(join(root,'data/storage'))
 await bucket.put('community-skins/catalog.json', JSON.stringify({schemaVersion:1,source:'fixture',entries:[]}))
 db=new DatabaseSync(join(root,'data/db/meme-hall.sqlite'))
 db.exec(readFileSync(join(site,'schema.sql'),'utf8'))
 const extra=['0180','0182','0183','0202','0203','0204','0220']
 for(const f of readdirSync(join(site,'migrations')).sort()){
  if(f.endsWith('.sql')&&(extra.includes(f.slice(0,4))||f>='0222'))db.exec(readFileSync(join(site,'migrations',f),'utf8'))
 }
 db.exec("INSERT INTO chat_groups(id,name,created_at) VALUES(1,'匿名群',unixepoch()-900),(8,'测试群',unixepoch()-900)")
 db.exec("INSERT OR REPLACE INTO site_settings VALUES('auth.open','on',unixepoch())")
 db.exec("INSERT OR REPLACE INTO site_settings VALUES('ai.enabled','on',unixepoch())")
 for(let id=701;id<=710;id++){
  db.prepare("INSERT INTO users(id,username,kind,trust_level,is_admin,created_at,updated_at) VALUES(?,?,'user',2,?,unixepoch()-900000,unixepoch())").run(id,'fixture-'+id,Number(id===701))
  db.prepare('INSERT INTO chat_members(group_id,user_id,joined_at) VALUES(8,?,unixepoch()-600),(1,?,unixepoch()-600)').run(id,id)
  if([702,703,705,706,707,708].includes(id)){
   db.prepare("INSERT INTO identities(provider,subject,user_id,created_at) VALUES('password',?,?,unixepoch())").run(id===702?'testuser':id===703?'testpeer':'voter'+id,id)
   db.prepare('INSERT INTO passwords VALUES(?,?,unixepoch())').run(id,await password.hashPassword('demo-local-pass',pepper))
   db.prepare('INSERT INTO coin52_wallets(user_id,balance,updated_at) VALUES(?,100000,unixepoch())').run(id)
  }
 }
 db.exec("INSERT INTO abyss_roulette_grants(group_id,user_id,match_id,expires_at,remaining) VALUES(8,706,lower(hex(randomblob(16))),unixepoch()+600,2)")
 for(let day=1;day<=15;day++)db.prepare("INSERT OR IGNORE INTO site_activity_login_days VALUES(702,(unixepoch()+28800)/86400-?)").run(day)
 db.exec("INSERT OR REPLACE INTO site_activity_chat_totals VALUES(702,252)")
 db.exec("UPDATE users SET role='gadmin' WHERE id=703")
 for(const title of TITLE_COLLECTION.filter(x=>x.enabled&&!x.limited&&!x.newcomer&&!x.commemorative).slice(0,4)){
  db.prepare('INSERT INTO instant_card_pools(title,owner_id,created_at,updated_at) VALUES(?,701,unixepoch(),unixepoch())').run(title.id)
 }
 // Separately deployed sticker index is absent from a source checkout.
 // Supply its favorites tab in the disposable client tree only.
 const client=join(root,'client')
 mkdirSync(join(client,'stickers'),{recursive:true})
 for(const folder of ['', 'stickers']){
  for(const name of readdirSync(join(site,'public',folder))){
   if(!folder&&['stickers','ship-it'].includes(name)||folder&&name==='packs.json')continue
   symlinkSync(join(site,'public',folder,name),join(client,folder,name))
  }
 }
 writeFileSync(join(client,'stickers','packs.json'),JSON.stringify([{key:'muscle',label:'收藏',ext:'webp',items:['sample']}]))
 // Build the iframe entry too. The public directory contains only its audio.
 const ship=join(client,'ship-it')
 mkdirSync(ship)
 symlinkSync(join(site,'public','ship-it','audio'),join(ship,'audio'))
 const {build}=await import(pathToFileURL(join(site,'node_modules/esbuild/lib/main.js')))
 await build({entryPoints:[join(site,'web/ship-it/src/main.js')],outfile:join(ship,'main.js'),bundle:true,format:'esm',target:'esnext',define:{'import.meta.env':'{}'}})
 writeFileSync(join(ship,'index.html'),readFileSync(join(site,'web/ship-it/index.html'),'utf8').replace('./src/main.js','./main.js'))
 server=spawn(process.execPath,['--import',resolve('scripts/local-ai.mjs'),'server/main.mjs'],{cwd:site,env:{PATH:process.env.PATH,HOST:host,PORT:String(port),MEME_ROOT:root,CLIENT_DIR:client,DISABLE_CRON:'1',CHAT_REALTIME_GROUPS:'8'},stdio:['ignore','ignore','inherit']})
 for(let n=0;n<120;n++){
  if(server.exitCode!==null||n===119)throw Error('Local server startup failed')
  if(await fetch(origin+'/api/me').then(r=>r.ok).catch(()=>false))break
  await delay(100)
 }
 // Web login uses the same disposable account in a fresh browser.
 const login=await fetch(origin+'/api/auth/password-login',{method:'POST',headers:{origin,'content-type':'application/json'},body:JSON.stringify({login:'testuser',password:'demo-local-pass'})})
 if(!login.ok)throw Error('Local web fixture could not sign in')
 const cookies=login.headers.getSetCookie()
 await login.arrayBuffer()
 proxy=http.createServer((req,res)=>{
  if(req.url==='/login'){
   res.writeHead(200,{'content-type':'text/html','set-cookie':cookies})
   res.end('Local test session')
   return
  }
  const headers={...req.headers,host:host+':'+port}
  if(headers.origin)headers.origin=origin
  if(headers.referer)headers.referer=origin+'/'
  const backend=http.request(origin+req.url,{method:req.method,headers},reply=>{
   res.writeHead(reply.statusCode,reply.headers)
   reply.pipe(res)
  })
  backend.on('error',()=>res.destroy())
  req.pipe(backend)
 })
 proxy.on('upgrade',(req,socket,head)=>{
  const backend=http.request(origin+req.url,{headers:{...req.headers,origin,host:host+':'+port}})
  backend.on('error',()=>socket.destroy())
  backend.on('upgrade',(reply,peer,rest)=>{
   socket.write('HTTP/1.1 101 Switching Protocols\r\n'+Object.entries(reply.headers).map(([k,v])=>k+': '+v+'\r\n').join('')+'\r\n')
   if(rest.length)socket.write(rest)
   if(head.length)peer.write(head)
   socket.on('error',()=>peer.destroy())
   peer.on('error',()=>socket.destroy())
   socket.pipe(peer).pipe(socket)
  })
  backend.end()
 })
 proxy.listen(0,host)
 await once(proxy,'listening')
 const web='http://'+host+':'+proxy.address().port
 const command=process.argv[3]==='--pty'
  ? ['python3','scripts/terminal-test.py']
  : ['go','test','-count=1','-timeout','5m','-v',...process.argv.slice(3),'./...']
 const test=spawn(command[0],command.slice(1),{stdio:'inherit',env:{...process.env,JH_TEST_NATIVE_SITE:origin,JH_TEST_LOCAL_SITE:web,JH_TEST_PEER_SITE:origin}})
 const [code]=await once(test,'exit')
 process.exitCode=code??1
} finally {
 proxy?.close()
 if(server?.exitCode===null){const done=once(server,'exit');server.kill('SIGKILL');await done}
 db?.close()
 rmSync(root,{recursive:true,force:true})
}
