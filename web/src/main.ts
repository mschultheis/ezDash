import 'uplot/dist/uPlot.min.css'
import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { reloadTheme, syncThemeMeta, themeParam } from './lib/theme'

// ?theme=<name> overrides the configured theme; otherwise the static <link> stays.
if (themeParam(location.search)) reloadTheme()
const themeLink = document.getElementById('ez-theme')
themeLink?.addEventListener('load', () => syncThemeMeta())
syncThemeMeta()

const app = mount(App, { target: document.getElementById('app')! })

export default app
