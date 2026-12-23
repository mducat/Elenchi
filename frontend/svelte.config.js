import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/** @type {import('@sveltejs/kit').Config} */
export default {
	preprocess: vitePreprocess(),
	kit: {
		// Single-page app: the client is never authoritative for computed status (§3.3);
		// all data comes from the Go API.
		adapter: adapter({ fallback: 'index.html' })
	}
};
