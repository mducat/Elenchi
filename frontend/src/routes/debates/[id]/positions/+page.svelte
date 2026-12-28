<script lang="ts">
	// The groups of claims that people chose to show in a debate, against what the reader accepts:
	// what they share, what opposes them, and the rest. Their own come last, as others see them.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t, quoted } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, ShownClaim, ShownSet } from '$lib/types';
	import ReportButton from '$lib/components/ReportButton.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let sets = $state<ShownSet[] | null>(null);
	let error = $state('');
	let turn = 0;
	$effect(() => {
		void [session.handle, i18n.locale]; // what moderation masks is said in the language
		const mine = ++turn;
		error = '';
		Promise.all([api.getDebate(id), api.shownSets(id)]).then(
			(found) => { if (mine === turn) [debate, sets] = found; },
			(e) => { if (mine === turn) error = errorMessage(e); });
	});

	const others = $derived(sets?.filter((x) => !x.own) ?? []);
	const own = $derived(sets?.filter((x) => x.own) ?? []);
	const parts = (x: ShownSet) => {
		const common = x.claims.filter((c) => c.accepted);
		const opposed = x.claims.filter((c) => c.against.length);
		return { common, opposed, rest: x.claims.filter((c) => !c.accepted && !c.against.length) };
	};
	const point = (c: ShownClaim) => `/debates/${id}?tab=arguments&point=${c.id}`;
</script>

<svelte:head><title>{t('shown.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#snippet list(label: string, claims: ShownClaim[])}
	{#if claims.length}
		{#if label}<h3>{label}</h3>{/if}
		<ul>
			{#each claims as c (c.id)}
				<li>
					<a href={point(c)}>{c.text}</a>
					{#if c.against.length}<p>{t('shown.against', { x: c.against.map((a) => quoted(a.text)).join(', ') })}</p>{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

{#if debate && sets}
	<a class="crumb" href={`/debates/${id}?tab=arguments`}>← {debate.title}</a>
	<h1>{t('shown.title')}</h1>
	<p class="intro">{t('shown.intro')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#each others as x (x.id)}
		{@const p = parts(x)}
		{@const compared = p.common.length + p.opposed.length > 0}
		<article class="card">
			<header>
				<h2>{x.name}</h2>
				<p>{t('shown.by')} <a href={`/users/${x.author_handle}`}>{x.author_handle}</a></p>
			</header>
			{@render list(t('shown.common'), p.common)}
			{@render list(t('shown.opposed'), p.opposed)}
			{@render list(compared ? t('shown.rest') : '', p.rest)}
			{#if session.handle}<footer><ReportButton targetType="claim_set" targetId={x.id} /></footer>{/if}
		</article>
	{:else}
		<p class="card none">{t('shown.none')}</p>
	{/each}

	{#if own.length}
		<h2 class="own">{t('shown.own')}</h2>
		{#each own as x (x.id)}
			<article class="card"><header><h2>{x.name}</h2></header>{@render list('', x.claims)}</article>
		{/each}
	{/if}
	{#if session.handle}<p class="more">{t('shown.how')} <a href="/accepted">{t('accept.title')}</a></p>{/if}
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else}
	<Skeleton variant="header" />
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.crumb { color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	h1 { margin: 14px 0 10px; font-size: clamp(2rem, 4vw, 2.8rem); letter-spacing: -.03em; }
	.intro { max-width: 46rem; margin-bottom: 28px; color: var(--ink-3); }
	.card { max-width: 50rem; margin: 0 0 16px; padding: clamp(18px, 2.4vw, 28px); border: none; border-radius: 14px; }
	header h2 { margin: 0; overflow-wrap: anywhere; }
	header p { margin: 4px 0 0; color: var(--ink-3); }
	h3 { margin: 20px 0 4px; font-size: 1rem; color: var(--ink-3); }
	ul { margin: 0; padding-left: 1.2rem; }
	header + ul { margin-top: 14px; }
	li { padding: 3px 0; font-size: 1.05rem; overflow-wrap: anywhere; }
	li a { color: var(--ink); text-decoration-color: var(--rule); text-underline-offset: 3px; }
	li a:hover { text-decoration-color: currentColor; }
	li p { margin: 2px 0 0; font-size: 1rem; color: var(--warn); }
	footer { margin-top: 18px; }
	.own { margin: 40px 0 14px; }
	.none, .more { color: var(--ink-3); }
</style>
