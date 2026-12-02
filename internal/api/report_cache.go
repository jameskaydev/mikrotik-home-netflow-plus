package api

import (
 "bytes"
 "net/http"
 "strings"
 "strconv"
 "time"
 "mikrotik-home-netflow-plus/internal/engine"
)

type cachedReport struct { body []byte; expires time.Time }
type reportResponse struct { header http.Header; body bytes.Buffer; code int }
func (w *reportResponse) Header() http.Header{return w.header}
func (w *reportResponse) WriteHeader(code int){if w.code==0{w.code=code}}
func (w *reportResponse) Write(b []byte)(int,error){if w.code==0{w.code=200};return w.body.Write(b)}
func (w *reportResponse) send(dst http.ResponseWriter){for k,v:=range w.header{dst.Header()[k]=v};if w.code==0{w.code=200};dst.WriteHeader(w.code);_,_=dst.Write(w.body.Bytes())}

// Custom reports can be expensive on embedded ARM routers. Serialize misses,
// coalesce identical requests and retain at most 16 responses of 128 KiB each.
// Historical cache expires quickly enough for delayed flow exports and pruning.
func (s *Server) customReport(next http.HandlerFunc) http.HandlerFunc {
 return func(w http.ResponseWriter,r *http.Request){
  name:=r.URL.Query().Get("range")
  if !heavyRange(name){next(w,r);return}
  if err:=engine.ValidateRange(name,time.Now());err!=nil{fail(w,400,err.Error());return}
  s.reportMu.Lock();defer s.reportMu.Unlock()
  if r.Context().Err()!=nil{return}
  now:=time.Now()
  params:=r.URL.Query()
  refresh:=params.Get("_refresh")=="1"
  params.Del("_refresh")
  key:=r.URL.Path+"?"+params.Encode()
  if entry,ok:=s.reportCache[key];ok&&!refresh&&now.Before(entry.expires){
   w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");_,_=w.Write(entry.body);return
  }
  result:=&reportResponse{header:make(http.Header)}
  next(result,r)
  elapsed:=time.Since(now)
  if elapsed>500*time.Millisecond&&s.log!=nil{s.log.Warn("slow historical report","path",r.URL.Path,"duration_ms",elapsed.Milliseconds())}
  if result.code==200&&result.body.Len()<=128*1024 {
   if s.reportCache==nil{s.reportCache=make(map[string]cachedReport)}
   for k,v:=range s.reportCache{if !now.Before(v.expires){delete(s.reportCache,k)}}
   if len(s.reportCache)>=16{for k:=range s.reportCache{delete(s.reportCache,k);break}}
   ttl:=reportTTL(name,now)
   s.reportCache[key]=cachedReport{body:append([]byte(nil),result.body.Bytes()...),expires:time.Now().Add(ttl)}
  }
  result.send(w)
 }
}

func heavyRange(name string) bool {
 switch name {case "6h","24h","7d","30d":return true}
 return strings.HasPrefix(name,"custom:")
}
func reportTTL(name string,now time.Time) time.Duration {
 switch name {
 case "6h":return 30*time.Second
 case "24h":return 90*time.Second
 case "7d","30d":return 4*time.Minute
 }
 parts:=strings.Split(name,":")
 if len(parts)==3 {end,_:=strconv.ParseInt(parts[2],10,64);if end<now.Add(-5*time.Minute).Unix(){return 5*time.Minute}}
 return 30*time.Second
}
