# Longhorn

Template: `longhorn` · [All integrations](index.md)

Volume counts and disk capacity (a `list` tile, no authentication).

- Params: `url` (required; Longhorn manager or `longhorn-frontend` base URL),
  `title`.
- Requests: `GET /v1/volumes` (`robustness == "degraded"` is counted as
  `Degraded`) and `GET /v1/nodes` (the `disks` map of each node, summed over
  `storageMaximum` and `storageAvailable`).
- jsonpath has no arithmetic, so the tile shows `Capacity` and `Available`
  (unit `bbytes`) instead of "used".
- Source: confirmed against a live Longhorn manager (2026-12-08):
  `/v1/nodes` `data[*].disks.*.storageMaximum` and `storageAvailable`, and
  `/v1/volumes` `data[*].robustness`.
- Verification: `live` (`meta.verified`); see Source above.

```yaml
- template: longhorn
  params:
    url: http://longhorn-frontend.longhorn-system.svc
```
