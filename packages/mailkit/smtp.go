// Package mailkit delivers messages over authenticated or anonymous TLS SMTP.
package mailkit

import (
 "context"
 "crypto/tls"
 "fmt"
 "net"
 "net/mail"
 "net/smtp"
 "strings"
 "time"
)

type SMTP struct{Address,From,Username,Password,Mode string}
func (s SMTP) Validate()error{
 host,port,err:=net.SplitHostPort(s.Address)
 if err!=nil||host==""||port==""{return fmt.Errorf("invalid SMTP address")}
 if s.Mode!="starttls"&&s.Mode!="tls"{return fmt.Errorf("invalid SMTP mode")}
 if (s.Username=="")!=(s.Password==""){return fmt.Errorf("incomplete SMTP credentials")}
 a,err:=mail.ParseAddress(s.From)
 if err!=nil||a.Address!=s.From||strings.ContainsAny(s.From,"\r\n"){return fmt.Errorf("invalid SMTP sender")}
 return nil
}
func (s SMTP) Send(ctx context.Context,to,subject,body string)error{
 if err:=s.Validate();err!=nil{return err}
 a,err:=mail.ParseAddress(to);if err!=nil||a.Address!=to||strings.ContainsAny(to+subject,"\r\n"){return fmt.Errorf("invalid email headers")}
 host,_,_:=net.SplitHostPort(s.Address)
 conn,err:=(&net.Dialer{Timeout:5*time.Second}).DialContext(ctx,"tcp",s.Address);if err!=nil{return err};defer conn.Close()
 deadline:=time.Now().Add(10*time.Second)
 if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
 if err=conn.SetDeadline(deadline);err!=nil{return err}
 stop:=context.AfterFunc(ctx,func(){_ = conn.Close()});defer stop()
 config:=&tls.Config{ServerName:host,MinVersion:tls.VersionTLS12}
 var transport net.Conn=conn
 if s.Mode=="tls"{
  secure:=tls.Client(conn,config)
  if err=secure.HandshakeContext(ctx);err!=nil{return err};transport=secure
 }
 client,err:=smtp.NewClient(transport,host);if err!=nil{return err};defer client.Close()
 if s.Mode=="starttls"{if err=client.StartTLS(config);err!=nil{return err}}
 if s.Username!=""{if err=client.Auth(smtp.PlainAuth("",s.Username,s.Password,host));err!=nil{return err}}
 if err=client.Mail(s.From);err!=nil{return err}
 if err=client.Rcpt(to);err!=nil{return err}
 writer,err:=client.Data();if err!=nil{return err}
 message:="From: "+s.From+"\r\nTo: "+to+"\r\nSubject: "+subject+"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n"+body
 if _,err=writer.Write([]byte(message));err!=nil{return err}
 if err=writer.Close();err!=nil{return err}
 return client.Quit()
}
