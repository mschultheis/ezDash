<script lang="ts">
  import { onMount } from 'svelte'
  import { getDashboard } from './lib/api'
  import type { Dashboard } from './lib/types'

  let dashboard: Dashboard | null = $state(null)
  let error: string | null = $state(null)

  onMount(async () => {
    try {
      dashboard = await getDashboard()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
  })
</script>

<main>
  <h1>{dashboard?.title ?? 'ezDash'}</h1>
  {#if error}<p>{error}</p>{/if}
</main>
