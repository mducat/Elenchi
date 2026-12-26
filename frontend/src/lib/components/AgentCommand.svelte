<script lang="ts">
	// The command that runs the agents of an exchange, on the machine of who asked for them. Shown once, with its key.
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { command }: { command: string } = $props();
	let copied = $state('');
	let error = $state('');
	async function copy() {
		error = '';
		try {
			await navigator.clipboard.writeText(command);
			copied = command;
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="command">
	<label>{t('agents.command')}
		<textarea readonly rows="3" value={command}></textarea>
	</label>
	<p class="muted">{t('agents.commandHint')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<button class="primary" onclick={copy}>{t(copied === command ? 'llm.copied' : 'llm.copy')}</button>
</div>

<style>
	.command { display: grid; gap: 10px; justify-items: start; }
	label { display: grid; gap: 4px; width: 100%; }
	p { margin: 0; max-width: 46rem; }
	textarea { font-family: ui-monospace, monospace; font-size: .9rem; overflow-wrap: anywhere; min-height: 0; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
</style>
