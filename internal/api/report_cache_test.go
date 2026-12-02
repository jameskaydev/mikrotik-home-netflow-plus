package api
import (
 "net/http"
 "net/http/httptest"
 "testing"
 "strconv"
)
func TestHistoricalCache(t *testing.T){
 s:=&Server{}
 calls:=0
 h:=s.customReport(func(w http.ResponseWriter,r *http.Request){calls++;writeJSON(w,map[string]int{"calls":calls})})
 get:=func(path string)string{w:=httptest.NewRecorder();h(w,httptest.NewRequest("GET",path,nil));if w.Code!=200{t.Fatal(w.Code,w.Body.String())};return w.Body.String()}
 a:=get("/api/v1/devices/1?range=24h")
 if b:=get("/api/v1/devices/1?range=24h");a!=b||calls!=1{t.Fatal("cache miss",calls)}
 if b:=get("/api/v1/devices/1?range=24h&_refresh=1");a==b||calls!=2{t.Fatal("refresh not honored",calls)}
 get("/api/v1/devices/2?range=24h")
 if calls!=3{t.Fatal("device isolation")}
 get("/api/v1/devices/1?range=1h");get("/api/v1/devices/1?range=1h")
 if calls!=5{t.Fatal("short ranges should not cache")}
 for i:=0;i<30;i++{get("/api/v1/devices/1?range=24h&test="+strconv.Itoa(i))}
 if len(s.reportCache)>16{t.Fatal("unbounded cache")}
}
