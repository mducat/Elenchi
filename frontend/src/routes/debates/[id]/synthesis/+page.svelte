<script lang="ts">
	// What a debate comes to. As long as it is open, a draft that changes with it; concluded on, an
	// article that keeps its date. `?n=` shows an earlier one of a debate that was opened again, and
	// `?reopen` is for the person who has something to add.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, errorMessage, HttpError } from '$lib/api';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import { download, slug } from '$lib/download';
	import { standalone } from '$lib/standalone';
	import { followDebate } from '$lib/live.svelte';
	import { session } from '$lib/session.svelte';
	import type { ClaimElsewhere, Debate, Synthesis } from '$lib/types';
	import FactNews from '$lib/components/FactNews.svelte';
	import QuestionTitle from '$lib/components/QuestionTitle.svelte';
	import SayWhy from '$lib/components/SayWhy.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import SynthesisArticle from '$lib/components/SynthesisArticle.svelte';
	import SynthesisFile from '$lib/components/SynthesisFile.svelte';

	const id = $derived(page.params.id as string);
	const base = $derived(`/debates/${id}`);
	const number = $derived(Number(page.url.searchParams.get('n')) || undefined);
	let debate = $state<Debate | null>(null);
	let synthesis = $state<Synthesis | null>(null);
	let links = $state<ClaimElsewhere[]>([]);
	let error = $state('');

	async function refresh() {
		try {
			[debate, synthesis, links] = await Promise.all([api.getDebate(id), api.synthesis(id, number), api.links(id).catch(() => [])]);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void [id, number, i18n.locale]; // the questions follow the language
		error = '';
		deciding = page.url.searchParams.has('reopen') ? 'reopen' : null;
		refresh();
	});
	$effect(() => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		const stop = followDebate(id, () => {
			clearTimeout(timer);
			timer = setTimeout(refresh, 250);
		});
		return () => {
			clearTimeout(timer);
			stop();
		};
	});

	const own = $derived(synthesis?.conclusion);
	const last = $derived(synthesis?.conclusions[0]);
	/** The dated ones that the top of the page does not already tell. */
	const others = $derived(synthesis?.conclusions.filter((c) => c.number !== (own ?? last)?.number) ?? []);
	const reviewed = $derived(!!synthesis && synthesis.counts.arguments + synthesis.counts.objections > synthesis.counts.pending);
	/** Better done before, while the debate is open. */
	const before = $derived(synthesis ? [
		{ n: synthesis.counts.pending, key: 'conclude.pending' as const, href: `${base}?tab=review`, action: t('conclude.review') },
		{ n: synthesis.listed ? 0 : 1, key: 'conclude.unlisted' as const, href: base, action: t('conclude.list') },
		{ n: synthesis.listed ? synthesis.unlinked.length : 0, key: 'conclude.unlinked' as const, href: base, action: t('conclude.link') }
	].filter((x) => x.n) : []);

	/** What the reader can do about it, and what they are about to do. */
	const decision = $derived(own ? (!own.reopened_at && debate?.can_reopen ? 'reopen' : null) : debate?.can_conclude ? 'conclude' : null);
	let deciding = $state<'conclude' | 'reopen' | null>(null);
	async function conclude() {
		error = '';
		try {
			await api.conclude(id, synthesis!.snapshot_hash);
			deciding = null;
			await refresh();
			scrollTo({ top: 0 });
		} catch (e) {
			error = errorMessage(e);
			if (e instanceof HttpError && e.status === 409) await refresh(); // it changed meanwhile
		}
	}
	/** A synthesis that will not change, of a debate that anyone can read, can go anywhere. */
	const savable = $derived(!!own && !own.reopened_at && debate?.visibility === 'PUBLIC');
	function save() {
		const { question } = synthesis!;
		download(standalone(SynthesisFile, { question, synthesis: synthesis! }, `${question} · ${t('synthesis.title')}`), 'text/html', `${slug(debate!.title)}.html`);
	}
	async function reopen(reason: string) {
		await api.reopen(id, reason);
		await goto(base);
	}
</script>

<svelte:head><title>{t('synthesis.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#if debate && synthesis}
	<article class="card">
		<a class="crumb" href={base}>← {debate.title}</a>
		<p class="kicker">{own ? t('synthesis.dated', { date: day(own.concluded_at) }) : t('synthesis.draft')}</p>
		<QuestionTitle question={synthesis.question} />
		<p class="muted">
			{t('synthesis.from', { arguments: t('count.arguments', { n: synthesis.counts.arguments }), objections: t('count.objections', { n: synthesis.counts.objections }), people: t('synthesis.people', { n: synthesis.people.length }) })}
			{#if own}{t('synthesis.concludedBy', { who: own.concluded_by })}{/if}
		</p>

		{#if own?.reopened_at}
			<p class="notice">{t('synthesis.reopened', { date: day(own.reopened_at), who: own.reopened_by ?? '', why: own.reopened_for ?? '' })} <a href={`${base}/synthesis`}>{t('synthesis.latest')}</a></p>
		{:else if !own && last}
			<p class="notice">{t('synthesis.earlier', { date: day(last.concluded_at), who: last.reopened_by ?? '', why: last.reopened_for ?? '' })} <a href={`${base}/synthesis?n=${last.number}`}>{t('synthesis.read')}</a></p>
		{/if}

		{#if savable || (decision && deciding !== decision)}
			<div class="row">
				{#if savable}<button title={t('synthesis.saveHint')} onclick={save}>{t('synthesis.save')}</button>{/if}
				{#if decision && deciding !== decision}<button class:primary={!own} onclick={() => (deciding = decision)}>{t(own ? 'conclude.reopen' : 'conclude.do')}</button>{/if}
			</div>
		{/if}
		{#if decision && deciding === decision}
			{#if own}
				<div class="decision">
					<SayWhy label={t('conclude.why')} hint={t('conclude.whyHint')} submit={t('conclude.reopen')} onsay={reopen} onclose={() => (deciding = null)} />
				</div>
			{:else}
				<div class="decision">
					<h2>{t('conclude.title')}</h2>
					<p>{t(reviewed ? 'conclude.hint' : 'conclude.nothing')}</p>
					{#if before.length}
						<ul>{#each before as x (x.key)}<li>{t(x.key, { n: x.n })} <a href={x.href}>{x.action}</a></li>{/each}</ul>
					{/if}
					<div class="row">
						{#if reviewed}<button class="primary" onclick={conclude}>{t('conclude.confirm')}</button>{/if}
						<button onclick={() => (deciding = null)}>{t('home.cancel')}</button>
					</div>
				</div>
			{/if}
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}

		<FactNews debateId={id} />

		{#key synthesis.conclusion?.number}<SynthesisArticle {synthesis} {links} />{/key}

		<footer>
			<p>{t('synthesis.tookPart')} {#each synthesis.people as who, i (who)}{i ? ', ' : ''}<a href={`/users/${who}`}>{who}</a>{/each}.</p>
			{#each others as c (c.number)}
				<p>
					<a href={`${base}/synthesis?n=${c.number}`}>{t('synthesis.dated', { date: day(c.concluded_at) })}</a>{#if c.reopened_at}{'. '}{t('synthesis.reopened', { date: day(c.reopened_at), who: c.reopened_by ?? '', why: c.reopened_for ?? '' })}{/if}
				</p>
			{/each}
			<p title={`${t('summary.snapshot')} ${synthesis.snapshot_hash.slice(0, 12)} · ${synthesis.engine}`}>{t('synthesis.method')}</p>
		</footer>
	</article>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else}
	<Skeleton variant="header" />
	<Skeleton variant="lines" count={6} />
{/if}

<style>
	article { max-width: 50rem; margin: 0 auto; padding: clamp(20px, 5vw, 56px); border: none; border-radius: 14px; }
	article > :global(h1) { font-size: clamp(1.8rem, 3.6vw, 2.6rem); }
	article > :global(h1.long) { font-size: clamp(1.5rem, 2.8vw, 2rem); }
	.crumb { color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	.kicker { margin: 24px 0 6px; font-weight: 600; color: var(--ink-3); }
	.muted { margin: 12px 0 0; }
	.notice { margin: 18px 0 0; }

	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	button:not(.primary) { border-color: var(--field); background: transparent; }
	.row { margin-top: 20px; }
	.decision { margin-top: 20px; padding: 20px 22px; border-radius: 12px; background: var(--paper); }
	.decision h2 { margin: 0 0 6px; font-size: 1.2rem; }
	.decision p { margin: 0; }
	.decision ul { margin: 12px 0 0; padding-left: 1.1rem; }
	.decision .row { margin-top: 18px; gap: 8px 12px; }
	.error { margin: 14px 0 0; }

	footer { display: grid; gap: 8px; margin-top: 44px; padding-top: 18px; border-top: 1px solid var(--rule); color: var(--ink-3); }
	footer p { margin: 0; overflow-wrap: anywhere; }
</style>
