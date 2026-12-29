import { test } from '@playwright/test';
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { ADMIN, pageAs } from '../e2e/helpers';
import { OUT, SCENE, type Scene } from './common';

/** Who looks: nobody signed in, somebody who takes part, a newcomer with nothing yet, a guest of a group, a moderator. */
type Who = 'visitor' | 'lea' | 'hugo' | 'newcomer' | 'guest' | 'moderator';
const PAGES: [name: string, who: Who, path: (s: Scene) => string][] = [
	['home-visitor', 'visitor', () => '/'],
	['home', 'lea', () => '/'],
	['points', 'lea', (s) => `/debates/${s.heated}?tab=points`],
	['debate', 'visitor', (s) => `/debates/${s.posts}?tab=overview`],
	['debate-short', 'lea', (s) => `/debates/${s.tram}?tab=overview`],
	['debate-two-answers', 'lea', (s) => `/debates/${s.heated}?tab=overview`],
	['debate-defining', 'lea', (s) => `/debates/${s.freedom}`],
	['concepts', 'lea', (s) => `/debates/${s.freedom}?tab=concepts`],
	['concepts-empty', 'lea', (s) => `/debates/${s.tram}?tab=concepts`],
	['concepts-senses', 'hugo', (s) => `/debates/${s.senses}?tab=concepts`],
	['arguments', 'lea', (s) => `/debates/${s.posts}?tab=arguments`],
	['discussion', 'lea', (s) => `/debates/${s.posts}?tab=discussion`],
	['write', 'lea', (s) => `/debates/${s.tram}?tab=discussion&write=1`],
	['questions', 'lea', (s) => `/debates/${s.posts}?tab=questions`],
	['review', 'lea', (s) => `/debates/${s.posts}?tab=review`],
	['review-llm', 'hugo', (s) => `/debates/${s.tram}?tab=review`],
	['analysis', 'lea', (s) => `/debates/${s.posts}?tab=analysis`],
	['graph', 'lea', (s) => `/debates/${s.posts}/graph`],
	['graph-short', 'lea', (s) => `/debates/${s.tram}/graph`],
	['focus', 'lea', (s) => `/debates/${s.posts}/focus`],
	['synthesis-draft', 'lea', (s) => `/debates/${s.posts}/synthesis`],
	['synthesis', 'visitor', (s) => `/debates/${s.concluded}/synthesis`],
	['debate-concluded', 'lea', (s) => `/debates/${s.concluded}`],
	['support', 'lea', (s) => `/debates/${s.tram}/support`],
	['own-view', 'lea', (s) => `/debates/${s.tram}/own-view`],
	['own-view-guest', 'visitor', (s) => `/debates/${s.tram}/own-view`],
	['facts-empty', 'lea', (s) => `/debates/${s.tram}/facts`],
	['calculation', 'lea', (s) => `/debates/${s.posts}/calculation`],
	['calculation-empty', 'lea', (s) => `/debates/${s.tram}/calculation`],
	['predictions', 'lea', (s) => `/debates/${s.tram}/predictions`],
	['predictions-empty', 'lea', (s) => `/debates/${s.posts}/predictions`],
	['positions', 'lea', (s) => `/debates/${s.tram}/positions`],
	['rules', 'lea', (s) => `/debates/${s.tram}/settings`],
	['statement', 'lea', (s) => `/statements/${s.thesis}`],
	['accepted', 'lea', () => '/accepted'],
	['accepted-empty', 'newcomer', () => '/accepted'],
	['discover', 'visitor', () => '/discover'],
	['search', 'visitor', () => '/search?q=tramway'],
	['search-nothing', 'visitor', () => '/search?q=xylophone'],
	['ideas', 'lea', () => '/ideas'],
	['dictionary', 'visitor', () => '/dictionary'],
	['groups', 'lea', () => '/groups'],
	['groups-empty', 'newcomer', () => '/groups'],
	['group', 'lea', (s) => `/groups/${s.group}`],
	['group-join', 'guest', (s) => `/groups/join/${s.invite}`],
	['profile', 'lea', () => '/users/amina'],
	['llm', 'lea', () => '/llm'],
	['settings', 'lea', () => '/settings'],
	['moderation', 'moderator', () => '/moderation'],
	['moderation-log', 'moderator', () => '/moderation?tab=log'],
	['moderation-action', 'moderator', (s) => `/moderation/actions/${s.action}`],
	['not-found', 'visitor', () => '/debates/00000000-0000-0000-0000-000000000000']
];
const SCREENS = { desktop: { width: 1280, height: 900 }, phone: { width: 390, height: 844 } };
/** A long page is cut into parts that stay readable; past the last one, its end is not shown. */
const PART = { desktop: 1400, phone: 1700 };
const PARTS = 4;
const locale = (process.env.SHOTS_LANG ?? 'fr') as NonNullable<Parameters<typeof pageAs>[2]>;
const only = process.env.SHOTS_ONLY?.split(',');

for (const screen of ['desktop', 'phone'] as const)
	for (const [name, who, path] of PAGES.filter(([n]) => !only || only.includes(n)))
		test(`${screen} ${name}`, async ({ browser }) => {
			const scene: Scene = JSON.parse(readFileSync(SCENE, 'utf8'));
			const page = await pageAs(browser, who === 'visitor' ? null : who === 'moderator' ? ADMIN : who, locale);
			const problems: string[] = [];
			page.on('pageerror', (e) => problems.push(`error in the page: ${e.message}`));
			page.on('response', (r) => r.status() >= 500 && problems.push(`${r.status()} on ${new URL(r.url()).pathname}`));
			await page.emulateMedia({ reducedMotion: 'reduce', colorScheme: process.env.SHOTS_DARK ? 'dark' : 'light' });
			await page.setViewportSize(SCREENS[screen]);
			const url = path(scene);
			await page.goto(url);
			// Shown for good: nothing loads any more, for long enough that nothing follows.
			await page.waitForFunction(() => {
				const w = window as unknown as { calm?: number };
				if (!document.querySelector('main') || document.querySelector('.skeleton, .sk, [aria-busy="true"]')) w.calm = undefined;
				else w.calm ??= performance.now();
				return w.calm !== undefined && performance.now() - w.calm > 1200;
			}, undefined, { polling: 100, timeout: 30_000 }).catch(() => problems.push('still loading after 30 seconds'));

			const size = await page.evaluate(() => ({ w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight }));
			const { width } = SCREENS[screen];
			if (size.w > width) problems.push(`wider than the screen by ${size.w - width} px`);
			const dir = join(OUT, screen);
			mkdirSync(dir, { recursive: true });
			// The page may have been longer the last time.
			const before = join(dir, `${name}.json`);
			if (existsSync(before)) for (const f of JSON.parse(readFileSync(before, 'utf8')).files) rmSync(join(OUT, f), { force: true });
			const parts = Math.min(PARTS, Math.ceil(size.h / PART[screen]));
			const files: string[] = [];
			for (let i = 0; i < parts; i++) {
				const y = i * PART[screen];
				const file = `${name}${parts > 1 ? `-${i + 1}` : ''}.png`;
				await page.screenshot({ path: join(dir, file), fullPage: true, clip: { x: 0, y, width, height: Math.min(PART[screen], size.h - y) } });
				files.push(`${screen}/${file}`);
			}
			writeFileSync(join(dir, `${name}.json`), JSON.stringify({ name, screen, who, url, height: size.h, cut: size.h > PARTS * PART[screen], files, problems }));
			await page.context().close();
		});
