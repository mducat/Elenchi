<script lang="ts">
	// What a claim quotes from the documents of a group, for its members only.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { linkTo, placeOf, resultOf } from '$lib/documents';
	import { t } from '$lib/i18n.svelte';
	import { writer } from '$lib/writing.svelte';
	import type { DebateRef, DocumentCitation } from '$lib/types';

	let { claim, debates }: { claim: string; debates: DebateRef[] } = $props();
	let quotes = $state<DocumentCitation[]>([]);
	let error = $state('');
	const here = $derived(writer.handle && debates.find((d) => d.documents && !d.concluded_at && !d.archived)); // where one can be quoted
	const load = () => api.documentCitations(claim).then((q) => (quotes = q), (e) => (error = errorMessage(e)));
	onMount(load);
	async function remove(c: DocumentCitation) {
		error = '';
		try {
			await api.removeDocumentCitation(c.debate_id, c.id);
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

{#if quotes.length || here}
	<section aria-labelledby="docs-h">
		<h2 id="docs-h">{t('docs.of')}</h2>
		<p class="muted small">{t('docs.ofHint')}</p>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<ul>
			{#each quotes as c (c.id)}
				<li>
					{#if c.document_id}
						{#if c.quote}<blockquote>{c.quote}</blockquote>
						{:else if c.values}<div class="cells"><table><tbody>{#each c.values as row, i (i)}<tr>{#each row as x, j (j)}<td>{x}</td>{/each}</tr>{/each}</tbody></table></div>{/if}
						{#if c.result !== undefined}<p>{t('docs.calculated')} <strong>{resultOf(c.result)}</strong> <code>{c.formula}</code></p>{/if}
						<p class="small"><a href={linkTo(c)}>{placeOf(c)}</a>{#if c.heading}{' '}<span class="muted">({c.heading})</span>{/if}</p>
					{:else}<p>{t('docs.gone')}</p>{/if}
					<p class="small muted">{t('docs.who', { x: c.cited_by })}{#if c.removable}{' · '}<button onclick={() => remove(c)}>{t('docs.unquote')}</button>{/if}</p>
				</li>
			{/each}
		</ul>
		{#if here}<a class="btn" href="/debates/{here.id}?tab=documents&claim={claim}">{t('docs.citeHere')}</a>{/if}
	</section>
{/if}

<style>
	section { margin: 2.2rem 0; }
	h2 { margin: 0 0 .2rem; font-size: .78rem; font-weight: 700; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); }
	p, ul { margin: 0; }
	ul { padding: 0; list-style: none; }
	li { display: grid; gap: 4px; padding: .8rem 0; overflow-wrap: anywhere; }
	li + li { border-top: 1px solid var(--rule); }
	blockquote { margin: 0; padding-left: .8rem; border-left: 3px solid var(--rule); white-space: pre-line; }
	.cells { overflow-x: auto; }
	table { width: auto; }
	td { border: 1px solid var(--rule); }
	li button { padding: 0; border: none; background: none; font-size: inherit; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	code { overflow-wrap: anywhere; color: var(--ink-3); }
	.btn { margin-top: .6rem; }
</style>
