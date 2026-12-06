package mailkit
import "testing"
func TestValidation(t *testing.T){
 s:=SMTP{Address:"mail.example.com:587",From:"layout@example.com",Mode:"starttls"}
 if err:=s.Validate();err!=nil{t.Fatal(err)}
 s.Mode="plain";if s.Validate()==nil{t.Fatal("plaintext accepted")}
 s.Mode="tls";s.From="layout@example.com\r\nBcc: attacker@example.com";if s.Validate()==nil{t.Fatal("header injection accepted")}
}
