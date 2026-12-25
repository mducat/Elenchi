<script lang="ts">
	// The other debates that share claims with this one, each with those claims.
	import { madeOfIt, placeOf } from '$lib/elsewhere';
	import { day, t } from '$lib/i18n.svelte';
	import type { ClaimElsewhere } from '$lib/types';

	let { links }: { links: ClaimElsewhere[] } = $props();
	const debates = $derived([...new Map(links.map((l) => [l.debate.id, l.debate])).values()]
		.map((d) => ({ ...d, claims: links.filter((l, i) => l.debate.id === d.id && links.findIndex((x) => x.debate.id === d.id && x.statement_id === l.statement_id) === i) })));
</script>

<ul class="debates">
	{#each debates as d (d.id)}
		<li>
			<a class="question" href={`/debates/${d.id}${d.concluded_at ? '/synthesis' : ''}`}>{d.question}</a>
			<span>{d.concluded_at ? t('links.concluded', { date: day(d.concluded_at) }) : t('links.open')}</span>
			<ul>
				{#each d.claims as l (l.statement_id)}<li><a href={placeOf(l)}>{l.text}</a> <span>{madeOfIt(l)}</span></li>{/each}
			</ul>
		</li>
	{/each}
</ul>

<style>
	ul { margin: 0; padding: 0; list-style: none; }
	.debates { display: grid; gap: 18px; }
	li { line-height: 1.45; overflow-wrap: anywhere; }
	.question { font-size: 1.08rem; font-weight: 600; }
	span { color: var(--ink-3); }
	a + span:not(:empty)::before { content: '· '; }
	ul ul { display: grid; gap: 4px; margin-top: 4px; padding-left: 14px; border-left: 2px solid var(--rule); }
	ul ul a { color: inherit; text-decoration: none; }
	ul ul a:hover { text-decoration: underline; text-underline-offset: 3px; }
</style>
