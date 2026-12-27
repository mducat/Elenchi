import { api, errorMessage } from './api';
import { session } from './session.svelte';
import type { Exchange, LlmConnector } from './types';

/** The models that agents can run with: how a reader names them, and how Claude Code does. */
export const MODELS = [['Claude Sonnet', 'sonnet'], ['Claude Opus', 'opus'], ['Claude Haiku', 'haiku']];

export function agentCommand(name: string, key: string) {
	const model = MODELS.find(([n]) => n === name)?.[1];
	return `python scripts/agents.py --url ${location.origin}${model ? ` --model ${model}` : ''} --key ${key}`;
}

/** The commands given since the page was opened, by exchange, comparison or resolution: another tab of the debate does not lose them. */
export const commands = $state<Record<string, string>>({});

/** The connectors of the reader, once they are known. */
export const linked = $state<{ list: LlmConnector[] | null }>({ list: null });
/** The one that would run agents, if any is open. */
export const openConnector = () => linked.list?.find((c) => c.open);

/** Keeps `linked` up to date, for an $effect. */
export function watchConnectors() {
	const who = session.handle;
	linked.list = null;
	if (!who) return;
	const look = async () => {
		if (document.hidden) return;
		try {
			const list = await api.connectors();
			if (who === session.handle) linked.list = list;
		} catch {
			/* the next one tells */
		}
	};
	look();
	const timer = setInterval(look, 4000);
	return () => clearInterval(timer);
}

/** Runs what was just made on the open connector, or else leaves the command that does, under its id. */
async function launchOn(id: string, model: string, secret: string, run: () => Promise<void>) {
	let failed: unknown;
	if (openConnector()) {
		try {
			return await run();
		} catch (e) {
			failed = e; // it was closed a moment ago
		}
	}
	commands[id] = agentCommand(model, secret);
	if (failed) console.warn(errorMessage(failed));
}
export const launch = (x: Exchange, secret: string) => launchOn(x.id, x.model, secret, () => api.runExchange(x.debate_id, x.id));
export const launchComparison = (id: string, model: string, secret: string) => launchOn(id, model, secret, () => api.runComparison(id));
export const launchResolution = (debate: string, id: string, model: string, secret: string) => launchOn(id, model, secret, () => api.runResolution(debate, id));
