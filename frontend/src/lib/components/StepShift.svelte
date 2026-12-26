<script lang="ts">
	// How a step moved its thesis, with the words that show it. The reader judges: rules read it, not a person.
	import { t } from '$lib/i18n.svelte';
	import type { ThesisShift } from '$lib/types';

	let { shifts }: { shifts?: ThesisShift[] } = $props();
</script>

{#if shifts?.length}
	<ul title={t('shift.how')}>
		{#each shifts as s (s.kind)}
			<li>
				<span class="kind">{t(`shift.${s.kind}`)}</span>
				{t('shift.quote', { words: s.words })}
			</li>
		{/each}
	</ul>
{/if}

<style>
	ul { display: grid; gap: 4px; margin: 0; padding: 0; list-style: none; overflow-wrap: anywhere; }
	.kind { font-weight: 650; }
</style>
