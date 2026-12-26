/** The models that agents can run with: how a reader names them, and how Claude Code does. */
export const MODELS = [['Claude Sonnet', 'sonnet'], ['Claude Opus', 'opus'], ['Claude Haiku', 'haiku']];

export function agentCommand(name: string, key: string) {
	const model = MODELS.find(([n]) => n === name)?.[1];
	return `python scripts/agents.py --url ${location.origin}${model ? ` --model ${model}` : ''} --key ${key}`;
}

/** The commands given since the page was opened, by exchange: another tab of the debate does not lose them. */
export const commands = $state<Record<string, string>>({});
