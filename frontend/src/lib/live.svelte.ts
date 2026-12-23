// Live debate updates: follows GET /api/v1/debates/{id}/events (Server-Sent Events).
// fetch() is used instead of EventSource so the dev identity header can be sent; the
// stream reconnects with backoff, and the caller is told when something changed so it
// can refresh what it shows.
import { session } from './session.svelte';

export interface DebateChange { debate: string; what: string[] }

/** Connection state of every followed debate, for a small "live" indicator. */
export const liveState = $state({ connected: false });

export function followDebate(id: string, onChange: (c: DebateChange) => void): () => void {
	let stopped = false;
	let controller: AbortController | null = null;
	let delay = 1000;

	async function connect() {
		while (!stopped) {
			controller = new AbortController();
			try {
				const headers: Record<string, string> = { Accept: 'text/event-stream' };
				if (session.handle && session.mode !== 'oidc') headers['X-Elenchi-User'] = session.handle;
				const res = await fetch(`/api/v1/debates/${id}/events`, { headers, signal: controller.signal });
				if (res.status === 404 || res.status === 501) return; // not visible, or live updates disabled
				if (!res.ok || !res.body) throw new Error(`HTTP ${res.status}`);
				liveState.connected = true;
				delay = 1000;
				const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
				let buffer = '';
				for (;;) {
					const { value, done } = await reader.read();
					if (done) break;
					buffer += value;
					let end: number;
					while ((end = buffer.indexOf('\n\n')) >= 0) {
						const block = buffer.slice(0, end);
						buffer = buffer.slice(end + 2);
						let event = 'message';
						let data = '';
						for (const line of block.split('\n')) {
							if (line.startsWith('event:')) event = line.slice(6).trim();
							else if (line.startsWith('data:')) data += line.slice(5).trim();
						}
						if (event === 'change' && data) {
							try {
								onChange(JSON.parse(data));
							} catch {
								/* malformed event: ignore */
							}
						}
					}
				}
			} catch {
				/* network error or abort: retry below unless stopped */
			}
			liveState.connected = false;
			if (stopped) return;
			await new Promise((r) => setTimeout(r, delay));
			delay = Math.min(delay * 2, 30000);
		}
	}
	connect();
	return () => {
		stopped = true;
		controller?.abort();
		liveState.connected = false;
	};
}
