package media

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "image"
 "image/jpeg"
 "image/png"
)

const MaxInput=8<<20
const MaxOutput=24<<20
const MaxSide=4096
const MaxPixels=12000000
var ErrImage=errors.New("invalid image")
var ErrImageSize=errors.New("image exceeds limit")

type limitedBuffer struct{bytes.Buffer}
func(b *limitedBuffer) Write(p []byte)(int,error){
 if len(p)>MaxOutput-b.Len(){return 0,ErrImageSize}
 return b.Buffer.Write(p)
}
// Decode and re-encode pixels, never preserve original bytes, metadata,
// filenames or appended payloads. Only static JPEG and PNG are supported.
func sanitize(data []byte,contentType string)(File,[]byte,error){
 if len(data)>MaxInput{return File{},nil,ErrImageSize}
 cfg,format,err:=image.DecodeConfig(bytes.NewReader(data))
 if err!=nil{return File{},nil,ErrImage}
 if cfg.Width<1||cfg.Height<1||cfg.Width>MaxSide||cfg.Height>MaxSide||int64(cfg.Width)*int64(cfg.Height)>MaxPixels{return File{},nil,ErrImageSize}
 if (format!="jpeg"&&format!="png")||contentType!="image/"+format{return File{},nil,ErrImage}
 img,actual,err:=image.Decode(bytes.NewReader(data))
 if err!=nil||actual!=format||img.Bounds().Dx()!=cfg.Width||img.Bounds().Dy()!=cfg.Height{return File{},nil,ErrImage}
 var b limitedBuffer
 if format=="jpeg"{err=jpeg.Encode(&b,img,&jpeg.Options{Quality:88})}else{err=png.Encode(&b,img)}
 if err!=nil{return File{},nil,err}
 out:=b.Bytes();digest:=sha256.Sum256(out)
 return File{ContentType:contentType,Width:cfg.Width,Height:cfg.Height,Size:int64(len(out)),SHA256:hex.EncodeToString(digest[:])},out,nil
}
