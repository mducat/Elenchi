<script lang="ts">
	// What agents were given of the documents of a private debate, document by document. It stays, whatever happens next.
	import { api } from '$lib/api';
	import { linkTo, placeOfSent, resultOf } from '$lib/documents';
	import { t } from '$lib/i18n.svelte';
	import type { DocumentSent } from '$lib/types';

	let { debateId, version = 0 }: { debateId: string; version?: unknown } = $props();
	let sent = $state<DocumentSent[]>([]);
	$effect(() => {
		void version;
		api.documentsSent(debateId).then((s) => (sent = s), () => {}); // the documents tell what went wrong
	});
	/** Those of the deleted documents are together: nothing is left to tell them apart. */
	const files = $derived([...Map.groupBy(sent, (s) => s.document_id ?? '')].map(([id, list]) => ({
		id, name: list[0].document,
		// What several turns were given is told once.
		parts: [...Map.groupBy(list, (s) => JSON.stringify([s.debate_id, s.exchange_id, s.kind, s.position, s.last_position, s.sheet, s.formula, s.document_id ? '' : s.turn])).values()]
	})));
</script>

{#if sent.length}
	<details>
		<summary>{t('sent.title')} <span class="muted">({t('sent.count', { n: files.reduce((n, f) => n + f.parts.length, 0) })})</span></summary>
		<p class="muted">{t('sent.hint')}</p>
		{#each files as f (f.id)}
			<h3>{f.name ?? t('sent.gone')}</h3>
			<ul>
				{#each f.parts as given (given)}
					{@const s = given[0]}
					<li>
						{#if s.document_id && s.kind !== 'OUTLINE'}<a href={linkTo(s)}>{placeOfSent(s)}</a>{:else}{placeOfSent(s)}{/if}{#if s.result !== undefined}{' : '}{resultOf(s.result)}{/if}
						<span class="muted">· {s.kind === 'OUTLINE' ? t('sent.from', { n: s.turn }) : t('sent.turns', { n: given.length, x: given.map((g) => g.turn).join(', ') })}{#if s.debate_id !== debateId}, <a href="/debates/{s.debate_id}">{s.debate}</a>{/if}</span>
					</li>
				{/each}
			</ul>
		{/each}
	</details>
{/if}

<style>
	summary { min-height: 28px; cursor: pointer; font-weight: 600; }
	summary .muted { font-weight: 400; }
	h3, p { margin: 12px 0 0; }
	h3 { font-size: 1rem; letter-spacing: 0; overflow-wrap: anywhere; }
	ul { display: grid; gap: 6px; margin: 6px 0 0; padding-left: 1.2rem; }
	li { overflow-wrap: anywhere; }
</style>
