package main

import (
	"crypto/rand"
	"html/template"
	"net/http"
)

func (app application) connect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	nonce := rand.Text()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Войдите через Waypay Platform", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if r.URL.RawQuery != "" || r.ParseForm() != nil || len(r.PostForm["access_token"]) != 1 {
		http.Error(w, "Некорректный запрос", 400)
		return
	}
	token := r.PostForm.Get("access_token")
	user, err := app.auth.Verify(r.Context(), token)
	if err != nil || !user.Local || !user.Owner {
		http.Error(w, "Войдите через Waypay Platform как владелец", 403)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	ownerPage.Execute(w, map[string]string{"Nonce": nonce, "Instance": app.cfg.AuthAudience, "Version": version, "Token": token, "Owner": user.ID})
}

var ownerPage = template.Must(template.New("connect").Parse(`<!doctype html>
<html lang="ru"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Waypay Dedicated · Доступ владельца</title>
<style nonce="{{.Nonce}}">
body{margin:0;background:#f3f6fa;font:16px/1.5 system-ui;color:#19283b}
main{max-width:640px;margin:6vh auto;padding:24px;overflow-wrap:anywhere}
article{background:white;border:1px solid #dfe7ef;padding:clamp(16px,5vw,36px);margin-top:24px;border-radius:20px}
h1{font-size:clamp(24px,5vw,34px);line-height:1.2}b{color:#067661}dt,p{color:#50637a}
dd{font:15px/1.5 monospace;margin:4px 0 16px}
button{font:inherit;background:#126659;border:0;border-radius:10px;padding:12px 20px;color:white;cursor:pointer}
</style>
<main><strong>Waypay / Dedicated</strong><article><b>Доступ владельца</b>
<h1>Инстанс готов</h1><dl><dt>Инстанс</dt><dd>{{.Instance}}</dd><dt>Владелец</dt><dd>{{.Owner}}</dd>
<dt>Версия ядра</dt><dd>{{.Version}}</dd></dl>
<button id="check">Проверить права в API</button><p id="result" role="status">Для повторного входа откройте инстанс через платформу. Токен действует до пяти минут.</p></article></main>
<script nonce="{{.Nonce}}">
document.querySelector('#check').onclick=async()=>{
 const out=document.querySelector('#result')
 try{
  const res=await fetch('/employees/me',{redirect:'error',headers:{Authorization:'Bearer '+{{.Token}}}})
  if(!res.ok)throw Error()
  const info=await res.json()
  out.textContent='Доступные права · '+info.permissions.join(', ')
 }catch{out.textContent='Не удалось проверить доступ. Войдите снова через платформу.'}
}
</script></html>`))
