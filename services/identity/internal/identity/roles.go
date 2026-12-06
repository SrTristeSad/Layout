package identity

import (
 "encoding/hex"
 "errors"
 "net/http"

 "github.com/SrTristeSad/Layout/packages/httpkit"
)

func roleError(w http.ResponseWriter,err error){
 switch{
 case errors.Is(err,ErrMissing):unauthorized(w)
 case errors.Is(err,ErrForbidden):fail(w,403,"forbidden")
 case errors.Is(err,ErrConflict):fail(w,404,"account_not_found")
 case errors.Is(err,ErrLastAdmin):fail(w,409,"last_administrator")
 default:fail(w,503,"storage_unavailable")
 }
}
func registerRoleRoutes(mux *http.ServeMux,store RoleStore){
 mux.HandleFunc("GET /internal/v1/permissions",func(w http.ResponseWriter,r *http.Request){
  hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
  access,err:=store.Access(r.Context(),hash);if err!=nil{roleError(w,err);return}
  httpkit.JSON(w,200,access)
 })
 for _,operation:=range []string{"grant","revoke"}{
  grant:=operation=="grant"
  mux.HandleFunc("POST /internal/v1/roles/"+operation,func(w http.ResponseWriter,r *http.Request){
   hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
   // Reject unauthorized requests before revealing target validation results.
   a,err:=store.Access(r.Context(),hash);if err!=nil{roleError(w,err);return}
   allowed:=false
   for _,permission:=range a.Permissions{if permission=="identity.roles.manage"{allowed=true}}
   if !allowed{fail(w,403,"forbidden");return}
   var in struct{AccountID string `json:"account_id"`;Role string `json:"role"`}
   if !readAction(w,r,&in){return}
   id,err:=hex.DecodeString(in.AccountID)
   if err!=nil||len(id)!=16||hex.EncodeToString(id)!=in.AccountID||(in.Role!="admin"&&in.Role!="moderator"){fail(w,400,"invalid_role_assignment");return}
   // ChangeRole rechecks permissions inside the transaction.
   if err=store.ChangeRole(r.Context(),hash,in.AccountID,in.Role,grant);err!=nil{roleError(w,err);return}
   w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
  })
 }
}
