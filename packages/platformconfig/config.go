package platformconfig

import (
 "strings"
 "unicode"
 "unicode/utf8"
)
type Config struct{
 Name string `json:"name"`
 Registration bool `json:"registration_enabled"`
 Maintenance bool `json:"maintenance"`
 Chat bool `json:"chat_enabled"`
 Community bool `json:"community_enabled"`
 Revision int64 `json:"revision"`
}
func(c Config) Valid()bool{
 if c.Revision<1||strings.TrimSpace(c.Name)!=c.Name||c.Name==""||!utf8.ValidString(c.Name)||utf8.RuneCountInString(c.Name)>80{return false}
 for _,r:=range c.Name{if unicode.IsControl(r){return false}}
 return true
}
