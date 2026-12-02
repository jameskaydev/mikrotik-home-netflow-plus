package engine

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"mikrotik-home-netflow-plus/internal/store"
)

func TestCustomRangeBounds(t *testing.T) {
	from := int64(1800000000)
	now := time.Unix(from+3600+125, 0)
	name := fmt.Sprintf("custom:%d:%d", from, from+86400)
	if err := ValidateRange(name, now); err != nil {
		t.Fatal(err)
	}
	r := ParseRange(name)
	f := r.filter(now, nil)
	if !r.Hourly || f.From != from || f.To != now.Unix()+1 || r.RollStep != 3600 {
		t.Fatalf("range=%+v filter=%+v", r, f)
	}
	if err := ValidateRange(fmt.Sprintf("custom:%d:%d", from+7200, from+86400), now); err == nil {
		t.Fatal("future start accepted")
	}
	if ParseRange("24h").Hourly {
		t.Fatal("rolling preset changed")
	}
}

func TestCustomRangeRetainedHourlyTotals(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "range.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	from := int64(1800000000)
	batch := &store.Batch{Now: from+10800, Rollups: map[store.RollupKey]store.RollupVal{
		{TS: from-60, Dev: 1}: {Down: 1000},
		{TS: from, Dev: 1}: {Down: 100, Up: 20},
		{TS: from+3600, Dev: 1}: {Down: 200, Up: 30},
		{TS: from+7200, Dev: 1}: {Down: 2000},
	}}
	if err := st.Write(batch); err != nil {
		t.Fatal(err)
	}
	r := ParseRange(fmt.Sprintf("custom:%d:%d", from, from+7200))
	got, err := st.Totals(r.filter(time.Unix(from+10800, 0), nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.Down != 300 || got.Up != 50 {
		t.Fatalf("totals=%+v", got)
	}
}

func TestCustomFractionalBoundaries(t *testing.T) {
 from:=int64(1800000000)
 name:=fmt.Sprintf("custom:%d:%d",from+1800,from+86400+1800)
 if err:=ValidateRange(name,time.Unix(from+90000,0));err!=nil { t.Fatal(err) }
 f:=ParseRange(name).filter(time.Unix(from+90000,0),nil)
 if !f.Hybrid || !f.EndBoundary || f.From!=from+1800 || f.To!=from+88200 { t.Fatalf("%+v",f) }
}
