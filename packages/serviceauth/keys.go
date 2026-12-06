// Package serviceauth authenticates internal HTTP callers using separate,
// high-entropy service credentials. It does not authenticate end users.
package serviceauth

import (
 "crypto/sha256"
 "crypto/subtle"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "regexp"
)

const (
 NameHeader = "X-Layout-Service"
 KeyHeader = "X-Layout-Service-Key"
)
var serviceName = regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
var ErrInvalidConfig = errors.New("invalid service credential configuration")

type Keyring struct {
 keys map[string][32]byte
}

func ValidCredential(name,key string) bool {
 if !serviceName.MatchString(name) || len(key)!=64 { return false }
 raw,err:=hex.DecodeString(key)
 return err==nil && len(raw)==32 && hex.EncodeToString(raw)==key
}

// Parse accepts a JSON object mapping service names to independent 32-byte
// hexadecimal secrets. An empty setting disables all internal callers.
// Only digests are retained. Never print the configuration or request headers.
func Parse(value string)(*Keyring,error){
 k:=&Keyring{keys:make(map[string][32]byte)}
 if value=="" { return k,nil }
 var entries map[string]string
 if len(value)>65536 || json.Unmarshal([]byte(value),&entries)!=nil || entries==nil || len(entries)>128 {return nil,ErrInvalidConfig}
 seen:=make(map[[32]byte]bool)
 for name,key:=range entries {
  if !ValidCredential(name,key){return nil,ErrInvalidConfig}
  digest:=sha256.Sum256([]byte(key))
  if seen[digest]{return nil,ErrInvalidConfig}
  seen[digest]=true
  k.keys[name]=digest
 }
 return k,nil
}

func(k *Keyring) Authenticate(r *http.Request)(string,bool){
 if k==nil{return "",false}
 names,keys:=r.Header.Values(NameHeader),r.Header.Values(KeyHeader)
 if len(names)!=1 || len(keys)!=1 || !ValidCredential(names[0],keys[0]){return "",false}
 expected,exists:=k.keys[names[0]]
 actual:=sha256.Sum256([]byte(keys[0]))
 equal:=subtle.ConstantTimeCompare(expected[:],actual[:])
 if !exists||equal!=1{return "",false}
 return names[0],true
}
