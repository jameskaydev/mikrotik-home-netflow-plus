import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { RangeName, ZoneName } from "./api";
import { usePersistent } from "./hooks";
import { calendarDate, resolveTimezone, validTimezone } from "./timezone";

const RANGES: readonly RangeName[] = ["live", "15m", "1h", "6h", "24h", "7d", "30d"];
const ZONES: readonly ZoneName[] = ["external", "wan", "site", "local", "all"];
type Theme = "auto" | "dark" | "light";

interface ViewValue {
  range: RangeName;
  setRange: (r: RangeName) => void;
  zone: ZoneName;
  setZone: (z: ZoneName) => void;
  theme: Theme;
  setTheme: (t: Theme) => void;
  /** Resolved theme, after applying the OS preference when theme is "auto". */
  dark: boolean;
  timezonePreference: string;
  timezone: string;
  setTimezone: (value: string) => void;
}

const ViewContext = createContext<ViewValue | null>(null);

export function useView(): ViewValue {
  const v = useContext(ViewContext);
  if (!v) throw new Error("ViewProvider missing");
  return v;
}

/** Range for pages that have no live mode. */
export const historical = (r: RangeName): Exclude<RangeName, "live"> => (r === "live" ? "1h" : r);

/** forceTheme pins the theme regardless of the saved preference (the wall display is always dark). */
export function ViewProvider({ children, forceTheme }: { children: ReactNode; forceTheme?: "dark" | "light" }) {
  const [savedRange, setSavedRange] = usePersistent<RangeName>("nfp-range", "live", RANGES);
  // Fixed calendar selections are shared across pages but reset on reload.
  const [customRange, setCustomRange] = useState<RangeName | null>(null);
  const range = customRange ?? savedRange;
  const setRange = useMemo(() => (r: RangeName) => {
    if (r.startsWith("custom:")) setCustomRange(r);
    else { setCustomRange(null); setSavedRange(r); }
  }, [setSavedRange]);
  const [timezonePreference, saveTimezone] = usePersistent<string>("nfp-timezone", "auto");
  const timezone = resolveTimezone(timezonePreference);
  const setTimezone = useMemo(() => (value: string) => {
    if (!validTimezone(value)) return;
    if (resolveTimezone(value) !== timezone) setCustomRange(null);
    saveTimezone(value);
  }, [saveTimezone, timezone]);
  useEffect(() => {
    const sync = (event: StorageEvent) => {
      if (event.key === "nfp-timezone") setTimezone(event.newValue ?? "auto");
    };
    window.addEventListener("storage", sync);
    return () => window.removeEventListener("storage", sync);
  }, [setTimezone]);
  const [zone, setZone] = usePersistent<ZoneName>("nfp-zone", "external", ZONES);
  const [theme, setTheme] = usePersistent<Theme>("nfp-theme", "auto", ["auto", "dark", "light"]);
  const [osDark, setOsDark] = useState(() => window.matchMedia("(prefers-color-scheme: dark)").matches);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const on = () => setOsDark(mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);

  useEffect(() => {
    const applied = forceTheme ?? theme;
    if (applied === "auto") document.documentElement.removeAttribute("data-theme");
    else document.documentElement.setAttribute("data-theme", applied);
  }, [theme, forceTheme]);

  const dark = forceTheme ? forceTheme === "dark" : theme === "auto" ? osDark : theme === "dark";
  const value = useMemo(() => ({ range, setRange, zone, setZone, theme, setTheme, dark, timezonePreference, timezone, setTimezone }), [range, setRange, zone, setZone, theme, setTheme, dark, timezonePreference, timezone, setTimezone]);
  return <ViewContext.Provider value={value}>{children}</ViewContext.Provider>;
}

// Completed custom reports load once per selection; ongoing reports refresh
// once per minute. Longer rolling presets refresh at reduced intervals.
export function reportInterval(range: RangeName, normal: number): number {
  if (range === "6h") return Math.max(normal, 60_000);
  if (range === "24h") return Math.max(normal, 120_000);
  if (range === "7d" || range === "30d") return Math.max(normal, 300_000);
  if (!range.startsWith("custom:")) return normal;
  const end = Number(range.split(":")[2]);
  return end * 1000 <= Date.now() ? 0 : 60_000;
}
export function rangeLabel(range: RangeName, timezone: string): string {
  if (!range.startsWith("custom:")) return range;
  const [, from, to] = range.split(":").map(Number);
  const a = calendarDate(from * 1000, timezone), b = calendarDate(to * 1000 - 1, timezone);
  return a === b ? a : a + " – " + b;
}

export function heavyRange(range: RangeName): boolean {
  return range.startsWith("custom:") || ["6h", "24h", "7d", "30d"].includes(range);
}
