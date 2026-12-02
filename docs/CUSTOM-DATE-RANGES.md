# Calendar traffic reports (development branch)

Choose **Custom dates** on Overview, Devices, individual Device, Flow Map, or Flows history. Select an inclusive start/end calendar date, or Today, Yesterday, This week (Monday onward), This month. The browser's local timezone determines date boundaries, including daylight saving transitions. Custom selections persist across pages, not page reloads.

The API accepts `range=custom:<from>:<to>` with Unix seconds, half-open [from,to), UTC-hour-aligned bounds, a maximum duration of 366 days, and a start no later than now. Future end bounds are clipped to the current time for querying. Invalid custom requests return HTTP 400. Existing presets are unchanged. Timezones whose midnight is not an exact UTC hour are not supported by this first implementation; sub-hour arbitrary timestamps are not supported.

Overview, Devices, device details and Flow Map use existing hourly rollups, with no schema migration or extra stored records. The current hour is partial, peak rates are hourly averages, and unflushed/pruned records cannot be recovered. Missing buckets may appear as zero; this is not proof of zero usage. Flows history lists retained connections overlapping the requested interval, with full connection byte totals, not clipped byte totals. Individual connection retention can be much shorter than hourly history. No per-interface historical storage is added.

## Preview builds

Fork CI builds the frontend, runs Go tests and checks an ARMv7 cross-build before publishing a multi-platform preview image to GHCR on the feature branch. The original upstream package release workflow is restricted to the upstream repository. Preview tags are not stable releases. The repository owner may need to enable Actions and set the package visibility to Public in GitHub package settings. Do not replace a running router container until the preview build passes, its image is accessible, and the existing persistent SQLite database and configuration have been backed up.
