import { expect, test } from 'vitest'
import { issueText, pinPayload, pinTarget, type DiscoveredTileDef } from './discovery'
import type { Page } from './types'

const jelly: DiscoveredTileDef = {
  id: 'k8s.ingress.media.jellyfin',
  title: 'Jellyfin',
  icon: 'jellyfin',
  href: 'https://jellyfin.home.example',
  size: '2x1',
  template: 'jellyfin',
  params: { url: 'https://jellyfin.home.example', api_key: '${EZDASH_SECRET_X}' },
  check: { kubernetes: 'media/jellyfin' },
  discovered: 'ingress media/jellyfin',
}

test('pinPayload keeps secret references and the check, drops discovered', () => {
  const p = pinPayload(jelly)
  expect(p).toEqual({
    id: 'k8s.ingress.media.jellyfin',
    title: 'Jellyfin',
    icon: 'jellyfin',
    href: 'https://jellyfin.home.example',
    size: '2x1',
    template: 'jellyfin',
    params: { url: 'https://jellyfin.home.example', api_key: '${EZDASH_SECRET_X}' },
    check: { kubernetes: 'media/jellyfin' },
  })
  expect('discovered' in p).toBe(false)
  // a copy: editing the payload does not change the discovered tile
  ;(p.params as Record<string, string>).url = 'x'
  expect(jelly.params?.url).toBe('https://jellyfin.home.example')
})

test('pinPayload of a link tile leaves out empty fields', () => {
  const p = pinPayload({ id: 'docker.z2m', title: 'Zigbee', widget: 'link', href: 'https://z2m.home.example', discovered: 'container z2m' })
  expect(p).toEqual({ id: 'docker.z2m', title: 'Zigbee', widget: 'link', href: 'https://z2m.home.example' })
})

test('pinTarget names the page and group the tile is in', () => {
  const tile = (id: string, discovered?: string) => ({ id, discovered }) as Page['groups'][0]['tiles'][0]
  const pages: Page[] = [
    { name: 'Home', groups: [{ name: 'Apps', showTitle: true, tiles: [tile('a')] }] },
    { name: 'Lab', groups: [{ name: 'Discovered', showTitle: true, tiles: [tile('docker.z2m', 'container z2m')] }] },
  ]
  expect(pinTarget(pages, 'docker.z2m')).toEqual({ page: 'Lab', group: 'Discovered' })
  expect(pinTarget(pages, 'nope')).toBeNull()
})

test('issueText names the object, or provider and kind for kind-level issues', () => {
  expect(issueText('docker', { ref: { provider: 'docker', kind: 'container', namespace: '', name: 'bad' }, object: 'container bad', key: 'ezdash.order', error: 'not an integer' }))
    .toBe('container bad: ezdash.order: not an integer')
  expect(issueText('kubernetes', { ref: { provider: 'kubernetes', kind: 'ingressroute', namespace: '', name: '' }, object: 'ingressroute (all)', error: 'HTTP 403' }))
    .toBe('kubernetes ingressroute: HTTP 403')
})
