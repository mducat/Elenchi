<script lang="ts">
	// Where a text of the page of an idea comes from: its debate, the camp that wrote it, and what the fact checker found.
	import type { Source } from '$lib/ideas';
	import { t } from '$lib/i18n.svelte';
	import type { IdeaClaim } from '$lib/types';

	let { from, claim, camp, check }: { from?: Source; claim?: string; camp?: string; check?: IdeaClaim['check'] } = $props();
</script>

{#if from}
	<p class="from">
		<a href={claim ? `/debates/${from.id}?tab=arguments&point=${claim}` : `/debates/${from.id}`} title={from.title} style:background={from.colour}>{from.label}</a>
		{#if camp}<span>{camp}</span>{/if}
		{#if check}<a class="check {check.verdict}" href="/debates/{from.id}?tab=overview#fact-{check.id}">{t(`facts.mark.${check.verdict}`)}</a>{/if}
	</p>
{/if}

<style>
	.from { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; margin: 0; font-size: .9rem; color: var(--ink-2); }
	a:not(.check) {
		max-width: 15rem; padding: 1px 9px; border-radius: 11px; color: var(--claim-ink); line-height: 1.45; text-decoration: none;
		overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
	}
	a:not(.check):hover { text-decoration: underline; }
	.check { font-weight: 600; color: var(--ink-2); }
	.CONFIRMED { color: var(--ok); }
	.CONTRADICTED { color: var(--attack); }
</style>
