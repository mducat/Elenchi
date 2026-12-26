/** The models that agents can run with: how a reader names them, and how Claude Code does. */
export const MODELS = [['Claude Sonnet', 'sonnet'], ['Claude Opus', 'opus'], ['Claude Haiku', 'haiku']];

export function agentCommand(name: string, key: string) {
	const model = MODELS.find(([n]) => n === name)?.[1];
	return `python scripts/agents.py --url ${location.origin}${model ? ` --model ${model}` : ''} --key ${key}`;
}
