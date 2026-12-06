package media

import (
 "bytes"
 "context"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
)

var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
type Storage interface{
 Put(context.Context,string,[]byte)error
 Open(context.Context,string)(io.ReadSeekCloser,error)
 Remove(context.Context,string)error
}
// Local uses a dedicated operator-controlled directory. Never mount this
// directory as a public static file server.
type Local struct{root string}
func NewLocal(root string)(*Local,error){
 if root==""{return nil,errors.New("media storage directory required")}
 absolute,err:=filepath.Abs(root);if err!=nil{return nil,err}
 if err=os.MkdirAll(absolute,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(absolute);if err!=nil||!info.IsDir()||info.Mode()&os.ModeSymlink!=0{return nil,errors.New("invalid media directory")}
 return &Local{root:absolute},nil
}
func(s *Local) path(id string)(string,error){if !idPattern.MatchString(id){return "",errors.New("invalid media id")};return filepath.Join(s.root,id),nil}
func(s *Local) Put(ctx context.Context,id string,data []byte)error{
 path,err:=s.path(id);if err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 f,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if err!=nil{return err}
 // Metadata is published only after the complete file is synced and closed.
 ok:=false
 defer func(){f.Close();if !ok{os.Remove(path)}}()
 if _,err=io.Copy(f,bytes.NewReader(data));err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 if err=f.Sync();err!=nil{return err}
 if err=f.Close();err!=nil{return err}
 ok=true;return nil
}
func(s *Local) Open(ctx context.Context,id string)(io.ReadSeekCloser,error){
 path,err:=s.path(id);if err!=nil{return nil,err}
 if err=ctx.Err();err!=nil{return nil,err}
 info,err:=os.Lstat(path);if err!=nil{return nil,err}
 if !info.Mode().IsRegular(){return nil,errors.New("invalid media object")}
 return os.Open(path)
}
func(s *Local) Remove(ctx context.Context,id string)error{
 path,err:=s.path(id);if err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 err=os.Remove(path);if errors.Is(err,os.ErrNotExist){return nil};return err
}
