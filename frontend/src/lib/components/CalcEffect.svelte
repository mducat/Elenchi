<script lang="ts">
	// What a change does to the outcome, coloured when it brings it closer to the goal or further.
	import { amount } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcModel } from '$lib/types';

	let { was, would, outcome }: { was: number; would: number; outcome: CalcModel['outcome'] } = $props();
	const before = $derived(amount(was, outcome.unit));
	const after = $derived(amount(would, outcome.unit));
	const better = $derived(outcome.goal_direction === 'at_most' ? would < was : would > was);
</script>

{#if before === after}{t(was === would ? 'calc.sameResult' : 'calc.hardly', { y: outcome.year })}{:else}{t('calc.from', { x: before })} <span class:better class:worse={!better}>{after}</span> {t('calc.inYear', { y: outcome.year })}{/if}

<style>
	.better { color: var(--ok); }
	.worse { color: var(--attack); }
</style>
