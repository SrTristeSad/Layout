package media

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "image"
 "image/jpeg"
 "image/png"
 "io"
)
var ErrIntegrity=errors.New("stored image integrity check failed")

// verifiedBytes reads a bounded snapshot. The same bytes verified here are
// used for delivery or resizing, avoiding a second unverified disk read.
func verifiedBytes(r io.Reader,f File)([]byte,error){
 if f.Size<1||f.Size>MaxOutput{return nil,ErrIntegrity}
 data,err:=io.ReadAll(io.LimitReader(r,f.Size+1))
 if err!=nil||int64(len(data))!=f.Size{return nil,ErrIntegrity}
 digest:=sha256.Sum256(data)
 if hex.EncodeToString(digest[:])!=f.SHA256{return nil,ErrIntegrity}
 return data,nil
}
func fit(w,h,max int)(int,int){
 if w<=max&&h<=max{return w,h}
 if w>=h{return max,maxInt(1,h*max/w)}
 return maxInt(1,w*max/h),max
}
func maxInt(a,b int)int{if a>b{return a};return b}

// resize uses a box average over premultiplied RGBA pixels, preserving
// aspect ratio and alpha. It never enlarges an image. Work is bounded by
// the original pixel limit, and cancellation is checked between rows.
func resize(ctx context.Context,data []byte,f File,max int)([]byte,error){
 if max==0{return data,nil}
 if f.Width<1||f.Height<1||f.Width>MaxSide||f.Height>MaxSide||int64(f.Width)*int64(f.Height)>MaxPixels{return nil,ErrIntegrity}
 w,h:=fit(f.Width,f.Height,max)
 if w==f.Width&&h==f.Height{return data,nil}
 cfg,format,err:=image.DecodeConfig(bytes.NewReader(data))
 if err!=nil||cfg.Width!=f.Width||cfg.Height!=f.Height||"image/"+format!=f.ContentType{return nil,ErrIntegrity}
 src,format,err:=image.Decode(bytes.NewReader(data))
 if err!=nil||"image/"+format!=f.ContentType||src.Bounds().Dx()!=f.Width||src.Bounds().Dy()!=f.Height{return nil,ErrIntegrity}
 bounds:=src.Bounds()
 dst:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{
  if err:=ctx.Err();err!=nil{return nil,err}
  y0,y1:=y*f.Height/h,(y+1)*f.Height/h
  for x:=0;x<w;x++{
   x0,x1:=x*f.Width/w,(x+1)*f.Width/w
   var r,g,b,a,n uint64
   for sy:=y0;sy<y1;sy++{for sx:=x0;sx<x1;sx++{
    rr,gg,bb,aa:=src.At(bounds.Min.X+sx,bounds.Min.Y+sy).RGBA()
    r+=uint64(rr);g+=uint64(gg);b+=uint64(bb);a+=uint64(aa);n++
   }}
   i:=dst.PixOffset(x,y)
   dst.Pix[i]=uint8((r/n)>>8);dst.Pix[i+1]=uint8((g/n)>>8);dst.Pix[i+2]=uint8((b/n)>>8);dst.Pix[i+3]=uint8((a/n)>>8)
  }
 }
 var out limitedBuffer
 if f.ContentType=="image/jpeg"{err=jpeg.Encode(&out,dst,&jpeg.Options{Quality:82})}else if f.ContentType=="image/png"{err=png.Encode(&out,dst)}else{return nil,ErrIntegrity}
 if err!=nil{return nil,err}
 return out.Bytes(),nil
}
