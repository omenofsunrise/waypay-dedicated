package store

const page = `<!doctype html>
<html lang="ru"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Расширения · WayPay</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f6f7fa;color:#192637;font:15px/1.5 system-ui,sans-serif}
header{background:#152741;color:white}header div,main{max-width:980px;margin:auto;padding:21px 24px}header div,.line,.actions,form{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
header div{font-weight:700;font-size:19px}header span{font-size:14px;font-weight:400;color:#bed0e5}main{padding-top:44px}
h1{font-size:32px;letter-spacing:-.9px;line-height:1.2;margin:0 0 24px}h2{font-size:17px;margin:0}p{margin:5px 0;color:#526174}
input,button,select{font:inherit;border:1px solid #cdd5e0;border-radius:8px;background:white;padding:9px 14px;color:inherit}input{flex:1;min-width:140px}select{max-width:180px}
button{cursor:pointer;font-weight:550}button:hover{border-color:#3154ae}button.primary{color:white;background:#2254c4;border-color:#2254c4}button:disabled{opacity:.5;cursor:wait}
form,article,#operation{background:white;border:1px solid #dfe4ed;border-radius:13px;padding:20px;margin:12px 0}
.line{justify-content:space-between}.line>div:first-child{flex:1;min-width:170px;overflow-wrap:anywhere}
#operation{border-left:4px solid #315dd7;overflow-wrap:anywhere}#operation[data-state=succeeded]{border-color:#26936c}
#operation[data-state=failed],#operation[data-state=reverted],#operation[data-state=recovery_failed]{border-color:#bf473d}
#message{color:#a7352c;overflow-wrap:anywhere}.meta{font-size:13px;color:#516581}#exit{margin-left:auto;background:none;border:0;color:white;font-size:14px}
[hidden]{display:none!important}code{font-size:12px}#tools{margin:20px 0}.actions{gap:8px}@media(max-width:520px){header div,main{padding:16px}article,form,#operation{padding:14px}form label{width:100%}h1{font-size:27px;margin-bottom:16px}}
</style></head>
<body><header><div>WayPay <span>Управление инстансом</span><button hidden id="exit">Выйти</button></div></header>
<main><h1>Расширения</h1>
<form id="login"><label for="token">Токен администратора</label><input id="token" type="password" required autocomplete="off"><button class="primary">Войти</button></form>
<p id="message" role="alert"></p>
<section hidden id="store">
<a id="updates" hidden target="_blank" rel="noopener noreferrer">Версии ядра и автообновления</a>
<a id="market" hidden target="_blank" rel="noopener noreferrer">Открыть магазин Platform и лицензии</a>
<div id="operation" hidden aria-live="polite"></div>
<div class="line" id="tools"><input type="search" id="search" placeholder="Поиск по названию" aria-label="Поиск по названию"><button id="refresh">Обновить список</button></div>
<div id="list"></div></section></main>
<script>
const el=id=>document.getElementById(id)
const labels={queued:'В очереди',planning:'Загрузка и проверка зависимостей',migrating:'Применение миграций',restarting:'Перезапуск и проверка готовности',recovering:'Восстановление предыдущего набора',succeeded:'Готово',failed:'Операция отклонена',reverted:'Возвращён предыдущий набор',recovery_failed:'Ошибка восстановления'}
const actions={install:'Установить',update:'Обновить',disable:'Отключить',rollback:'Откатить'}
const names={install:'Установка',update:'Обновление',disable:'Отключение',rollback:'Откат'}
let token='',catalog=null,pending=false,timer,session=0,watch=0
function element(tag,text,cls=''){const node=document.createElement(tag);node.textContent=text;node.className=cls;return node}
function logout(){
  el('search').value='';saveSearch()
  session++;watch++;clearTimeout(timer);token='';catalog=null;pending=false
  el('list').replaceChildren();el('operation').hidden=true;el('store').hidden=true
  el('exit').hidden=true;el('login').hidden=false;el('message').textContent=''
}
async function request(path,body){
  const before=session
  const response=await fetch('/extensions/api/'+path,{method:body?'POST':'GET',headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined})
  const data=await response.json()
  if(before!==session)throw Error('')
  if(response.status===401||response.status===403)logout()
  if(!response.ok)throw Object.assign(Error(data.error),{status:response.status})
  return data
}
function draw(){
  el('refresh').disabled=pending
  if(!catalog)return
  el('updates').hidden=!catalog.updates_url
  if(catalog.updates_url)el('updates').href=catalog.updates_url
  el('market').hidden=!catalog.market_url
  if(catalog.market_url)el('market').href=catalog.market_url
  const list=el('list');list.replaceChildren()
  const installed=new Map(catalog.installed.map(x=>[x.id,x.version]))
  const releases=new Map()
  for(const item of catalog.releases||[]){
    if(!releases.has(item.id))releases.set(item.id,[])
    releases.get(item.id).push(item)
  }
  for(const id of new Set([...installed.keys(),...releases.keys()])){
    if(!id.includes(el('search').value.toLowerCase().trim()))continue
    const items=releases.get(id)||[],release=items[0],version=installed.get(id)
    const older=Object.hasOwn(catalog.older,id)?catalog.older[id]:[]
    const available=items.filter(item=>item.version!==version&&!older.includes(item.version))
    const row=element('article','','line'),info=element('div',''),buttons=element('div','','actions')
    const description=element('p',release?.description||'')
    info.append(element('h2',id),element('p',version?'Установлено · '+version:'Доступно для установки','meta'),description)
    function add(action,target,primary=false){
      const button=element('button',actions[action]+(target?' '+target:''),primary?'primary':'')
      button.disabled=pending
      button.onclick=()=>start({action,module:id,version:primary?target:undefined})
      buttons.append(button)
    }
    if(available.length>1){
      const select=element('select','')
      select.setAttribute('aria-label','Версия '+id)
      select.disabled=pending
      for(const item of available)select.add(new Option(item.version,item.version))
      select.onchange=()=>{description.textContent=available[select.selectedIndex].description||''}
      buttons.append(select)
      const action=version?'update':'install'
      const button=element('button',actions[action],'primary')
      button.disabled=pending
      button.onclick=()=>start({action,module:id,version:select.value})
      buttons.append(button)
    }else if(available.length)add(version?'update':'install',available[0].version,true)
    if(version){
      const prior=Object.hasOwn(catalog.previous,id)&&catalog.previous[id]
      const options=[...new Set([prior?.version,...older].filter(Boolean))]
      if(options.length){
        const select=element('select','')
        select.setAttribute('aria-label','Откат '+id)
        for(const v of options)select.add(new Option(v,v))
        const back=element('button','Откатить')
        back.disabled=select.disabled=pending
        back.onclick=()=>start({action:'rollback',module:id,version:select.value})
        buttons.append(select,back)
      }
      add('disable')
    }
    row.append(info,buttons);list.append(row)
  }
  if(!list.children.length)list.append(element('p','Расширений не найдено'))
}
async function refresh(restore=true){
  const generation=watch
  try{
    const latest=await request('catalog')
    if(generation!==watch)return
    catalog=latest
    el('message').textContent=catalog.warning
    el('login').hidden=true;el('exit').hidden=false;el('store').hidden=false
    const id=catalog.current?.id||(restore&&new URLSearchParams(location.search).get('operation'))
    pending=!!catalog.current
    draw()
    if(id)track(id)
  }catch(e){el('message').textContent=e.message}
}
async function start(change){
  if(pending)return
  watch++;clearTimeout(timer);pending=true;draw();el('message').textContent=''
  try{
    const op=await request('operations',change)
    track(op.id)
  }catch(e){pending=false;draw();el('message').textContent=e.message}
}
function track(id){
  clearTimeout(timer)
  history.replaceState(null,'','?operation='+encodeURIComponent(id))
  poll(id,++watch)
}
async function poll(id,generation){
  try{
    const op=await request('operations/'+encodeURIComponent(id))
    if(generation!==watch)return
    const panel=el('operation');panel.hidden=false;panel.dataset.state=op.state
    panel.replaceChildren(element('strong',op.module+' · '+labels[op.state]),element('p',names[op.action]+(op.version?' '+op.version:'')),element('code',op.id))
    if(op.detail)panel.append(element('p',op.detail))
    const wasPending=pending
    pending=!['succeeded','failed','reverted','recovery_failed'].includes(op.state)
    draw()
    if(pending)timer=setTimeout(()=>poll(id,generation),900)
    else if(wasPending)await refresh(false)
  }catch(e){
    el('message').textContent=e.message
    if(token&&generation===watch&&e.status!==404)timer=setTimeout(()=>poll(id,generation),2000)
  }
}
el('login').onsubmit=e=>{e.preventDefault();token=el('token').value.trim();el('token').value='';refresh()}
const searchKey='waypay.store.search.v1'
try {el('search').value=sessionStorage.getItem(searchKey)||''} catch {}
function saveSearch(){
  try {
    if(el('search').value)sessionStorage.setItem(searchKey,el('search').value)
    else sessionStorage.removeItem(searchKey)
  } catch {}
}
el('exit').onclick=logout
el('refresh').onclick=refresh
el('search').oninput=()=>{saveSearch();draw()}
</script></body></html>`
