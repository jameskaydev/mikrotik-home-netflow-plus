import { useId, useState, type ReactNode } from "react";
import type { PresetRange, RangeName, ZoneName } from "../lib/api";
import { useView } from "../lib/view";
import { IconCalendar, IconChevron, IconX } from "./Icons";

export function Segmented<T extends string>({ label, options, value, onChange }: {
  label: string;
  options: { value: T; label: ReactNode; title?: string }[];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <div className="seg" role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.value} type="button" title={o.title} className={"seg-btn" + (o.value === value ? " on" : "")}
          aria-pressed={o.value === value} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  );
}

const RANGE_LABELS: Record<PresetRange, string> = { live: "Live", "15m": "15m", "1h": "1h", "6h": "6h", "24h": "24h", "7d": "7d", "30d": "30d" };

// Format local calendar dates without converting midnight to UTC.
function dateLabel(d: Date): string {
  return [d.getFullYear(), String(d.getMonth() + 1).padStart(2, "0"), String(d.getDate()).padStart(2, "0")].join("-");
}

function localMidnight(value: string): Date {
  return new Date(value + "T00:00:00");
}

export function RangeControl({ live = false }: { live?: boolean }) {
  const { range, setRange } = useView();
  const custom = range.startsWith("custom:");
  const bounds = custom ? range.split(":").slice(1).map(Number) : [];
  const today = dateLabel(new Date());
  const [from, setFrom] = useState(() => custom ? dateLabel(new Date(bounds[0] * 1000)) : today);
  const [to, setTo] = useState(() => custom ? dateLabel(new Date(bounds[1] * 1000 - 1)) : today);
  const [editing, setEditing] = useState(false);
  const panelId = useId();
  const [error, setError] = useState("");
  const names: PresetRange[] = live ? ["live", "15m", "1h", "6h", "24h", "7d", "30d"] : ["15m", "1h", "6h", "24h", "7d", "30d"];
  const value: RangeName = !live && range === "live" ? "1h" : range;
  function apply(start: string, finish: string) {
    const a = localMidnight(start), b = localMidnight(finish);
    b.setDate(b.getDate() + 1); // inclusive end date, including DST transitions
    const first = a.getTime() / 1000, last = b.getTime() / 1000;
    if (!start || !finish || !Number.isFinite(first) || !Number.isFinite(last) || first >= last || start > today || finish > today || last - first > 366 * 86400) {
      setError("Choose a valid date range of up to 366 days, ending no later than today.");
      return;
    }
    if (first % 3600 || last % 3600) {
      setError("Historical reports use UTC hourly buckets; this timezone's midnight is not an exact hour boundary.");
      return;
    }
    setError("");
    setFrom(start);
    setTo(finish);
    setRange(`custom:${first}:${last}`);
    setEditing(false);
  }
  function preset(which: "today" | "yesterday" | "week" | "month") {
    const d = new Date();
    let finish = today;
    if (which === "yesterday") { d.setDate(d.getDate() - 1); finish = dateLabel(d); }
    if (which === "week") d.setDate(d.getDate() - (d.getDay() + 6) % 7);
    if (which === "month") d.setDate(1);
    apply(dateLabel(d), finish);
  }
  return (
    <div className="range-calendar" onKeyDown={(e) => {
      if (e.key === "Escape" && editing) {
        setEditing(false);
        e.currentTarget.querySelector<HTMLButtonElement>(".range-calendar-toggle")?.focus();
      }
    }}>
      <div className="range-calendar-top">
        <Segmented<RangeName> label="Time range" value={value} onChange={(r) => { setRange(r); setEditing(false); setError(""); }}
          options={names.map((n) => ({ value: n, label: n === "live" ? <><span className="live-dot" />Live</> : RANGE_LABELS[n] }))} />
        <button type="button" className={"btn range-calendar-toggle" + (custom || editing ? " on" : "")}
          aria-expanded={editing} aria-controls={panelId} onClick={() => {
            if (!editing) {
              setFrom(custom ? dateLabel(new Date(bounds[0] * 1000)) : today);
              setTo(custom ? dateLabel(new Date(bounds[1] * 1000 - 1)) : today);
              setError("");
            }
            setEditing(!editing);
          }}>
          <IconCalendar /> Custom dates <IconChevron className="range-calendar-chevron" />
        </button>
      </div>
      {custom && <small className="range-calendar-summary" aria-live="polite">
        <IconCalendar /> {dateLabel(new Date(bounds[0] * 1000))} – {dateLabel(new Date(bounds[1] * 1000 - 1))} <span>· Hourly summaries</span>
      </small>}
      {editing && <form id={panelId} className="range-calendar-form" aria-label="Custom date range" onSubmit={(e) => { e.preventDefault(); apply(from, to); }}>
        <div className="range-calendar-heading">
          <div><strong>Date range</strong><small>Choose a reporting period</small></div>
          <button className="icon-btn" type="button" aria-label="Close date range" onClick={() => setEditing(false)}><IconX /></button>
        </div>
        <div className="range-calendar-shortcuts" role="group" aria-label="Calendar presets">
          <button className="btn" type="button" onClick={() => preset("today")}>Today</button>
          <button className="btn" type="button" onClick={() => preset("yesterday")}>Yesterday</button>
          <button className="btn" type="button" onClick={() => preset("week")}>This week</button>
          <button className="btn" type="button" onClick={() => preset("month")}>This month</button>
        </div>
        <div className="range-calendar-fields">
          <label className="field">From <input className="input" type="date" value={from} max={to || today} required onChange={(e) => setFrom(e.target.value)} /></label>
          <label className="field">To <input className="input" type="date" value={to} min={from || undefined} max={today} required onChange={(e) => setTo(e.target.value)} /></label>
          <button className="btn primary range-calendar-apply" type="submit">Apply range</button>
        </div>
        <div className="range-calendar-note">
          <strong>{Intl.DateTimeFormat().resolvedOptions().timeZone}</strong>
          <span>Hourly summaries · Only retained history is included. Missing data does not indicate zero usage.</span>
        </div>
        {error && <div role="alert" className="error-note">{error}</div>}
      </form>}
    </div>
  );
}

const ZONES: { value: ZoneName; label: string; title: string }[] = [
  { value: "external", label: "External", title: "Internet and remote sites" },
  { value: "wan", label: "Internet", title: "Traffic through the WAN interface" },
  { value: "site", label: "Sites", title: "Traffic to remote sites over tunnels" },
  { value: "local", label: "Local", title: "Traffic to the router itself and local broadcast" },
  { value: "all", label: "All", title: "Everything the router saw" },
];

export function ZoneControl() {
  const { zone, setZone } = useView();
  return <Segmented label="Traffic scope" value={zone} onChange={setZone} options={ZONES} />;
}

export function PageHead({ title, sub, children }: { title: ReactNode; sub?: ReactNode; children?: ReactNode }) {
  return (
    <header className="page-head">
      <div>
        <h1 className="page-title">{title}</h1>
        {sub && <p className="page-sub">{sub}</p>}
      </div>
      {children && <div className="toolbar">{children}</div>}
    </header>
  );
}

export function Card({ title, note, actions, children, className = "", stale = false }: {
  title?: ReactNode; note?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string; stale?: boolean;
}) {
  return (
    <section className={`card ${className}${stale ? " stale" : ""}`}>
      {(title || actions || note) && (
        <div className="card-head">
          <div>
            {title && <h2 className="card-title">{title}</h2>}
            {note && <p className="card-note">{note}</p>}
          </div>
          {actions && <div className="card-actions">{actions}</div>}
        </div>
      )}
      {children}
    </section>
  );
}

export function Legend() {
  return (
    <div className="legend" aria-label="Legend">
      <span className="legend-item"><span className="swatch down" />Download</span>
      <span className="legend-item"><span className="swatch up" />Upload</span>
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export function ErrorNote({ message }: { message: string }) {
  return <div className="error-note" role="alert">{message}</div>;
}
