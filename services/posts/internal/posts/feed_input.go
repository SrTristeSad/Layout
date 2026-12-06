package posts

import (
 "encoding/json"
 "io"
 "mime"
 "net/http"

 "github.com/SrTristeSad/Layout/packages/feedkit"
)
func readFeedQuery(w http.ResponseWriter,r *http.Request,q *feedkit.Query)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 r.Body=http.MaxBytesReader(w,r.Body,128<<10)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(q)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false}
 return true
}
