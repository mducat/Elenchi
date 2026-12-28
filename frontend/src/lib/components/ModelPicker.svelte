<script lang="ts">
	// Which model agents speak with: those of the connector that is open, or else those of Claude Code. What it costs and what it cannot do is said by `modelNote`.
	import { offers } from '$lib/agents.svelte';
	import { t } from '$lib/i18n.svelte';

	let { value = $bindable() }: { value: string } = $props();
	const list = $derived(offers());
	$effect(() => {
		if (!list.some((o) => o.name === value)) value = list[0]?.name ?? ''; // another connector, or one that just opened
	});
</script>

<label>{t('agents.model')}
	<select bind:value disabled={!list.length}>{#each list as o (o.name)}<option value={o.name}>{o.name}</option>{/each}</select>
</label>

<style>
	label { display: grid; gap: 4px; }
	select { min-height: 44px; max-width: 100%; }
</style>
