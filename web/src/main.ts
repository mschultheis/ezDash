// i18n first: it registers the locale strategies before any text is rendered.
import { applyDocumentLanguage } from './lib/i18n'
import 'uplot/dist/uPlot.min.css'
import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import Kiosk from './Kiosk.svelte'
import { registerSW } from './lib/pwa'
import { reloadTheme, syncThemeMeta, themeParam } from './lib/theme'

applyDocumentLanguage()

// ?theme=<name> overrides the configured theme; otherwise the static <link> stays.
if (themeParam(location.search)) reloadTheme()
const themeLink = document.getElementById('ez-theme')
themeLink?.addEventListener('load', () => syncThemeMeta())
syncThemeMeta()

// Production only: a worker under `just dev` would cache the Vite dev server.
if (import.meta.env.PROD) registerSW()

// /kiosk/<profile> is the full-screen wall display; everything else the dashboard.
const kiosk = location.pathname.startsWith('/kiosk/')
if (kiosk) document.documentElement.classList.add('ez-kiosk')
const app = mount(kiosk ? Kiosk : App, { target: document.getElementById('app')! })

export default app
