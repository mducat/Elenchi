import { ready } from '$lib/i18n.svelte';

// SPA mode: identity lives in the browser (dev auth header), so no SSR.
export const ssr = false;
export const prerender = false;
export const load = () => ready;
