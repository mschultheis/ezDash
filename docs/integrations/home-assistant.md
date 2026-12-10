# Home Assistant

Template: `home-assistant` · [All integrations](index.md)

Shows the state of up to three entities.

- Params: `url` (required), `token` (required, secret), `entity_1` (required),
  `entity_2`, `entity_3`, `label_1` ... `label_3` (default: the entity id),
  `unit_1` ... `unit_3`, `title`. A value is only shown when its `entity_n` is
  set. A stat tile shows at most three values, hence the limit of three entities.
- Token: a long-lived access token (profile page, "Security"). Home Assistant
  has no read-only token; create the token under a non-admin user to limit the
  damage if it leaks.
- Request: `GET /api/states/<entity_id>`, value `$.state`. A numeric state
  (`"21.5"`) is shown as a number, anything else (`on`, `home`) as text. To show
  an attribute such as a weather temperature, define your own source in
  `sources.yaml` and query `/api/states/weather.home $.attributes.temperature`.
- Source: Home Assistant REST API docs (https://developers.home-assistant.io/docs/api/rest/),
  checked 2026-12-08.
- Verification: `live` (`meta.verified`), against Home Assistant 2026.12.1, 2026-12-10.

```yaml
- template: home-assistant
  params:
    url: http://homeassistant.local:8123
    token: ${EZDASH_SECRET_HA}
    entity_1: sensor.living_room_temperature
    label_1: Living room
    unit_1: "°C"
    entity_2: binary_sensor.front_door
    label_2: Front door
```
