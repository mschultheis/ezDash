# Proxmox VE

Template: `proxmox` · [All integrations](index.md)

Shows how many nodes are online, how many VMs and containers run, the average
CPU load of the nodes and the RAM they use (a `list` tile).

- Params: `url` (required, with the port, e.g. `https://pve.home.example:8006`),
  `token_id` (required, `user@realm!tokenname`), `token_secret` (required,
  secret), `title`.
- Token: Datacenter, Permissions, API Tokens. Give the token the read-only
  `PVEAuditor` role on path `/`. With privilege separation (the default) the
  token needs its own permission; granting it to the user alone is not enough.
- Requests: `GET /api2/json/cluster/resources?type=node` and `?type=vm` with
  `Authorization: PVEAPIToken=<token_id>=<token_secret>`. Nodes online counts
  `status == "online"`, Running counts VMs and containers with
  `status == "running"`.
- `CPU load` is the average of the nodes' `cpu` fraction (0 to 1), shown with
  a bar; jsonpath has no arithmetic to turn it into a percentage. `RAM used` is
  the sum of the nodes' `mem` in bytes.
- Certificate: Proxmox VE ships a self-signed certificate, and templates never
  skip certificate checks. Install a trusted certificate (ACME or your own CA)
  or define the tile on an `http` source in `sources.yaml` with `insecure_tls`.
- Verification: `source`. Field names and the `type` enum (`vm`, `storage`,
  `node`, `sdn`) come from the API definition in the `pve-manager` source
  (`PVE/API2/Cluster.pm`), the header format from the Proxmox VE API wiki
  (https://pve.proxmox.com/wiki/Proxmox_VE_API), both checked 2026-12-10. The
  fixtures are written from that definition, not from a running cluster.

```yaml
- template: proxmox
  params:
    url: https://pve.home.example:8006
    token_id: monitor@pve!ezdash
    token_secret: ${EZDASH_SECRET_PVE}
```
