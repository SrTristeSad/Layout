package posts

import (
 "context"
 "database/sql"
 "net/http"
 "net/url"
 "strconv"
 "strings"

 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)
type CommunityAccess interface{Check(context.Context,string,string)(communityclient.Access,error)}
type communityStore interface{
 CommunityTimeline(context.Context,string,feedkit.Cursor,int)([]Post,error)
 UpdateCommunity(context.Context,Post)(Post,error)
}
func(p Postgres) CommunityTimeline(ctx context.Context,id string,cursor feedkit.Cursor,limit int)([]Post,error){
 if !idPattern.MatchString(id)||limit<1||limit>51{return nil,ErrMissing}
 var before sql.NullTime
 if !cursor.Time.IsZero(){before=sql.NullTime{Time:cursor.Time,Valid:true}}
 rows,err:=p.DB.QueryContext(ctx,`SELECT `+postCols+` FROM posts WHERE community_id=$1 AND NOT hidden AND NOT platform_hidden
 AND ($2::timestamptz IS NULL OR (created_at,id)<($2::timestamptz,$3::text COLLATE "C"))
 ORDER BY created_at DESC,id DESC LIMIT $4`,id,before,cursor.ID,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Post{};for rows.Next(){v,e:=scanPost(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
func(p Postgres) UpdateCommunity(ctx context.Context,v Post)(Post,error){
 return scanPost(p.DB.QueryRowContext(ctx,"UPDATE posts SET body=$4,revision=revision+1,updated_at=clock_timestamp() WHERE id=$1 AND author_id=$2 AND community_id=$3 AND community_id<>'' AND NOT hidden RETURNING "+postCols,v.ID,v.AuthorID,v.CommunityID,v.Body))
}
func(h *handler) communityAccess(w http.ResponseWriter,r *http.Request,actor,id,action string)(communityclient.Access,bool){
 if h.community==nil{fail(w,503,"community_unavailable");return communityclient.Access{},false}
 a,err:=h.community.Check(r.Context(),id,actor)
 if err!=nil{fail(w,503,"community_unavailable");return a,false}
 if !a.Read{fail(w,404,"not_found");return a,false}
 if (action=="interact"&&!a.Interact)||(action=="publish"&&!a.Publish)||(action=="moderate"&&!a.Moderate){fail(w,403,"community_forbidden");return a,false}
 return a,true
}
func(h *handler) authorVisible(w http.ResponseWriter,r *http.Request,actor,author string)bool{
 if actor==author{return true}
 rel,err:=h.social.Check(r.Context(),actor,[]string{author});v,ok:=rel[author]
 if err!=nil||!ok{fail(w,503,"social_unavailable");return false}
 if v.Blocked{fail(w,404,"not_found");return false};return true
}
func communityBody(w http.ResponseWriter,r *http.Request)(string,bool){
 var in struct{Body string `json:"body"`}
 if !read(w,r,&in){return "",false}
 in.Body=strings.TrimSpace(in.Body);if !validBody(in.Body,5000){fail(w,400,"invalid_post");return "",false}
 return in.Body,true
}
func(h *handler) createCommunity(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("community");body,ok:=communityBody(w,r);if !ok{return}
 if _,ok=h.communityAccess(w,r,actor,id,"publish");!ok{return}
 postID,err:=newID();if err!=nil{fail(w,500,"internal_error");return}
 p,err:=h.store.Create(r.Context(),Post{ID:postID,AuthorID:actor,CommunityID:id,Visibility:"private",Body:body})
 if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,p)
}
func(h *handler) updateCommunity(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("community");body,ok:=communityBody(w,r);if !ok{return}
 if _,ok=h.communityAccess(w,r,actor,id,"publish");!ok{return}
 s,ok:=h.store.(communityStore);if !ok{fail(w,503,"storage_unavailable");return}
 p,err:=s.UpdateCommunity(r.Context(),Post{ID:r.PathValue("id"),AuthorID:actor,CommunityID:id,Body:body})
 if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,p)
}
func(h *handler) communityTimeline(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("community")
 if _,ok:=h.communityAccess(w,r,actor,id,"read");!ok{return}
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return}
 cursor,err:=feedkit.Decode(q.Get("before"));if err!=nil{fail(w,400,"invalid_cursor");return}
 limit:=20;if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
 s,ok:=h.store.(communityStore);if !ok{fail(w,503,"storage_unavailable");return}
 items,err:=s.CommunityTimeline(r.Context(),id,cursor,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];last:=items[len(items)-1];next=feedkit.Encode(feedkit.Cursor{Time:last.CreatedAt,ID:last.ID})}
 targets:=[]string{};seen:=map[string]bool{}
 for _,p:=range items{if p.AuthorID!=actor&&!seen[p.AuthorID]{targets=append(targets,p.AuthorID);seen[p.AuthorID]=true}}
 rel,err:=h.social.Check(r.Context(),actor,targets);if err!=nil{fail(w,503,"social_unavailable");return}
 for _,target:=range targets{if _,ok:=rel[target];!ok{fail(w,503,"social_unavailable");return}}
 out:=[]Post{};for _,p:=range items{if p.CommunityID==id&&!p.Hidden&&!p.PlatformHidden&&!rel[p.AuthorID].Blocked{out=append(out,p)}}
 if _,ok=h.communityAccess(w,r,actor,id,"read");!ok{return}
 httpkit.JSON(w,200,map[string]any{"items":out,"next_cursor":next})
}
