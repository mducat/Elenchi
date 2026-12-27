import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [sveltekit()],
	server: {
		// Same-origin in development: no CORS needed.
		proxy: { '/api': process.env.ELENCHI_API ?? 'http://127.0.0.1:8080' }
	}
});
