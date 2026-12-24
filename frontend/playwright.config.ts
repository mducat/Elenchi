import { defineConfig, devices } from '@playwright/test';

// End-to-end journeys against a running API in development auth mode (never a public
// deployment: dev mode lets anyone act as anyone).
//
//   E2E_BASE_URL  the web app to test; when unset, `npm run preview` is started on :4173
//                 (its /api proxy goes to ELENCHI_API, default http://localhost:8080)
//   E2E_ADMIN     a handle listed in the API's ELENCHI_ADMIN_HANDLES (default e2eadmin)
const external = process.env.E2E_BASE_URL;

export default defineConfig({
	testDir: './e2e',
	timeout: 60_000,
	expect: { timeout: 10_000 },
	fullyParallel: true,
	workers: process.env.CI ? 2 : undefined,
	forbidOnly: !!process.env.CI,
	retries: process.env.CI ? 1 : 0,
	reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
	use: {
		baseURL: external ?? 'http://localhost:4173',
		// Recording every test takes a third of the run: CI only records the one it runs again.
		trace: process.env.CI ? 'on-first-retry' : 'retain-on-failure',
		screenshot: 'only-on-failure'
	},
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
	webServer: external
		? undefined
		: { command: 'npm run preview -- --port 4173 --strictPort', url: 'http://localhost:4173', reuseExistingServer: !process.env.CI }
});
