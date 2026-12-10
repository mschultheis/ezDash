# Host (Netdata)

Template: `netdata-host` · [All integrations](index.md)

Family `host`, backend `netdata`. CPU, RAM and load of a Netdata agent (a
`stat` tile with sparkline).

- Params: `url` (required, e.g. `http://nas.home.example:19999`), `token`
  (optional, secret bearer token), `title`.
- Charts: `system.cpu`, `system.ram` and `system.load`, read through the
  [`netdata` source](../sources/netdata.md).
- Verification: `docs` (Netdata REST API,
  https://learn.netdata.cloud/docs/developer-and-contributor-corner/rest-api/queries/).

```yaml
- template: netdata-host
  params:
    url: http://nas.home.example:19999
```
