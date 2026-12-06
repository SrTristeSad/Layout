package community

import (
 "context"
 "errors"
 "net/http"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
)
type mediaStore interface{SetMedia(context.Context,string,string,string,string)(Community,error)}
func(p Postgres) SetMedia(ctx context.Context,id,actor,avatar,cover string)(Community,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Community{},err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return Community{},err}
 if v.Role!="owner"||v.OwnerID!=actor{return Community{},ErrForbidden}
 if v.AvatarID==avatar&&v.CoverID==cover{return v,tx.Commit()}
 if _,err=tx.ExecContext(ctx,"UPDATE communities SET avatar_id=$2,cover_id=$3,updated_at=clock_timestamp() WHERE id=$1",id,avatar,cover);err!=nil{return Community{},err}
 if err=audit(ctx,tx,id,actor,"","media","","");err!=nil{return Community{},err}
 v,err=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return Community{},err}
 return v,tx.Commit()
}
func mediaError(w http.ResponseWriter,err error){
 switch{case errors.Is(err,mediaclient.ErrVariant):fail(w,400,"invalid_variant");case errors.Is(err,mediaclient.ErrMissing):fail(w,404,"media_not_found");default:fail(w,503,"media_unavailable")}
}
func(h *handler) setMedia(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("id")
 v,err:=h.store.Get(r.Context(),id,actor);if err!=nil{storeError(w,err);return}
 if v.Role!="owner"||v.OwnerID!=actor{fail(w,403,"forbidden");return}
 var in struct{Avatar *string `json:"avatar_id"`;Cover *string `json:"cover_id"`}
 if !decode(w,r,&in){return}
 if in.Avatar==nil||in.Cover==nil{fail(w,400,"invalid_media");return}
 for _,ref:=range []string{*in.Avatar,*in.Cover}{if ref!=""&&!idPattern.MatchString(ref){fail(w,400,"invalid_media");return}}
 for _,ref:=range []string{*in.Avatar,*in.Cover}{
  if ref==""{continue}
  if h.media==nil{fail(w,503,"media_unavailable");return}
  if err=h.media.Exists(r.Context(),actor,ref);err!=nil{mediaError(w,err);return}
 }
 s,ok:=h.store.(mediaStore);if !ok{fail(w,503,"storage_unavailable");return}
 v,err=s.SetMedia(r.Context(),id,actor,*in.Avatar,*in.Cover);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,v)
}
func(h *handler) getMedia(w http.ResponseWriter,r *http.Request,actor string){
 id,kind:=r.PathValue("id"),r.PathValue("kind")
 if kind!="avatar"&&kind!="cover"{fail(w,404,"media_not_found");return}
 v,err:=h.store.Get(r.Context(),id,actor);if err!=nil{storeError(w,err);return}
 ref:=v.AvatarID;if kind=="cover"{ref=v.CoverID}
 if ref==""{fail(w,404,"media_not_found");return}
 if h.media==nil{fail(w,503,"media_unavailable");return}
 obj,err:=mediaclient.OpenRequested(r.Context(),h.media,v.OwnerID,ref,r.URL.RawQuery);if err!=nil{mediaError(w,err);return}
 current,err:=h.store.Get(r.Context(),id,actor);if err!=nil{obj.Body.Close();storeError(w,err);return}
 if current.OwnerID!=v.OwnerID||current.AvatarID!=v.AvatarID||current.CoverID!=v.CoverID||current.Visibility!=v.Visibility{obj.Body.Close();fail(w,409,"community_changed");return}
 mediaclient.Serve(w,r,obj)
}
