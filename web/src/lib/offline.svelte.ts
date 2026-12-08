/** True while the last API answer came from the offline cache or the network failed (set by api.ts). */
export const offline = $state({ value: false })

/**
 * A (re)connected stream should load the dashboard: none loaded yet, or the shown one
 * came from the offline cache (the fresh answers reset the flag).
 */
export const needsLoad = (dashboardLoaded: boolean): boolean => !dashboardLoaded || offline.value
