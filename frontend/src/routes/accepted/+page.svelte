<script lang="ts">
	// What the reader accepts, by debate: the arguments in boxes, then the claims accepted on their
	// own. Only they see it. What changed since is said, and accepted again or not.
	import { acceptances, holds, loadAcceptances } from '$lib/acceptances.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t, tOr } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { AcceptedArgument, AcceptedClaim } from '$lib/types';
	import ArgumentFigure from '$lib/components/ArgumentFigure.svelte';
	import Position from '$lib/components/Position.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let error = $state('');
	$effect(() => {
		if (!session.handle) return;
		error = '';
		loadAcceptances().catch((e) => (error = errorMessage(e)));
	});

	const parts = (a: AcceptedArgument) => [...a.premises, a.conclusion];
	const debates = $derived(acceptances.debates.map((d) => {
		const inArguments = new Set(d.arguments.flatMap(parts).map((c) => c.canonical_id));
		return { ...d, alone: d.claims.filter((c) => !inArguments.has(c.canonical_id)) };
	}));
	const out = (a: AcceptedArgument) => a.review_status === 'REJECTED' || a.review_status === 'RETRACTED';

	async function change(work: Promise<unknown>) {
		error = '';
		try {
			await work;
			await loadAcceptances();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const at = (debate: string, c: AcceptedClaim) => (c.withdrawn ? `/statements/${c.id}` : `/debates/${debate}?tab=arguments&point=${c.id}`);
</script>

<svelte:head><title>{t('accept.title')} · Elenchi</title></svelte:head>

{#snippet since(c: AcceptedClaim)}
	{#if c.withdrawn}<p class="since">{t('accept.withdrawn', { x: c.text })}</p>
	{:else if c.former !== undefined}<p class="since">{t('accept.reworded', { x: c.former })}</p>{/if}
{/snippet}
{#snippet choices(kind: 'statements' | 'inferences', id: string, again: boolean)}
	<div class="row">
		{#if again}<button class="yes" onclick={() => change(api.accept(kind, id))}>{t('accept.still')}</button>{/if}
		<button onclick={() => change(api.unaccept(kind, id))}>{t('accept.stop')}</button>
	</div>
{/snippet}

<h1>{t('accept.title')}</h1>
<p class="intro">{t('accept.intro')}</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if !session.handle}
	<p class="card none">{t('accept.signIn')}</p>
{:else if !acceptances.loaded}
	{#if !error}<Skeleton variant="cards" count={3} />{/if}
{:else}
	{#each debates as d (d.debate.id)}
		<section>
			<h2><a href={`/debates/${d.debate.id}?tab=arguments`}>{d.debate.title}</a></h2>
			<Position debateId={d.debate.id} />
			{#if d.arguments.length}<h3>{t('accept.arguments')}</h3>{/if}
			{#each d.arguments as a (a.id)}
				<article class="card">
					<p class="scheme">{tOr(`scheme.${a.scheme}`, a.scheme)}</p>
					<ArgumentFigure word={t('steps.supports')} claim={{ text: a.conclusion.text, href: at(d.debate.id, a.conclusion) }}
						from={a.premises.map((c) => ({ text: c.text, type: c.scheme ?? a.scheme, own: !!c.scheme, href: at(d.debate.id, c) }))} />
					{#each parts(a) as c (c.canonical_id)}{@render since(c)}{/each}
					{#if out(a)}<p class="since">{t(a.review_status === 'REJECTED' ? 'accept.refused' : 'accept.argumentWithdrawn')}</p>{/if}
					{@render choices('inferences', a.id, !out(a) && !parts(a).some((c) => c.withdrawn) && !parts(a).every(holds))}
				</article>
			{/each}
			{#if d.alone.length}
				<h3>{t('accept.alone')}</h3>
				<ul>
					{#each d.alone as c (c.canonical_id)}
						<li class="card">
							<a class="claim" href={at(d.debate.id, c)}>{c.text}</a>
							{@render since(c)}
							{@render choices('statements', c.id, c.former !== undefined && !c.withdrawn)}
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{:else}
		<div class="card none"><p><strong>{t('accept.none')}</strong></p><p>{t('accept.noneHint')} <a href="/">{t('accept.toDebates')}</a></p></div>
	{/each}
{/if}

<style>
	h1 { margin: 4px 0 10px; font-size: clamp(2rem, 4vw, 2.8rem); letter-spacing: -.03em; }
	.intro { max-width: 46rem; color: var(--ink-3); }
	section { display: grid; gap: 14px; margin-top: 36px; }
	h2, h3 { margin: 0; }
	h2 a { color: var(--ink); text-decoration-thickness: 2px; text-underline-offset: 5px; text-decoration-color: var(--rule); }
	h2 a:hover { text-decoration-color: currentColor; }
	h3 { margin-top: 10px; }
	ul { display: grid; gap: 10px; margin: 0; padding: 0; list-style: none; }
	.card { margin: 0; padding: clamp(18px, 2.4vw, 28px); border: none; border-radius: 14px; }
	.scheme { margin: 0 0 14px; color: var(--ink-3); }
	.scheme::first-letter { text-transform: uppercase; }
	.claim { color: var(--ink); font-size: 1.1rem; font-weight: 600; text-decoration: none; overflow-wrap: anywhere; }
	.claim:hover { text-decoration: underline; text-underline-offset: 3px; }
	.since { margin: 14px 0 0; color: var(--warn); overflow-wrap: anywhere; }
	.row { margin-top: 16px; }
	.row button { min-height: 40px; padding: 0 16px; border-color: var(--field); background: transparent; font-weight: 600; }
	.row .yes { border: 2px solid var(--ink); }
	.none { color: var(--ink-3); }
	.none p { margin: 0; }
	.none strong { color: var(--ink); }
	.intro + .none { margin-top: 28px; }
</style>
