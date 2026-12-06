package users

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type Social interface{Check(context.Context,string,[]string)(map[string]socialclient.Relation,error)}
type attachmentStore interface{SetMedia(context.Context,string,string,string)(Profile,error)}
func mediaError(w http.ResponseWriter,err error){
 if errors.Is(err,mediaclient.ErrVariant){fail(w,400,"invalid_variant");return}
 if errors.Is(err,mediaclient.ErrMissing){fail(w,404,"media_not_found");return}
 fail(w,503,"media_unavailable")
}
func(h *handler) canSee(w http.ResponseWriter,r *http.Request,viewer,owner string)bool{
 if viewer==owner{return true}
 if h.social==nil{fail(w,503,"social_unavailable");return false}
 rel,err:=h.social.Check(r.Context(),viewer,[]string{owner});v,ok:=rel[owner]
 if err!=nil||!ok{fail(w,503,"social_unavailable");return false}
 if v.Blocked{fail(w,404,"profile_not_found");return false}
 return true
}
func(h *handler) setMedia(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 var in struct{Avatar *string `json:"avatar_id"`;Cover *string `json:"cover_id"`}
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(&in)!=nil||d.Decode(new(any))!=io.EOF||in.Avatar==nil||in.Cover==nil{fail(w,400,"invalid_profile_media");return}
 for _,id:=range []string{*in.Avatar,*in.Cover}{if id!=""&&!mediaclient.IDPattern.MatchString(id){fail(w,400,"invalid_profile_media");return}}
 if (*in.Avatar!=""||*in.Cover!="")&&h.media==nil{fail(w,503,"media_unavailable");return}
 ctx,cancel:=context.WithTimeout(r.Context(),8*time.Second);defer cancel()
 for _,id:=range []string{*in.Avatar,*in.Cover}{if id!=""{if err:=h.media.Exists(ctx,a.AccountID,id);err!=nil{mediaError(w,err);return}}}
 s,ok:=h.store.(attachmentStore);if !ok{fail(w,503,"storage_unavailable");return}
 p,err:=s.SetMedia(r.Context(),a.AccountID,*in.Avatar,*in.Cover);output(w,p,err,200)
}
func(h *handler) getMedia(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 username:=strings.ToLower(r.PathValue("username"))
 kind:=r.PathValue("kind")
 if !usernamePattern.MatchString(username)||(kind!="avatar"&&kind!="cover"){fail(w,404,"profile_not_found");return}
 p,err:=h.store.Visible(r.Context(),a.AccountID,username);if err!=nil{output(w,p,err,200);return}
 if !h.canSee(w,r,a.AccountID,p.AccountID){return}
 id:=p.AvatarID;if kind=="cover"{id=p.CoverID}
 if id==""{fail(w,404,"media_not_found");return}
 if h.media==nil{fail(w,503,"media_unavailable");return}
 obj,err:=mediaclient.OpenRequested(r.Context(),h.media,p.AccountID,id,r.URL.RawQuery);if err!=nil{mediaError(w,err);return}
 latest,err:=h.store.Visible(r.Context(),a.AccountID,username)
 if err!=nil{obj.Body.Close();output(w,latest,err,200);return}
 if latest.AccountID!=p.AccountID||latest.Visibility!=p.Visibility||latest.AvatarID!=p.AvatarID||latest.CoverID!=p.CoverID{obj.Body.Close();fail(w,409,"profile_changed");return}
 mediaclient.Serve(w,r,obj)
}
