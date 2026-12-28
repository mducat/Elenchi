import { api, errorMessage } from './api';
import { i18n, t } from './i18n.svelte';
import { session } from './session.svelte';
import type { Exchange, LlmConnector, LlmOffer } from './types';

/** The models of Claude Code: how a reader names them, and how it does. As in scripts/connector.py. */
const MODELS = [['Claude Sonnet', 'sonnet'], ['Claude Opus', 'opus'], ['Claude Haiku', 'haiku']];

export function agentCommand(name: string, key: string) {
	const model = MODELS.find(([n]) => n === name)?.[1];
	return `python scripts/agents.py --url ${location.origin}${model ? ` --model ${model}` : ` --as "${name}"`} --key ${key}`;
}

/** The commands given since the page was opened, by exchange, comparison or resolution: another tab of the debate does not lose them. */
export const commands = $state<Record<string, string>>({});

/** The connectors of the reader, once they are known. */
export const linked = $state<{ list: LlmConnector[] | null }>({ list: null });
/** The one that would run agents, if any is open. */
export const openConnector = () => linked.list?.find((c) => c.open);

const CLAUDE: LlmOffer[] = MODELS.map(([name]) => ({ name, paid: false, searches: true }));
/** The models that agents can speak with now. */
export const offers = () => openConnector()?.models ?? CLAUDE;

/** What to know of a model before agents speak with it. `without`: what is missing if it does not look things up online. */
export function modelNote(name: string, without?: 'agents.unsearched' | 'resolve.unsearched') {
	const o = offers().find((x) => x.name === name);
	if (!o) return t('agents.noModel');
	const cost = !o.paid ? t(CLAUDE.some((c) => c.name === name) ? 'agents.subscription' : 'agents.unpaid')
		: `${t('agents.paid')} ${o.limit ? t('agents.limit', { n: o.limit.toLocaleString(i18n.locale) }) : t('agents.noLimit')}`;
	return o.searches || !without ? cost : `${cost} ${t(without)}`;
}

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
