import { execFile } from 'node:child_process';
import { chmodSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect, type APIRequestContext, type Browser, type Page } from '@playwright/test';

export const ADMIN = process.env.E2E_ADMIN ?? 'e2eadmin';

/** A handle unique to this run (dev auth creates the account on first use). */
export function handle(prefix: string): string {
	return `${prefix}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`.slice(0, 30);
}

/** A page acting as `who`, in `locale`, with first-visit hints dismissed. */
export async function pageAs(browser: Browser, who: string | null, locale: 'en' | 'fr' = 'en'): Promise<Page> {
	const ctx = await browser.newContext();
	await ctx.addInitScript(([h, l]) => {
		// First load only: later reloads keep what the test changed.
		if (localStorage.getItem('e2e.seeded')) return;
		localStorage.setItem('e2e.seeded', '1');
		if (h) localStorage.setItem('elenchi.handle', h);
		localStorage.setItem('elenchi.locale', l as string);
	}, [who, locale] as const);
	return ctx.newPage();
}

/** Calls the API directly as `who`, for setting the scene quickly. */
export async function api<T = any>(request: APIRequestContext, who: string, method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
	const res = await request.fetch(`/api/v1${path}`, {
		method,
		headers: { 'X-Elenchi-User': who, 'Content-Type': 'application/json' },
		data: body === undefined ? undefined : JSON.stringify(body)
	});
	expect(res.ok(), `${method} ${path} → ${res.status()} ${await res.text()}`).toBeTruthy();
	return res.status() === 204 ? (undefined as T) : res.json();
}

export async function newDebate(request: APIRequestContext, who: string, extra: Record<string, unknown> = {}) {
	const title = `E2E ${Date.now().toString(36)} ${Math.random().toString(36).slice(2, 7)}`;
	const d = await api<{ id: string; title: string }>(request, who, 'POST', '/debates', {
		title, question: `${title} — should we?`, kind: 'DELIBERATION', language: 'en', ...extra
	});
	return d;
}

/** Runs the command that a page gives, with a program that stands for Claude Code. Gives what it prints. */
export async function runAgents(command: string, program: string) {
	const claude = join(mkdtempSync(join(tmpdir(), 'claude-')), 'claude');
	writeFileSync(claude, program);
	chmodSync(claude, 0o755);
	return (await promisify(execFile)('python3', [...command.split(' ').slice(1), '--claude', claude], { cwd: '..' })).stdout;
}
