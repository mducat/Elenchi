import { defineConfig, devices } from '@playwright/test';
import e2e from './playwright.config';

// Pictures of the pages, to be read by somebody: `npm run shots` (see "Pictures of the pages" in
// the README). Same servers and variables as the browser tests.
export default defineConfig({
	testDir: './shots',
	outputDir: './test-results/shots',
	timeout: 60_000,
	fullyParallel: true,
	reporter: 'list',
	use: { ...e2e.use, ...devices['Desktop Chrome'], trace: 'off', screenshot: 'off', launchOptions: { executablePath: process.env.SHOTS_CHROMIUM } },
	projects: [
		{ name: 'scene', testMatch: 'scene.ts', timeout: 180_000 },
		{ name: 'pages', testMatch: 'pages.ts', dependencies: ['scene'] },
		{ name: 'index', testMatch: 'report.ts', dependencies: ['pages'] }
	],
	webServer: e2e.webServer
});
