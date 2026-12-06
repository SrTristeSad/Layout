package posts

import (
 "context"
 "errors"
 "net/http"
 "slices"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
)

type attachmentStore interface{SetMedia(context.Context,string,string,[]string)(Post,error)}
func mediaError(w http.ResponseWriter,err error){
 if errors.Is(err,mediaclient.ErrVariant){fail(w,400,"invalid_variant");return}
 if errors.Is(err,mediaclient.ErrMissing){fail(w,404,"media_not_found");return}
 fail(w,503,"media_unavailable")
}
func(h *handler) setMedia(w http.ResponseWriter,r *http.Request,actor string){
 p,err:=h.store.Get(r.Context(),r.PathValue("id"))
 if err!=nil{storeError(w,err);return}
 if p.Hidden||p.PlatformHidden||p.AuthorID!=actor{fail(w,404,"not_found");return}
 if p.CommunityID!=""{if _,ok:=h.communityAccess(w,r,actor,p.CommunityID,"publish");!ok{return}}
 var in struct{IDs []string `json:"media_ids"`}
 if !read(w,r,&in){return}
 if in.IDs==nil||len(in.IDs)>10{fail(w,400,"invalid_media_ids");return}
 seen:=map[string]bool{}
 for _,id:=range in.IDs{
  if !idPattern.MatchString(id)||seen[id]{fail(w,400,"invalid_media_ids");return};seen[id]=true
 }
 if len(in.IDs)>0&&h.media==nil{fail(w,503,"media_unavailable");return}
 // Bound cumulative lookup time for a multi-image request.
 ctx,cancel:=context.WithTimeout(r.Context(),8*time.Second);defer cancel()
 for _,id:=range in.IDs{if err:=h.media.Exists(ctx,actor,id);err!=nil{mediaError(w,err);return}}
 s,ok:=h.store.(attachmentStore);if !ok{fail(w,503,"storage_unavailable");return}
 p,err=s.SetMedia(r.Context(),p.ID,actor,in.IDs);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,p)
}
func(h *handler) getMedia(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=h.visible(w,r,actor);if !ok{return}
 id:=r.PathValue("media")
 if !slices.Contains(p.MediaIDs,id){fail(w,404,"not_found");return}
 if h.media==nil{fail(w,503,"media_unavailable");return}
 obj,err:=mediaclient.OpenRequested(r.Context(),h.media,p.AuthorID,id,r.URL.RawQuery);if err!=nil{mediaError(w,err);return}
 // Recheck the post revision after opening the object, before sending bytes.
 latest,err:=h.store.Get(r.Context(),p.ID)
 if err!=nil{obj.Body.Close();storeError(w,err);return}
 if latest.Revision!=p.Revision{obj.Body.Close();fail(w,409,"post_changed");return}
 if p.CommunityID!=""{if _,ok=h.communityAccess(w,r,actor,p.CommunityID,"read");!ok{obj.Body.Close();return}}
 mediaclient.Serve(w,r,obj)
}
