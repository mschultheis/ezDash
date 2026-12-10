# Grafana alerts

Template: `grafana-alerts` · [All integrations](index.md)

Shows how many Grafana-managed alerts are firing and pending.

- Params: `url` (required), `token` (required, secret), `title`.
- Token: a service account with the **Viewer** role is enough to read alert
  state; create a token for it (`glsa_...`).
- Request: `GET /api/prometheus/grafana/api/v1/alerts` with
  `Authorization: Bearer <token>`. `Firing` counts alerts whose `state` is
  exactly `Alerting`, `Pending` those with state `Pending`.
- Limitation: Grafana appends the reason to some states, e.g. `Alerting (Error)`
  or `Normal (NoData)`. The path filter compares exactly, so these are **not
  counted**.
- Source: Grafana source, `pkg/services/ngalert/api/prom.go` (Context7
  `/grafana/grafana`), checked 2026-12-08.
- Verification: `live` (`meta.verified`), against Grafana 13.4.0 with a Viewer service account token, 2026-12-10.

```yaml
- template: grafana-alerts
  params:
    url: https://grafana.example.com
    token: ${EZDASH_SECRET_GRAFANA}
```
