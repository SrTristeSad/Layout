package gateway

import (
 "context"
 "net/http"
 "strings"
 "sync"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
)
type PlatformSource interface{Get(context.Context)(platformconfig.Config,error)}
// Config snapshots are valid for two seconds. A single refresh is allowed
// at once; after expiry failure denies governed requests, never using stale
// settings. No config fetch is required for the recovery routes.
func WithPlatformConfig(next http.Handler,source PlatformSource)http.Handler{
 mux,ok:=next.(*http.ServeMux)
 if !ok{panic("platform middleware requires gateway mux")}
 var mu sync.Mutex
 var config platformconfig.Config
 var until time.Time
 var refreshFailure bool
 get:=func(ctx context.Context)(platformconfig.Config,bool){
  mu.Lock();defer mu.Unlock()
  if time.Now().Before(until){return config,!refreshFailure}
  check,cancel:=context.WithTimeout(ctx,time.Second);defer cancel()
  v,err:=source.Get(check)
  if err!=nil||!v.Valid(){config=platformconfig.Config{};refreshFailure=true;until=time.Now().Add(time.Second);return config,false}
  config=v;refreshFailure=false;until=time.Now().Add(2*time.Second);return config,true
 }
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  // Classify matched patterns rather than raw URL text, including escaped
  // segments. Redirect/unknown patterns cannot execute a governed action.
  _,pattern:=mux.Handler(r)
  if pattern==""||pattern=="GET /healthz"||strings.Contains(pattern," /api/v1/admin/"){next.ServeHTTP(w,r);return}
  switch pattern{
  case "POST /api/v1/identity/appeals/login","POST /api/v1/identity/appeals/logout","GET /api/v1/moderation/appeals/warnings","POST /api/v1/moderation/appeals/warnings/{id}","POST /api/v1/identity/login","POST /api/v1/identity/logout","POST /api/v1/identity/logout-all","GET /api/v1/identity/me","GET /api/v1/identity/permissions","POST /api/v1/identity/password/reset/request","POST /api/v1/identity/password/reset/confirm","POST /api/v1/identity/email/verification/request","POST /api/v1/identity/email/verification/confirm","POST /api/v1/identity/mfa/setup","POST /api/v1/identity/mfa/confirm","POST /api/v1/identity/mfa/disable":
   next.ServeHTTP(w,r);return
  }
  cfg,ok:=get(r.Context());if !ok{httpkit.JSON(w,503,map[string]string{"error":"settings_unavailable"});return}
  if pattern=="GET /api/v1"{httpkit.JSON(w,200,map[string]any{"name":cfg.Name,"version":"v1","registration_enabled":cfg.Registration,"maintenance":cfg.Maintenance,"chat_enabled":cfg.Chat,"community_enabled":cfg.Community});return}
  if cfg.Maintenance{httpkit.JSON(w,503,map[string]string{"error":"maintenance"});return}
  if pattern=="POST /api/v1/identity/register"&&!cfg.Registration{httpkit.JSON(w,403,map[string]string{"error":"registration_closed"});return}
  if !cfg.Chat&&(pattern=="POST /api/v1/chat/conversations"||pattern=="POST /api/v1/chat/conversations/{id}/messages"){httpkit.JSON(w,403,map[string]string{"error":"chat_disabled"});return}
  if !cfg.Community&&(pattern=="POST /api/v1/community/communities"||pattern=="POST /api/v1/content/communities/{community}/posts"){httpkit.JSON(w,403,map[string]string{"error":"community_disabled"});return}
  next.ServeHTTP(w,r)
 })
}
