package store

import (
 "path/filepath"
 "testing"
)

func TestHybridBoundaryReports(t *testing.T) {
 s,err:=Open(filepath.Join(t.TempDir(),"hybrid.db")); if err!=nil {t.Fatal(err)}; defer s.Close()
 h:=int64(1800000000)
 batch:=&Batch{Now:h+10800,Rollups:map[RollupKey]RollupVal{
  {TS:h,Dev:1,Dest:1,Svc:1,Zone:1}:{Down:100,Up:10,Conns:2},
  {TS:h+1800,Dev:1,Dest:1,Svc:1,Zone:1}:{Down:300,Up:30,Conns:6},
  {TS:h+3600,Dev:1,Dest:1,Svc:1,Zone:1}:{Down:500,Up:50,Conns:10},
  {TS:h+7200,Dev:1,Dest:1,Svc:1,Zone:1}:{Down:700,Up:70,Conns:14},
  {TS:h+9000,Dev:1,Dest:1,Svc:1,Zone:1}:{Down:900,Up:90,Conns:18},
 }}
 if err=s.Write(batch);err!=nil {t.Fatal(err)}
 f:=Filter{From:h+1800,To:h+9000,Hourly:true,Hybrid:true,EndBoundary:true}
 check:=func(down,up,conns uint64,estimated bool){
  t.Helper()
  v,e:=s.Totals(f);if e!=nil||v.Down!=down||v.Up!=up||v.Conns!=conns {t.Fatalf("totals %+v err=%v",v,e)}
  q,e:=s.BoundaryEstimated(f);if e!=nil||q!=estimated {t.Fatalf("estimated %v err=%v",q,e)}
  top,e:=s.Top(f,"dev",10);if e!=nil||len(top)!=1||top[0].Down!=down {t.Fatalf("top %+v err=%v",top,e)}
  pts,e:=s.Series(f,3600);if e!=nil {t.Fatal(e)};var sum uint64;for _,p:=range pts {sum+=p.Down};if sum!=down {t.Fatalf("series %d",sum)}
  ds,e:=s.DeviceSeries(f,3600);if e!=nil {t.Fatal(e)};sum=0;for _,p:=range ds {sum+=p.Down};if sum!=down {t.Fatalf("device series %d",sum)}
  sk,e:=s.Sankey(f,10);if e!=nil||len(sk)!=1||sk[0].Down!=down {t.Fatalf("sankey %+v err=%v",sk,e)}
 }
 check(1500,150,30,false)
 f.Dev=1;check(1500,150,30,false)
 z,e:=s.ZoneTotals(f);if e!=nil||z[1][0]!=1500{t.Fatalf("zone totals %v %v",z,e)}
 f.Dev=2;v0,e:=s.Totals(f);if e!=nil||v0.Down!=0{t.Fatalf("device isolation %+v %v",v0,e)};f.Dev=1
 if _,err=s.db.Exec("DELETE FROM rollup_1m WHERE ts=?",h);err!=nil {t.Fatal(err)}
 check(1400,140,28,true)
 if _,err=s.db.Exec("DELETE FROM rollup_1m WHERE ts>=?",h+7200);err!=nil {t.Fatal(err)}
 check(1500,150,30,true)
 live:=Filter{From:h+3600,To:h+9300,Hourly:true,Hybrid:true}
 v,e:=s.Totals(live);if e!=nil||v.Down!=2100 {t.Fatalf("live %+v %v",v,e)}
 quarter:=Filter{From:h+8100,To:h+9000,Hourly:true,Hybrid:true,EndBoundary:true}
 v,e=s.Totals(quarter);if e!=nil||v.Down!=400 {t.Fatalf("quarter %+v %v",v,e)}
}
