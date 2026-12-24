<script lang="ts">
	// What was decided about an argument or an objection: by whom, when, why, and what its author answered.
	import { ago, t } from '$lib/i18n.svelte';
	import type { Review } from '$lib/types';

	let { reviews }: { reviews: Review[] } = $props();
</script>

{#if reviews.length}
	<ul>
		{#each reviews as r (r.created_at)}
			<li>
				<p class="who">{t(r.decision === 'REJECTED' ? 'review.refusal' : 'review.validation', { who: r.reviewer })} · {ago(r.created_at)}{#if r.outdated}{' · '}{t('review.outdated')}{/if}</p>
				{#if r.reason}<p>{r.reason}</p>{/if}
				{#if r.reply}<p class="reply"><span class="who">{t('review.reply')}</span> {r.reply}</p>{/if}
			</li>
		{/each}
	</ul>
{/if}

<style>
	ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 12px; }
	li { display: grid; gap: 2px; padding-left: 14px; border-left: 3px solid var(--rule); }
	p { margin: 0; line-height: 1.45; overflow-wrap: anywhere; }
	.who { color: var(--ink-3); }
	.reply { margin-top: 4px; }
</style>
