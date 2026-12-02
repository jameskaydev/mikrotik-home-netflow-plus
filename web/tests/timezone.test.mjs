import test from "node:test";
import assert from "node:assert/strict";
import { calendarDate, midnightSeconds, presetDates, addCalendarDays, resolveTimezone, validTimezone } from "../src/lib/timezone.ts";
const sec = s => Date.parse(s)/1000;
test("reporting date differs across zones", () => {
  const t = Date.parse("2026-12-02T01:00:00Z");
  assert.equal(calendarDate(t,"America/New_York"),"2026-12-01");
  assert.equal(calendarDate(t,"Europe/London"),"2026-12-02");
});
test("London DST yields 23 and 25 hour days", () => {
  const m = d => midnightSeconds(d,"Europe/London");
  assert.equal(m("2026-03-30")-m("2026-03-29"),23*3600);
  assert.equal(m("2026-10-26")-m("2026-10-25"),25*3600);
});
test("fractional offsets remain exact, not rounded", () => {
  assert.equal(midnightSeconds("2026-12-02","Asia/Tehran"),sec("2026-12-01T20:30:00Z"));
  assert.equal(midnightSeconds("2026-12-02","Asia/Kathmandu"),sec("2026-12-01T18:15:00Z"));
  assert.notEqual(midnightSeconds("2026-12-02","Asia/Tehran")%3600,0);
});
test("calendar shortcuts and invalid or skipped dates", () => {
  assert.deepEqual(presetDates("week","2026-12-02"),["2026-11-30","2026-12-02"]);
  assert.deepEqual(presetDates("yesterday","2026-01-01"),["2025-12-31","2025-12-31"]);
  assert.equal(addCalendarDays("2024-02-28",1),"2024-02-29");
  assert.ok(Number.isNaN(midnightSeconds("2011-12-30","Pacific/Apia")));
  assert.ok(Number.isNaN(midnightSeconds("2026-02-30","UTC")));
  assert.equal(validTimezone("bad-zone"),false);
  assert.equal(resolveTimezone("bad-zone"),"UTC");
});
