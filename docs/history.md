# History

ezDash keeps a small time-series history of the numbers it polls, so graphs work for sources that have no history of their own (`http`, `script`) and keep working when Prometheus is briefly unreachable.

## What is stored

- Every numeric value a source returns on a poll, as one point per series at the poll time. A series is identified by source name, query and the full label set.
- Points that a `script` source delivers in its `series` output (backfill). A point for a second that is already stored replaces the old value.
- Only numbers. Raw responses, texts, messages and status are never stored. Values that are missing, `NaN` or infinite are skipped.
- Points older than `retention` or more than `max(resolution, 1m)` in the future are dropped (for example a script that prints milliseconds instead of seconds).
- A series whose name, query and labels together exceed 4 KiB is not recorded (logged once as a warning).
- At most 5000 series. Further series are not recorded (logged once as a warning); existing series keep being recorded.

## File location

One file, `history.ezh`, in the data directory:

- `$EZDASH_DATA_DIR/history.ezh` if `EZDASH_DATA_DIR` is set,
- otherwise `<config-dir>/.data/history.ezh` (next to `ezdash.yaml`).

The directory is created with mode `0700`, the file with `0600`. A sibling `history.ezh.lock` makes sure only one ezDash process uses the file; a second instance on the same volume runs without history and logs an error.

## Settings

```yaml
history:
  enabled: true      # default true; false turns recording and the file off
  retention: 7d      # how long any point is kept; default 7d, at most 90d
  raw: 24h           # how long points are kept at full resolution; default 24h, at most retention
  resolution: 5m     # older points become one average per this interval; default 5m
```

Changes to `retention`, `raw` and `resolution` apply on live reload; switching `enabled` needs a restart (ezDash logs a hint once).

Once per hour (and at startup) the history is compacted: points older than `raw` are replaced by their average per `resolution` interval, stamped at the start of the interval, and points older than `retention` are deleted.

Graphs read the history on the same time grid as Prometheus' `query_range`. A grid point shows the average of the points in its step; if the step holds no point, the most recent point of the last 5 minutes (or of the last `resolution`, if that is longer) is used, so a step shorter than the poll interval does not create gaps. Longer outages stay gaps.

## Crash safety

- New points are appended to the file and flushed with `fsync` every 10 seconds, so a crash or power loss loses at most the last 10 seconds.
- Every record carries a CRC-32 checksum. On startup a torn or damaged record at the end of the file is cut off (logged as a warning with the number of bytes); everything before it is kept.
- A file with an unknown header is not touched: it is renamed to `history.ezh.corrupt-<unix-time>` (logged as an error) and ezDash starts with an empty history.
- Compaction writes a complete new file next to the old one, syncs it and atomically renames it into place, so the file is never half-rewritten.
- If writing fails (for example a full disk), ezDash logs the error once, keeps the data in memory and rewrites the whole file at the next compaction.
- ezDash always starts, whatever state the history file is in.

## Sizing

Each point takes 29 bytes on disk and about 16–32 bytes of memory. Per series, with the defaults and a poll interval `p`:

| Poll interval | Points per series (24h raw + 6d at 5m) | Disk per series | 100 series | 1000 series |
| --- | --- | --- | --- | --- |
| 15s | 5760 + 1728 = 7488 | ~217 KB | ~22 MB | ~217 MB |
| 30s | 2880 + 1728 = 4608 | ~134 KB | ~13 MB | ~134 MB |
| 60s | 1440 + 1728 = 3168 | ~92 KB | ~9 MB | ~92 MB |

Between compactions the file grows by the points of up to one hour. Memory use is roughly the same order as the file size. To shrink the history, lower `raw` first: raw points dominate the size.
