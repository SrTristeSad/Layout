package mediaclient

import "testing"
func TestVariant(t *testing.T){
 for _,tc:=range []struct{query,want string;max int}{{"","original",0},{"variant=thumb","thumb",256},{"variant=medium","medium",768},{"variant=large","large",1600}}{
  v,err:=Variant(tc.query);if err!=nil||v!=tc.want||VariantMax(v)!=tc.max{t.Fatal(v,err)}
 }
 for _,q:=range []string{"variant=","variant=huge","variant=thumb&variant=thumb","variant=%ZZ"}{if _,err:=Variant(q);err==nil{t.Fatal("accepted",q)}}
}
