package feedkit
import ("testing";"time")
func TestCursor(t *testing.T){
 c:=Cursor{Time:time.Date(2026,12,6,0,0,0,123456000,time.UTC),ID:"00112233445566778899aabbccddeeff"}
 got,err:=Decode(Encode(c));if err!=nil||!got.Time.Equal(c.Time)||got.ID!=c.ID{t.Fatal(got,err)}
 if _,err=Decode("invalid");err==nil{t.Fatal("invalid cursor accepted")}
}
func TestAllowed(t *testing.T){
 authors:=map[string]bool{"follow":false,"friend":true}
 for _,tc:=range []struct{author,visibility string;want bool}{{"me","private",true},{"follow","public",true},{"follow","friends",false},{"friend","friends",true},{"friend","private",false},{"stranger","public",false}}{
  if Allowed("me",authors,Post{AuthorID:tc.author,Visibility:tc.visibility})!=tc.want{t.Fatal(tc)}
 }
}
