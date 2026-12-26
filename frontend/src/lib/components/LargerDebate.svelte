<script lang="ts">
	// In a sub-question: what the debate that it comes from had granted, and that its agents do not argue about again.
	import { api } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { DebateRef } from '$lib/types';

	let { parent }: { parent: DebateRef } = $props();

	const TOLD = 12; // what the agents are told, see SETTLED_THERE in scripts/agents.py
	let granted = $state<{ id: string; text: string; by: string[] }[]>([]);
	$effect(() => {
		api.exchanges(parent.id).then(([latest]) => {
			const found = new Map<string, { id: string; text: string; by: string[] }>();
			for (const turn of latest?.turns ?? []) {
				const by = turn.camp ?? t(`agents.role.${turn.role}`);
				for (const g of turn.granted) {
					const point = found.get(g.id) ?? { id: g.id, text: g.text, by: [] };
					if (!point.by.includes(by)) point.by.push(by);
					found.set(g.id, point);
				}
			}
			granted = [...found.values()].slice(-TOLD);
		}, () => {}); // the page does without it
	});
</script>

{#if granted.length}
	<details class="card">
		<summary>{t('subs.granted', { n: granted.length })}</summary>
		<ul>{#each granted as g (g.id)}<li><a href="/statements/{g.id}">{g.text}</a> <span class="muted">{t('subs.grantedBy', { x: g.by.join(', ') })}</span></li>{/each}</ul>
	</details>
{/if}

<style>
	details { margin: 0 0 20px; }
	summary { cursor: pointer; font-weight: 600; }
	ul { display: grid; gap: 8px; max-width: 46rem; margin: 12px 0 0; padding-left: 1.2rem; }
	li { overflow-wrap: anywhere; }
</style>
