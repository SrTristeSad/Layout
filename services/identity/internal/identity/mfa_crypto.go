package identity

import (
 "crypto/aes"
 "crypto/cipher"
 "crypto/hmac"
 "crypto/sha1"
 "crypto/subtle"
 "encoding/base32"
 "encoding/base64"
 "encoding/binary"
 "fmt"
 "time"
)

type MFA struct{ aead cipher.AEAD }
// NewMFA expects a stable base64-encoded 256-bit key stored outside the database.
func NewMFA(key string)(*MFA,error){
 raw,err:=base64.StdEncoding.Strict().DecodeString(key)
 if err!=nil||len(raw)!=32{return nil,fmt.Errorf("MFA key must be 32 bytes encoded in base64")}
 block,err:=aes.NewCipher(raw);if err!=nil{return nil,err}
 aead,err:=cipher.NewGCM(block);if err!=nil{return nil,err}
 return &MFA{aead:aead},nil
}
func(m *MFA) seal(id string,secret []byte)([]byte,error){
 nonce,err:=randomBytes(m.aead.NonceSize());if err!=nil{return nil,err}
 return m.aead.Seal(nonce,nonce,secret,[]byte("layout:totp:"+id)),nil
}
func(m *MFA) open(id string,blob []byte)([]byte,error){
 n:=m.aead.NonceSize()
 if len(blob)<n+m.aead.Overhead(){return nil,fmt.Errorf("invalid MFA ciphertext")}
 return m.aead.Open(nil,blob[:n],blob[n:],[]byte("layout:totp:"+id))
}
func totp(secret []byte,step int64)string{
 var b [8]byte
 binary.BigEndian.PutUint64(b[:],uint64(step))
 mac:=hmac.New(sha1.New,secret);mac.Write(b[:]);sum:=mac.Sum(nil)
 offset:=int(sum[len(sum)-1]&15)
 value:=binary.BigEndian.Uint32(sum[offset:offset+4])&0x7fffffff
 return fmt.Sprintf("%06d",value%1000000)
}
func matchTOTP(secret []byte,code string,now time.Time,last int64)(int64,bool){
 if len(code)!=6{return 0,false}
 for _,c:=range code{if c<'0'||c>'9'{return 0,false}}
 step:=now.Unix()/30
 for _,candidate:=range []int64{step,step-1,step+1}{
  if candidate>last&&candidate>=0&&subtle.ConstantTimeCompare([]byte(totp(secret,candidate)),[]byte(code))==1{return candidate,true}
 }
 return 0,false
}
func secretText(secret []byte)string{return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)}
