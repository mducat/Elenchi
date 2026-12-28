<script lang="ts">
	// Search across every debate you can see: debates by title or question, and claims —
	// with the debates each claim appears in ("this claim also appears in…").
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t, kindLabel } from '$lib/i18n.svelte';
	import { base, languageName } from '$lib/languages';
	import type { SearchResults } from '$lib/types';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let query = $state(page.url.searchParams.get('q') ?? '');
	let results = $state<SearchResults | null>(null);
	let loading = $state(false);
	let error = $state('');
	let input = $state<HTMLInputElement | null>(null);

	let timer: ReturnType<typeof setTimeout> | undefined;
	let seq = 0;
	$effect(() => {
		const q = query.trim();
		clearTimeout(timer);
		// Keep the address in step so a search can be shared or reloaded.
		const url = new URL(location.href);
		if (q) url.searchParams.set('q', q);
		else url.searchParams.delete('q');
		history.replaceState(history.state, '', url);
		if (q.length < 2) {
			results = null;
			loading = false;
			return;
		}
		loading = true;
		timer = setTimeout(async () => {
			const mine = ++seq;
			try {
				const r = await api.search(q);
				if (mine === seq) {
					results = r;
					error = '';
				}
			} catch (e) {
				if (mine === seq) error = errorMessage(e);
			} finally {
				if (mine === seq) loading = false;
			}
		}, 250);
		return () => clearTimeout(timer);
	});
	$effect(() => {
		input?.focus();
	});

	// Highlight the query in a text (case- and accent-insensitive), as safe text parts.
	const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase();
	function parts(text: string): { s: string; hit: boolean }[] {
		const q = fold(query.trim());
		if (q.length < 2) return [{ s: text, hit: false }];
		const f = fold(text);
		const out: { s: string; hit: boolean }[] = [];
		let i = 0;
		for (let j = f.indexOf(q); j >= 0; j = f.indexOf(q, j + q.length)) {
			if (j > i) out.push({ s: text.slice(i, j), hit: false });
			out.push({ s: text.slice(j, j + q.length), hit: true });
			i = j + q.length;
		}
		if (i < text.length) out.push({ s: text.slice(i), hit: false });
		return out;
	}
</script>

<svelte:head><title>{query ? `${query} — ` : ''}{t('search.title')} · Elenchi</title></svelte:head>

<h1>{t('search.title')}</h1>
<form class="searchbar" role="search" onsubmit={(e) => e.preventDefault()}>
	<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
	<input bind:this={input} bind:value={query} type="search" placeholder={t('search.placeholder')} aria-label={t('search.title')} />
</form>
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if query.trim().length < 2}
	<p class="muted">{t('search.hint')}</p>
{:else if loading && !results}
	<Skeleton variant="cards" count={3} />
{:else if results}
	{#if !results.debates.length && !results.statements.length}
		<p class="muted">{t('search.none', { q: results.query })}</p>
	{/if}
	{#if results.debates.length}
		<section aria-labelledby="sd-h">
			<h2 id="sd-h" class="label">{t('search.debates', { n: results.debates.length })}</h2>
			{#each results.debates as d (d.id)}
				<a class="hit card" href={`/debates/${d.id}`}>
					<span class="title" lang={d.language}>{#each parts(d.title) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}</span>
					<span class="sub" lang={d.language}>{#each parts(d.question) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}</span>
					{#if base(d.language) !== i18n.locale}<span class="meta" lang={d.language}>{languageName(d.language)}</span>{/if}
					{#if d.group_name}<span class="meta">{d.visibility === 'PRIVATE' ? '🔒 ' : ''}{d.group_name}</span>{/if}
				</a>
			{/each}
		</section>
	{/if}
	{#if results.statements.length}
		<section aria-labelledby="ss-h">
			<h2 id="ss-h" class="label">{t('search.claims', { n: results.statements.length })}</h2>
			{#each results.statements as s (s.id)}
				<div class="hit card claim">
					<a class="text" href={`/statements/${s.id}`}>
						<span class={`badge k-${s.kind}`}>{kindLabel(s.kind)}</span>
						{#each parts(s.text) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}
					</a>
					<span class="meta">
						{s.debates.length > 1 ? t('search.inDebates', { n: s.debates.length }) : t('search.inDebate')}
						{#each s.debates as d, i (d.id)}{i ? ' · ' : ' '}<a href={`/debates/${d.id}`}>{d.title}</a>{/each}
					</span>
				</div>
			{/each}
		</section>
	{/if}
{/if}

<style>
	.searchbar { display: flex; align-items: center; gap: .6rem; max-width: 46rem; margin: .5rem 0 1.5rem; padding: 0 .9rem;
		border: 1px solid var(--rule); border-radius: 12px; background: var(--surface); }
	.searchbar:focus-within { border-color: var(--accent); box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 18%, transparent); }
	.searchbar svg { width: 20px; height: 20px; flex: none; fill: none; stroke: var(--ink-3); stroke-width: 2; stroke-linecap: round; }
	.searchbar input { border: none; outline: none; background: transparent; padding: .8rem 0; font-size: 1.05rem; flex: 1; box-shadow: none; }
	.label { font-size: .75rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); margin: 1.5rem 0 .6rem; }
	section { max-width: 46rem; }
	.hit { display: grid; gap: .25rem; margin-bottom: .6rem; text-decoration: none; color: var(--ink); }
	a.hit:hover { border-color: var(--accent); }
	.title { font-size: 1.1rem; font-weight: 600; color: var(--accent); }
	.sub { color: var(--ink-2); font-size: .92rem; }
	.meta { font-size: .8rem; color: var(--ink-3); }
	.claim .text { color: var(--ink); text-decoration: none; font-size: 1.02rem; }
	.claim .text:hover { color: var(--accent); }
	mark { background: color-mix(in srgb, var(--warn) 28%, transparent); color: inherit; border-radius: 3px; padding: 0 1px; }
</style>
