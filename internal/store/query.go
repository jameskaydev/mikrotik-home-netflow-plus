package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// Filter selects rollup rows.
type Filter struct {
	From, To int64   // Unix seconds, [From, To)
	Zones    []uint8 // empty means every zone
	Dev      int64   // 0 means every device
	Dest     int64
	Svc      int64
	Hourly   bool // read the hourly table instead of the minute table
	Hybrid bool // custom range with minute-aligned boundaries
	EndBoundary bool // requested end is not a live cutoff
}

func (f Filter) table() string {
	if f.Hourly {
		return "rollup_1h"
	}
	return "rollup_1m"
}

func (f Filter) where() (string, []any) {
	w := []string{"ts >= ?", "ts < ?"}
	args := []any{f.From, f.To}
	if len(f.Zones) > 0 {
		w = append(w, "zone IN ("+placeholders(len(f.Zones))+")")
		for _, z := range f.Zones {
			args = append(args, z)
		}
	}
	for _, c := range []struct {
		col string
		v   int64
	}{{"dev", f.Dev}, {"dest", f.Dest}, {"svc", f.Svc}} {
		if c.v != 0 {
			w = append(w, c.col+" = ?")
			args = append(args, c.v)
		}
	}
	return strings.Join(w, " AND "), args
}

// boundarySQL constructs at most two edge hours. A live cutoff does not
// prorate a current-hour total that already contains only received traffic.
func (f Filter) boundarySQL() (string, []any) {
	if !f.Hybrid || f.To <= f.From { return "", nil }
	type edge struct { hour, lo, hi, denom int64 }
	var edges []edge
	if f.From%3600 != 0 {
		h := f.From / 3600 * 3600
		denom := int64(3600)
		if !f.EndBoundary && f.To < h+3600 { denom = f.To-h }
		edges = append(edges, edge{h, f.From, min(f.To,h+3600), denom})
	}
	if f.EndBoundary && f.To%3600 != 0 {
		h := f.To / 3600 * 3600
		if len(edges)==0 || edges[0].hour!=h { edges=append(edges,edge{h,max(f.From,h),f.To,3600}) }
	}
	if len(edges)==0 { return "",nil }
	values := make([]string,0,len(edges))
	args := make([]any,0,len(edges)*4)
	for _,e := range edges {
		values=append(values,"(?,?,?,?)")
		args=append(args,e.hour,e.lo,e.hi,e.denom)
	}
	// Minute and hourly summaries are written atomically. Reconcile the whole
	// boundary hour before trusting its surviving minute rows.
	q := "WITH edges(hour,lo,hi,denom) AS (VALUES "+strings.Join(values,",")+"), quality AS MATERIALIZED (SELECT e.*, (NOT EXISTS (SELECT 1 FROM rollup_1h h WHERE h.ts=e.hour) OR "+
		"(SELECT COALESCE(SUM(up),0),COALESCE(SUM(down),0),COALESCE(SUM(conns),0) FROM rollup_1h WHERE ts=e.hour) = "+
		"(SELECT COALESCE(SUM(up),0),COALESCE(SUM(down),0),COALESCE(SUM(conns),0) FROM rollup_1m WHERE ts>=e.hour AND ts<e.hour+3600)) AS exact FROM edges e)"
	return q,args
}

// reportSource supplies disjoint rows to all aggregate queries. Fallback
// estimates assume uniform traffic, with cumulative integer rounding.
func (f Filter) reportSource() (prefix, table string, args []any) {
	prefix,args=f.boundarySQL()
	if prefix=="" { return "",f.table(),nil }
	weight := func(col string) string {
		return "CAST(ROUND(h."+col+"*1.0*(q.hi-q.hour)/q.denom) AS INTEGER)-CAST(ROUND(h."+col+"*1.0*(q.lo-q.hour)/q.denom) AS INTEGER)"
	}
	// CROSS JOIN keeps the at-most-two edge rows on the outside of the
	// join. Explicit device restrictions allow the existing (dev,ts)
	// indexes to constrain every branch before aggregation.
	hourDev, minuteDev, edgeDev := "", "", ""
	if f.Dev != 0 {
		hourDev, minuteDev, edgeDev = " AND dev=?", " AND m.dev=?", " AND h.dev=?"
	}
	prefix += ", report_rows AS ("+
		"SELECT ts,dev,dest,svc,zone,up,down,conns FROM rollup_1h WHERE ts>=? AND ts<? AND ts NOT IN (SELECT hour FROM quality)"+hourDev+
		" UNION ALL SELECT m.ts,m.dev,m.dest,m.svc,m.zone,m.up,m.down,m.conns FROM quality q CROSS JOIN rollup_1m m ON m.ts>=q.lo AND m.ts<q.hi WHERE q.exact"+minuteDev+
		" UNION ALL SELECT q.lo,h.dev,h.dest,h.svc,h.zone,"+weight("up")+","+weight("down")+","+weight("conns")+" FROM quality q CROSS JOIN rollup_1h h ON h.ts=q.hour WHERE NOT q.exact"+edgeDev+") "
	args=append(args,f.From,f.To)
	if f.Dev!=0 { args=append(args,f.Dev,f.Dev,f.Dev) }
	return prefix,"report_rows",args
}

func (s *Store) BoundaryEstimated(f Filter) (bool,error) {
	q,args:=f.boundarySQL()
	if q=="" { return false,nil }
	var estimated bool
	err:=s.db.QueryRow(q+" SELECT EXISTS(SELECT 1 FROM quality WHERE NOT exact)",args...).Scan(&estimated)
	return estimated,err
}

// Point is one bucket of a time series, in bytes.
type Point struct {
	TS       int64
	Down, Up uint64
}

// Series returns byte totals per step-second bucket.
func (s *Store) Series(f Filter, step int64) ([]Point, error) {
	where, args := f.where()
	prefix, table, sourceArgs := f.reportSource()
	q := prefix + fmt.Sprintf("SELECT (ts/%d)*%d AS b, SUM(down), SUM(up) FROM %s WHERE %s GROUP BY b ORDER BY b", step, step, table, where)
	return s.points(q, append(sourceArgs,args...)...)
}

// WanSeries returns WAN interface byte counts per step-second bucket.
func (s *Store) WanSeries(from, to, step int64) ([]Point, error) {
	q := fmt.Sprintf("SELECT (ts/%d)*%d AS b, SUM(rx), SUM(tx) FROM wan_series WHERE ts >= ? AND ts < ? GROUP BY b ORDER BY b", step, step)
	return s.points(q, from, to)
}

func (s *Store) points(q string, args ...any) ([]Point, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Point
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.TS, &p.Down, &p.Up); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TopRow is one entry of a ranking.
type TopRow struct {
	ID              int64
	Down, Up, Conns uint64
}

// Top ranks devices ("dev"), destinations ("dest") or services ("svc") by bytes.
func (s *Store) Top(f Filter, by string, limit int) ([]TopRow, error) {
	if by != "dev" && by != "dest" && by != "svc" {
		return nil, fmt.Errorf("store: bad ranking %q", by)
	}
	where, args := f.where()
	prefix, table, sourceArgs := f.reportSource()
	q := prefix + fmt.Sprintf("SELECT %s, SUM(down), SUM(up), SUM(conns) FROM %s WHERE %s GROUP BY %s ORDER BY SUM(down)+SUM(up) DESC LIMIT ?", by, table, where, by)
	rows, err := s.db.Query(q, append(append(sourceArgs,args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopRow
	for rows.Next() {
		var r TopRow
		if err := rows.Scan(&r.ID, &r.Down, &r.Up, &r.Conns); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Totals sums the rows matched by the filter.
func (s *Store) Totals(f Filter) (TopRow, error) {
	where, args := f.where()
	var down, up, conns sql.NullInt64
	prefix, table, sourceArgs := f.reportSource()
	err := s.db.QueryRow(prefix+"SELECT SUM(down), SUM(up), SUM(conns) FROM "+table+" WHERE "+where, append(sourceArgs,args...)...).Scan(&down, &up, &conns)
	return TopRow{Down: uint64(down.Int64), Up: uint64(up.Int64), Conns: uint64(conns.Int64)}, err
}

// ZoneTotals groups traffic by zone in one scan instead of three.
func (s *Store) ZoneTotals(f Filter) (map[uint8][2]uint64,error) {
	where,args:=f.where()
	prefix,table,sourceArgs:=f.reportSource()
	rows,err:=s.db.Query(prefix+"SELECT zone,SUM(down),SUM(up) FROM "+table+" WHERE "+where+" GROUP BY zone",append(sourceArgs,args...)...)
	if err!=nil{return nil,err};defer rows.Close()
	out:=map[uint8][2]uint64{}
	for rows.Next(){var z uint8;var d,u uint64;if err:=rows.Scan(&z,&d,&u);err!=nil{return nil,err};out[z]=[2]uint64{d,u}}
	return out,rows.Err()
}

// DevicePoint is one bucket of a per-device series.
type DevicePoint struct {
	Dev int64
	Point
}

// DeviceSeries returns a series per device, for sparklines.
func (s *Store) DeviceSeries(f Filter, step int64) ([]DevicePoint, error) {
	where, args := f.where()
	prefix, table, sourceArgs := f.reportSource()
	q := prefix + fmt.Sprintf("SELECT dev, (ts/%d)*%d AS b, SUM(down), SUM(up) FROM %s WHERE %s GROUP BY dev, b ORDER BY dev, b", step, step, table, where)
	rows, err := s.db.Query(q, append(sourceArgs,args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DevicePoint
	for rows.Next() {
		var p DevicePoint
		if err := rows.Scan(&p.Dev, &p.TS, &p.Down, &p.Up); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SankeyRow is the traffic of one device/service/destination combination.
type SankeyRow struct {
	Dev, Svc, Dest int64
	Down, Up       uint64
}

// Sankey returns the heaviest device/service/destination combinations.
func (s *Store) Sankey(f Filter, limit int) ([]SankeyRow, error) {
	where, args := f.where()
	prefix, table, sourceArgs := f.reportSource()
	q := prefix + "SELECT dev, svc, dest, SUM(down), SUM(up) FROM " + table + " WHERE " + where +
		" GROUP BY dev, svc, dest ORDER BY SUM(down)+SUM(up) DESC LIMIT ?"
	rows, err := s.db.Query(q, append(append(sourceArgs,args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SankeyRow
	for rows.Next() {
		var r SankeyRow
		if err := rows.Scan(&r.Dev, &r.Svc, &r.Dest, &r.Down, &r.Up); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ConnFilter selects stored connections.
type ConnFilter struct {
	From, To int64
	Zones    []uint8
	Dev      int64
	Dest     int64
	Svc      int64
	Text     string // matches remote name or either address
	Port     int
	Sort     string // "bytes" (default), "time"
	Limit    int
	Offset   int
}

// Conns returns stored connections that were active inside the time range.
func (s *Store) Conns(f ConnFilter) ([]ConnRow, error) {
	w := []string{"last_ts >= ?", "first_ts < ?"}
	args := []any{f.From, f.To}
	if len(f.Zones) > 0 {
		w = append(w, "zone IN ("+placeholders(len(f.Zones))+")")
		for _, z := range f.Zones {
			args = append(args, z)
		}
	}
	for _, c := range []struct {
		col string
		v   int64
	}{{"dev", f.Dev}, {"dest", f.Dest}, {"svc", f.Svc}} {
		if c.v != 0 {
			w = append(w, c.col+" = ?")
			args = append(args, c.v)
		}
	}
	if f.Port > 0 {
		w = append(w, "(remote_port = ? OR local_port = ?)")
		args = append(args, f.Port, f.Port)
	}
	if f.Text != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(f.Text) + "%"
		w = append(w, "(remote_name LIKE ? OR remote_ip LIKE ? OR local_ip LIKE ?)")
		args = append(args, like, like, like)
	}
	order := "up+down DESC"
	if f.Sort == "time" {
		order = "last_ts DESC"
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	q := `SELECT id,first_ts,last_ts,dev,local_ip,local_port,remote_ip,remote_port,proto,svc,dest,zone,remote_name,up,down,up_pk,down_pk
		FROM conns WHERE ` + strings.Join(w, " AND ") + " ORDER BY " + order + " LIMIT ? OFFSET ?"
	rows, err := s.db.Query(q, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConnRow
	for rows.Next() {
		var c ConnRow
		if err := rows.Scan(&c.ID, &c.FirstTS, &c.LastTS, &c.Dev, &c.LocalIP, &c.LocalPort, &c.RemoteIP, &c.RemotePort, &c.Proto,
			&c.Svc, &c.Dest, &c.Zone, &c.RemoteName, &c.Up, &c.Down, &c.UpPk, &c.DownPk); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- alerts ----

// RuleRow mirrors the alert_rules table.
type RuleRow struct {
	Type    string
	Enabled bool
	Params  string // JSON object
	Muted   string // JSON array of device ids
}

// LoadRules returns stored rule overrides.
func (s *Store) LoadRules() ([]RuleRow, error) {
	rows, err := s.db.Query("SELECT type,enabled,params,muted FROM alert_rules")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RuleRow
	for rows.Next() {
		var r RuleRow
		if err := rows.Scan(&r.Type, &r.Enabled, &r.Params, &r.Muted); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRule stores a rule.
func (s *Store) SaveRule(r RuleRow) error {
	_, err := s.db.Exec(`INSERT INTO alert_rules(type,enabled,params,muted) VALUES(?,?,?,?)
		ON CONFLICT(type) DO UPDATE SET enabled=excluded.enabled, params=excluded.params, muted=excluded.muted`,
		r.Type, r.Enabled, r.Params, r.Muted)
	return err
}

// EventRow mirrors the alert_events table.
type EventRow struct {
	ID       int64
	Type     string
	Key      string
	Dev      int64
	Severity string
	Title    string
	Detail   string
	Started  int64
	Resolved int64
	Acked    bool
}

// InsertEvent stores a new event and returns its id.
func (s *Store) InsertEvent(e EventRow) (int64, error) {
	res, err := s.db.Exec("INSERT INTO alert_events(type,key,dev,severity,title,detail,started,resolved) VALUES(?,?,?,?,?,?,?,?)",
		e.Type, e.Key, e.Dev, e.Severity, e.Title, e.Detail, e.Started, e.Resolved)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateEvent refreshes the detail text of a firing event.
func (s *Store) UpdateEvent(id int64, detail string) error {
	_, err := s.db.Exec("UPDATE alert_events SET detail=? WHERE id=?", detail, id)
	return err
}

// ResolveEvent marks an event resolved.
func (s *Store) ResolveEvent(id, at int64) error {
	_, err := s.db.Exec("UPDATE alert_events SET resolved=? WHERE id=? AND resolved=0", at, id)
	return err
}

// AckEvents marks events as seen. id 0 acknowledges everything.
func (s *Store) AckEvents(id int64) error {
	if id == 0 {
		_, err := s.db.Exec("UPDATE alert_events SET acked=1 WHERE acked=0")
		return err
	}
	_, err := s.db.Exec("UPDATE alert_events SET acked=1 WHERE id=?", id)
	return err
}

// Events lists events, newest first. dev 0 means every device.
func (s *Store) Events(dev int64, onlyFiring bool, limit int) ([]EventRow, error) {
	w, args := []string{"1=1"}, []any{}
	if dev != 0 {
		w = append(w, "dev = ?")
		args = append(args, dev)
	}
	if onlyFiring {
		w = append(w, "resolved = 0")
	}
	rows, err := s.db.Query("SELECT id,type,key,dev,severity,title,detail,started,resolved,acked FROM alert_events WHERE "+
		strings.Join(w, " AND ")+" ORDER BY started DESC, id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EventRow
	for rows.Next() {
		var e EventRow
		if err := rows.Scan(&e.ID, &e.Type, &e.Key, &e.Dev, &e.Severity, &e.Title, &e.Detail, &e.Started, &e.Resolved, &e.Acked); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UnackedCount returns the number of events nobody has looked at yet.
func (s *Store) UnackedCount() int {
	var n int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM alert_events WHERE acked=0").Scan(&n)
	return n
}
