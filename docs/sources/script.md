# `script` source

Runs an executable from the `scripts` directory next to `ezdash.yaml` and reads a JSON document from its standard output.

```yaml
sources:
  - name: nas
    type: script
    command: nas-health.sh          # path below <config-dir>/scripts/
    args: ["--pool", "tank"]        # optional
    env:                            # optional, passed to the script
      NAS_TOKEN: "${EZDASH_SECRET_NAS_TOKEN}"
    timeout: 10s                    # optional, default 10s, at most 60s
```

## Contract

- `command` must name a file below `<config-dir>/scripts/`. Absolute paths and `..` are rejected when the configuration is loaded. Before every run the path is resolved (symbolic links included); a target outside the scripts directory fails with `script: outside scripts directory`, a missing, non-regular or non-executable file with `script: not found or not executable`.
- The file is executed directly, without a shell; use a shebang line (`#!/bin/sh`). `args` are passed unchanged. The working directory is the scripts directory.
- The script must exit with status 0 and print one JSON document (format below) to stdout.

## Environment

The script does not inherit ezDash's environment. It sees exactly:

| Variable | Value |
| --- | --- |
| `PATH` | `/usr/local/bin:/usr/bin:/bin` |
| `HOME` | a fresh empty temporary directory, deleted after the run |
| `LANG` | `C.UTF-8` |
| `EZDASH_SCRIPT_FORMAT` | `1` (the output format version ezDash expects) |
| each name under `env` | its value; `${EZDASH_SECRET_<NAME>}` and `${file:<path>}` references are expanded |

The names `PATH`, `HOME`, `LANG` and `EZDASH_SCRIPT_FORMAT` cannot be set in `env`.

## Limits

- Runtime: `timeout` (default 10s, at most 60s). When it expires, the script and every process it started (its whole process group) are killed and the tile shows `script: timeout`. After every run, processes the script left behind in its process group (for example `cmd &`) are killed as well; a script cannot start long-running background services. On shutdown a run that is already in progress is not interrupted; only its timeout bounds it.
- stdout: at most 1 MiB, otherwise `script: output too large`.
- stderr: at most 4 KiB are kept. It is only written to the ezDash log when a run fails, with secret values replaced by `***`; it never appears in a tile.
- At most 4 scripts run at the same time (across all script sources); further runs wait, within their timeout.
- A run is shared: all queries against one source within about two seconds use a single run.

## Output format version 1

```json
{
  "version": 1,
  "status": "warn",
  "message": "pool tank is 91% full",
  "values": { "used_pct": 91, "free_tb": 1.8 },
  "texts": { "pool_state": "ONLINE" },
  "series": { "used_pct": [[1765100000, 90.5], [1765103600, 91]] }
}
```

| Field | Required | Meaning |
| --- | --- | --- |
| `version` | yes | Format version, must be `1`. Other versions fail with `unsupported output version N (supported: 1)`. |
| `status` | no | `ok`, `warn` or `error`; becomes the tile status. Omitted means unspecified. |
| `message` | no | Short message shown with the tile. Cut to 200 characters. |
| `values` | no | Name → number. |
| `texts` | no | Name → string, at most 200 characters. |
| `series` | no | Name → list of `[unix seconds, number]` points, at most 1000 per series. Delivered as history for that name. |

Rules:

- Names match `[A-Za-z0-9_.-]{1,64}` and are unique across `values` and `texts` (a series may share the name of a value).
- At most 200 values and texts together.
- Numbers must be finite JSON numbers; strings, `null` and other types fail with an error naming the entry. Point times are integers.
- Unknown fields and trailing data after the document are errors. Field names match case-insensitively (`Values` is read as `values`), so only names that differ in more than case count as unknown.
- `message` and `texts` are redacted: every expanded secret value from `env` is replaced by `***`.

An invalid document fails the run with `script: invalid output: <reason>`; a non-zero exit with `script: exit status N`.

## Queries

| Query | Result |
| --- | --- |
| `<name>` of a value | one sample with the number |
| `<name>` of a text | one sample without a number; the string is its text |
| `<name>` of a series only | one sample without a number, with the series as history |
| `*` | every value and text as one sample each, labelled `name=<name>`, sorted by name; names that exist only in `series` are not included |

An unknown name fails with `script output has no value "<name>"`. Every query also carries `status` and `message` from the output.

## Example

`scripts/nas-health.sh`:

```sh
#!/bin/sh
# Reports usage of a ZFS pool on a NAS via its HTTP API.
# Arguments: --pool <name>; environment: NAS_TOKEN.
set -eu

pool=tank
[ "${1:-}" = "--pool" ] && pool=$2

json=$(curl -fsS -H "Authorization: Bearer $NAS_TOKEN" \
	"https://nas.home.example/api/pools/$pool") || {
	echo "request failed" >&2
	exit 1
}
used=$(printf '%s' "$json" | jq '.used_pct')
state=$(printf '%s' "$json" | jq -r '.state')

status=ok
[ "$used" -ge 90 ] && status=warn
[ "$state" != "ONLINE" ] && status=error

printf '{"version":1,"status":"%s","message":"pool %s is %s%% full",' \
	"$status" "$pool" "$used"
printf '"values":{"used_pct":%s},"texts":{"pool_state":"%s"}}\n' \
	"$used" "$state"
```

Make it executable (`chmod +x scripts/nas-health.sh`) and bind tiles to the queries `used_pct`, `pool_state` or `*`.

Scripts need a writable `/tmp` (each run gets a temporary `HOME` there); with a read-only root filesystem, mount an `emptyDir` or `tmpfs` at `/tmp`.
