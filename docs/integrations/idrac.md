# Dell iDRAC

Template: `idrac` · [All integrations](index.md)

Shows the power state and overall health of the server, the inlet
temperature and the current power draw, read from the iDRAC Redfish API
(a `list` tile).

- Params: `url` (required, https), `user` (required), `password` (required,
  secret), `id` (Redfish system and chassis id, default `System.Embedded.1`),
  `title`.
- User: create an iDRAC user with the *Read Only* role (iDRAC Settings, Users)
  and use HTTP basic authentication with it.
- Requests (all `GET`): `/redfish/v1/Systems/<id>` (`PowerState`,
  `Status.HealthRollup`), `/redfish/v1/Chassis/<id>/Thermal`
  (`Temperatures[]` entry with `PhysicalContext == "Intake"`, `ReadingCelsius`)
  and `/redfish/v1/Chassis/<id>/Power`
  (`PowerControl[0].PowerConsumedWatts`). The tile turns warn above 35 and
  critical above 42 °C; these are fixed defaults of the template, ezDash does
  not read Dell's own sensor thresholds. The inlet sensor is found by its
  Redfish `PhysicalContext` and not by name, because Dell changed the sensor
  name between firmware versions. The `Thermal` and `Power` resources are
  the classic Redfish ones that iDRAC8 and iDRAC9 serve; newer firmware also
  offers `ThermalSubsystem` and `PowerSubsystem`, which this template does not
  use.
- Certificate: iDRAC ships a self-signed certificate. Upload a trusted one, or
  define an `http` source with `insecure_tls` in `sources.yaml` (a template
  source with a secret cannot set `insecure_tls`).
- Verification: `source`. Resource paths and property names follow the DMTF
  Redfish `ComputerSystem`, `Thermal` and `Power` schemas as read by
  https://github.com/mrlhansen/idrac_exporter (`internal/collector/client.go`)
  and used by https://github.com/dell/iDRAC-Redfish-Scripting, checked
  2026-12-10. The fixtures are written from those sources, not from a server;
  the `Intake` context of the Dell inlet sensor is the least certain part
  (hence the `no_value` hint).

```yaml
- template: idrac
  params:
    url: https://idrac.home.example
    user: monitor
    password: ${EZDASH_SECRET_IDRAC_PASSWORD}
```
