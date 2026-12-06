package mediaclient

import (
 "context"
 "errors"
 "net/url"
)

var ErrVariant=errors.New("invalid image variant")
func validVariant(v string)bool{return v=="original"||v=="thumb"||v=="medium"||v=="large"}
// Variant rejects malformed or duplicate variant parameters. An absent
// parameter preserves the existing original-image API.
func Variant(rawQuery string)(string,error){
 q,err:=url.ParseQuery(rawQuery);if err!=nil{return "",ErrVariant}
 values,ok:=q["variant"]
 if !ok{return "original",nil}
 if len(values)!=1||!validVariant(values[0]){return "",ErrVariant}
 return values[0],nil
}
func VariantMax(v string)int{
 switch v{case "thumb":return 256;case "medium":return 768;case "large":return 1600;default:return 0}
}
type variantMedia interface{OpenVariant(context.Context,string,string,string)(Object,error)}
// OpenRequested keeps the original Media interface compatible with test
// doubles and callers that do not yet support resizing.
func OpenRequested(ctx context.Context,m Media,owner,id,rawQuery string)(Object,error){
 v,err:=Variant(rawQuery);if err!=nil{return Object{},err}
 if v=="original"{return m.Open(ctx,owner,id)}
 client,ok:=m.(variantMedia);if !ok{return Object{},ErrUnavailable}
 return client.OpenVariant(ctx,owner,id,v)
}
