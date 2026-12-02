// Calendar arithmetic is independent of the browser's local timezone.
export function resolveTimezone(preference: string): string {
  const candidate = preference === "auto" ? Intl.DateTimeFormat().resolvedOptions().timeZone : preference;
  try { return new Intl.DateTimeFormat("en", { timeZone: candidate }).resolvedOptions().timeZone; }
  catch { return "UTC"; }
}

export function validTimezone(preference: string): boolean {
  if (preference === "auto") return true;
  try { new Intl.DateTimeFormat("en", { timeZone: preference }); return true; }
  catch { return false; }
}

export function timezoneOptions(): string[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] };
  return [...new Set(["UTC", "Europe/London", "Asia/Tehran", "Asia/Kolkata", "Asia/Dubai", "America/New_York", ...(intl.supportedValuesOf?.("timeZone") ?? ["Europe/Berlin", "America/Los_Angeles", "Asia/Tokyo", "Australia/Sydney"])])].sort();
}

const dateFormatters = new Map<string, Intl.DateTimeFormat>();
function parts(ms: number, timeZone: string): Record<string, string> {
  let f = dateFormatters.get(timeZone);
  if (!f) {
    f = new Intl.DateTimeFormat("en-GB", { timeZone, calendar: "iso8601", numberingSystem: "latn", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
    dateFormatters.set(timeZone, f);
  }
  return Object.fromEntries(f.formatToParts(ms).map(p => [p.type, p.value]));
}
export function calendarDate(ms: number, timeZone: string): string {
  const p = parts(ms, timeZone);
  return `${p.year.padStart(4, "0")}-${p.month}-${p.day}`;
}
export function addCalendarDays(date: string, days: number): string {
  const d = new Date(date + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}
// Find the actual instant at local midnight using offsets on both sides of
// transitions. If midnight is repeated, choose the first occurrence; if
// midnight is skipped, return NaN rather than silently shifting boundaries.
export function midnightSeconds(date: string, timeZone: string): number {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return NaN;
  const target = Date.parse(date + "T00:00:00Z");
  if (!Number.isFinite(target) || new Date(target).toISOString().slice(0, 10) !== date) return NaN;
  const candidates = new Set<number>();
  for (let h = -36; h <= 36; h += 6) {
    const sample = target + h * 3600000;
    const p = parts(sample, timeZone);
    const wall = Date.parse(`${p.year.padStart(4,"0")}-${p.month}-${p.day}T${p.hour}:${p.minute}:${p.second}Z`);
    const candidate = target - (wall - sample);
    const actual = parts(candidate, timeZone);
    if (calendarDate(candidate, timeZone) === date && actual.hour === "00" && actual.minute === "00" && actual.second === "00") candidates.add(candidate / 1000);
  }
  return candidates.size ? Math.min(...candidates) : NaN;
}
export function presetDates(which: "today" | "yesterday" | "week" | "month", today: string): [string, string] {
  if (which === "yesterday") { const d = addCalendarDays(today, -1); return [d, d]; }
  if (which === "week") return [addCalendarDays(today, -(new Date(today + "T00:00:00Z").getUTCDay() + 6) % 7), today];
  if (which === "month") return [today.slice(0, 8) + "01", today];
  return [today, today];
}
