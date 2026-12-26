// Who is acting. Two modes, decided by the API (GET /api/v1/auth/session):
//   dev  — a handle typed in the header bar, sent as X-Elenchi-User (local testing only)
//   oidc — real sign-in; the session lives in an HttpOnly cookie the page never reads
import type { User } from './types';

const KEY = 'elenchi.handle';
/** The last migration that this site was written for. A Go test keeps it up to date. */
const BUILD = '0037';

function load(): string {
	try {
		return localStorage.getItem(KEY) ?? '';
	} catch {
		return '';
	}
}

export const session = $state({
	mode: 'unknown' as 'unknown' | 'dev' | 'oidc',
	handle: load(),
	user: null as User | null,
	/** Which of the two was not updated: the API (to rebuild), or this page (to reload). */
	stale: '' as '' | 'api' | 'page'
});

/** Reads the age of the API in one of its answers. One that does not give it is from before it did. */
export function noteBuild(r: Response) {
	if (!r.ok) return; // perhaps not from the API
	const build = r.headers.get('X-Elenchi-Build') ?? '';
	session.stale = build === BUILD ? '' : build < BUILD ? 'api' : 'page';
}

export async function loadSession() {
	const headers: Record<string, string> = {};
	const devHandle = load();
	if (devHandle) headers['X-Elenchi-User'] = devHandle;
	try {
		const r = await fetch('/api/v1/auth/session', { headers });
		noteBuild(r);
		const s = await r.json();
		session.mode = s.mode === 'oidc' ? 'oidc' : 'dev';
		session.user = s.user ?? null;
		session.handle = session.mode === 'oidc' ? (s.user?.handle ?? '') : devHandle;
	} catch {
		session.mode = 'dev';
	}
}

/** Dev mode only. */
export function setHandle(h: string) {
	session.handle = h.trim().toLowerCase();
	try {
		localStorage.setItem(KEY, session.handle);
	} catch {
		/* storage unavailable: keep in memory */
	}
	loadSession();
}

export function loginHref(): string {
	const back = typeof location === 'undefined' ? '/' : location.pathname + location.search;
	return `/api/v1/auth/login?return=${encodeURIComponent(back)}`;
}

export async function logout() {
	await fetch('/api/v1/auth/logout', { method: 'POST' });
	session.user = null;
	session.handle = '';
	location.assign('/');
}
