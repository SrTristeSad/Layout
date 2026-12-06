package community

import (
 "context"
 "net/http"
 "time"
 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type accessStore interface{Access(context.Context,string,string)(communityclient.Access,error)}
func(p Postgres) Access(ctx context.Context,id,actor string)(communityclient.Access,error){
 v,err:=scan(p.DB.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id))
 if err!=nil{return communityclient.Access{},err}
 member:=active(v.Role)&&!v.Archived
 read:=!v.Archived&&v.Role!="banned"&&(member||v.Visibility=="public")
 return communityclient.Access{Read:read,Interact:member,Publish:member&&(v.Kind=="group"||v.Role=="owner"||v.Role=="admin"),Moderate:member&&staff(v.Role),Kind:v.Kind},nil
}
func registerAccess(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limiter:=ratelimit.New(2400,time.Minute,1)
 mux.HandleFunc("GET /internal/v1/access/{id}/{actor}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="posts"{fail(w,403,"service_forbidden");return}
  if ok,_:=limiter.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  id,actor:=r.PathValue("id"),r.PathValue("actor")
  if !idPattern.MatchString(id)||!idPattern.MatchString(actor){fail(w,400,"invalid_id");return}
  s,ok:=store.(accessStore);if !ok{fail(w,503,"storage_unavailable");return}
  v,err:=s.Access(r.Context(),id,actor);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
 })
}
