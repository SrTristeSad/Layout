// Package feedkit defines the internal, bounded feed read protocol.
package feedkit

import (
 "encoding/base64"
 "errors"
 "regexp"
 "strings"
 "time"
)

const MaxAuthors=1000
const MaxPage=50
var ID=regexp.MustCompile("^[0-9a-f]{32}$")
var ErrCursor=errors.New("invalid feed cursor")
type Cursor struct {
 Time time.Time `json:"time"`
 ID string `json:"id"`
}
func Encode(c Cursor)string{return base64.RawURLEncoding.EncodeToString([]byte(c.Time.UTC().Format(time.RFC3339Nano)+"|"+c.ID))}
func Decode(raw string)(Cursor,error){
 if raw==""{return Cursor{},nil}
 if len(raw)>128{return Cursor{},ErrCursor}
 data,err:=base64.RawURLEncoding.Strict().DecodeString(raw);if err!=nil{return Cursor{},ErrCursor}
 ts,id,ok:=strings.Cut(string(data),"|")
 t,err:=time.Parse(time.RFC3339Nano,ts)
 if !ok||err!=nil||t.IsZero()||!ID.MatchString(id){return Cursor{},ErrCursor}
 return Cursor{Time:t,ID:id},nil
}
type Author struct{
 ID string `json:"id"`
 Friend bool `json:"friend"`
}
type Post struct {
 ID string `json:"id"`
 AuthorID string `json:"author_id"`
 Body string `json:"body"`
 Visibility string `json:"visibility"`
 MediaIDs []string `json:"media_ids"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type Query struct{
 Viewer string `json:"viewer"`
 Authors []Author `json:"authors"`
 Before string `json:"before"`
 Limit int `json:"limit"`
}
func(q Query) Valid()bool{
 if !ID.MatchString(q.Viewer)||len(q.Authors)>MaxAuthors||q.Limit<1||q.Limit>MaxPage+1{return false}
 if _,err:=Decode(q.Before);err!=nil{return false}
 seen:=map[string]bool{}
 for _,a:=range q.Authors{if !ID.MatchString(a.ID)||a.ID==q.Viewer||seen[a.ID]{return false};seen[a.ID]=true}
 return true
}
func Allowed(viewer string,authors map[string]bool,p Post)bool{
 if p.AuthorID==viewer{return true}
 friend,exists:=authors[p.AuthorID]
 return exists&&(p.Visibility=="public"||(p.Visibility=="friends"&&friend))
}
