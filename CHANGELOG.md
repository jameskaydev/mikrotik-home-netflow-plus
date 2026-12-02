# Fork changelog

This log documents fork-specific changes relative to upstream v1.2.3. These are development milestones, **not semantic-versioned stable releases**. Runtime preview versions include the Git commit SHA. Upstream history remains in the original repository.

## 2026-12-02 — Long-range reporting performance
Tested code build: [74cb0b4](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/74cb0b4decf471821ff7aaec2120c7414ea73284)

- Extend bounded response caching and serialized report processing to 6h, 24h, 7d and 30d as well as custom ranges.
- Refresh device reports at 60s, 120s, 300s and 300s for those four presets respectively; short rolling ranges keep their existing page-specific intervals.
- Completed custom reports load once; ongoing custom reports refresh every minute.
- Separate live device rates from expensive history queries; long-range device flow maps load on demand.
- Manual report refresh bypasses caching. Cache is at most 16 responses of 128 KiB each, with finite expiry.
- Add tests for cache bounds, device isolation, bypass and short-range behavior.

## 2026-12-02 — Custom report query optimisation
[0e98463](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/0e9846338fd63a53418f8e101e65a1e7b7b486e7)

- Materialise boundary quality once per query, constrain device rows early and group zone totals in a single scan.
- Skip redundant device rankings on device details.
- Add slow historical request diagnostics, bounded response cache and on-demand historical flow map.
- Display readable calendar dates in device report labels.
- Add regression coverage for filtered totals and zone aggregation.

## 2026-12-02 — Fractional timezone boundary support
[77cb9c3](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/77cb9c39358ea945be32d6aab8c964db687bfc90)

- Support minute-aligned boundaries such as Asia/Tehran and Asia/Kathmandu.
- Use complete retained minute summaries where available; otherwise estimate partial hours proportionally and flag estimates.
- Preserve existing hourly data and schema.

## 2026-12-02 — Reporting timezone
[449c0ec](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/449c0ecc270673d4cac55df8cf1f34bf65a15543)

- Browser automatic mode or explicit IANA timezone, saved locally.
- Apply timezone to date selection, chart labels, displayed timestamps and wall-display calendar day.
- Handle DST calendar transitions and test fractional offsets and skipped dates.

## 2026-12-02 — Calendar reporting and preview distribution

- [02e9323](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/02e932356c3c730288da5ebb20425e9e81140fd1): shared calendar range across Overview, Devices, Device, Flow map and Flows history; calendar presets and API validation.
- [6c3998b](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/6c3998b760aa57c4065d43371eb037db0a4a8bb8): fork CI, ARMv7 verification, multi-platform GHCR preview publishing and upstream release-workflow guard.
- [9e9bd0c](https://github.com/jameskaydev/mikrotik-home-netflow-plus/commit/9e9bd0c6a1e2aee5f8670037353a6f90f0b8ee11): responsive calendar picker and themed popup.

## Compatibility and known limitations

No database schema migration or new retention requirement. Existing data and configuration should be backed up before upgrading. Reports cannot recover expired data; partial-hour estimates are not exact; live and historical lanes remain distinct. Performance depends on the collector hardware and dataset. Automated tests and ARMv7 builds are not substitutes for production load testing.

See [reporting guide](docs/CUSTOM-DATE-RANGES.md) and [upstream project](https://github.com/thedyerman/mikrotik-home-netflow-plus).
