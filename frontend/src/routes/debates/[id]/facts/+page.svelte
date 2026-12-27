<script lang="ts">
	// Whether what a debate says of the world is still so. Its facts found online, those whose page changed first, with who
	// uses them and what somebody decided. Opening the pages again is asked by hand, or every month if somebody follows.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { ago, day, i18n, t } from '$lib/i18n.svelte';
	import { followDebate } from '$lib/live.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, DebateSupport, PageWatch, PageWatches, Statement } from '$lib/types';
	import { stateOf } from '$lib/watches';
	import FactWatch from '$lib/components/FactWatch.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let watches = $state<PageWatches | null>(null);
	let support = $state<DebateSupport | null>(null);
	let claims = $state<Statement[]>([]);
	let error = $state('');
	let failed = $state(''); // what was asked by hand
	let busy = $state(false);
	let opened = $state<Record<string, boolean>>({});

	$effect(() => {
		void [session.handle, i18n.locale];
		const mine = id;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const load = () => Promise.all([api.getDebate(mine), api.watches(mine), api.support(mine), api.statements(mine)]).then(
			(found) => { if (mine === id) [debate, watches, support, claims] = found; },
			(e) => { if (mine === id) error = errorMessage(e); });
		[debate, watches, error, failed, opened] = [null, null, '', '', {}];
		load();
		const stop = followDebate(mine, () => {
			clearTimeout(timer);
			timer = setTimeout(load, 250);
		});
		return () => { clearTimeout(timer); stop(); };
	});

	const facts = $derived(watches?.facts ?? []);
	const changed = $derived(facts.filter((f) => f.to_review));
	const others = $derived(facts.filter((f) => !f.to_review));
	const reading = $derived(facts.filter((f) => f.reading).length);
	const last = $derived(facts.flatMap((f) => f.readings.filter((r) => !r.by_person).map((r) => r.read_at)).sort().at(-1));
	const TONE: Record<string, string> = { SAME: 'ok', THERE: 'ok', CONTRADICTED: 'bad', RETRACTED: 'bad', MISSING: 'warn', UPDATED: 'warn', GONE: 'warn' };

	async function send(what: () => Promise<PageWatches>) {
		failed = '';
		busy = true;
		try {
			watches = await what();
		} catch (e) {
			failed = errorMessage(e);
		}
		busy = false;
	}
	async function follow(e: Event & { currentTarget: HTMLInputElement }) {
		const box = e.currentTarget;
		await send(() => api.followPages(id, box.checked));
		box.checked = !!watches?.followed_by; // as it is, if it was refused
	}
</script>

<svelte:head><title>{t('watch.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#snippet tag(f: PageWatch)}
	{@const state = stateOf(f)}
	<span class="tag {TONE[state] ?? ''}">{t(`watch.tag.${state}`)}</span>
{/snippet}
{#snippet body(f: PageWatch)}
	<FactWatch debateId={id} fact={f} editable={watches!.may_find} reopen={!!debate!.concluded_at && !!debate!.can_reopen} {claims} now={support} onchange={(w) => (watches = w)} />
{/snippet}

{#if debate && watches}
	<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
	<h1>{t('watch.title')}</h1>
	{#if facts.length}
		<div class="lead">
			<p>{t('watch.count', { n: facts.length })}</p>
			<p><strong>{changed.length ? t('watch.toReview', { n: changed.length }) : t(facts.some((f) => f.readings.length) ? 'watch.still' : 'watch.unread')}</strong></p>
			<p>{t('watch.kept')}</p>
		</div>
		{#if watches.may_read || last || reading}
			<div class="again">
				{#if watches.may_read}<button class="primary" disabled={busy || !!reading} onclick={() => send(() => api.readPagesAgain(id))}>{t('watch.read')}</button>{/if}
				<p role="status">{#if reading}{t('watch.reading', { n: reading })}{:else if last}{t('watch.last', { x: ago(last) })}{/if} {#if watches.may_read}{t('watch.readHint')}{/if}</p>
			</div>
		{/if}
		{#if failed}<p class="error" role="alert">{failed}</p>{/if}

		{#if changed.length}
			<h2>{t('watch.look')}</h2>
			{#each changed as f (f.id)}
				<article class="card">
					<div>{@render tag(f)}</div>
					<h3>{f.text}</h3>
					{@render body(f)}
				</article>
			{/each}
		{/if}
		{#if others.length}
			<section class="card list" aria-labelledby="others-h">
				<h2 id="others-h">{t(changed.length ? 'watch.others' : 'watch.all')}</h2>
				{#each others as f (f.id)}
					<details open={opened[f.id]} ontoggle={(e) => (opened[f.id] = e.currentTarget.open)}>
						<summary><span class="text">{f.text}{#if f.due && !opened[f.id]}<small>{t(f.due.past ? 'watch.duePast' : 'watch.due', { date: day(f.due.on) })}</small>{/if}</span>{@render tag(f)}</summary>
						{#if opened[f.id]}{@render body(f)}{/if}
					</details>
				{/each}
			</section>
		{/if}

		{#if watches.may_read || watches.followed_by}
			<section class="card list" aria-labelledby="follow-h">
				<h2 id="follow-h">{t('watch.follow')}</h2>
				{#if watches.followed_by && watches.followed_by !== session.handle}<p>{t('watch.followedBy', { x: watches.followed_by })}</p>{/if}
				{#if watches.may_read}
					<label class="check"><input type="checkbox" checked={!!watches.followed_by} disabled={busy} onchange={follow} />{t('watch.monthly')}</label>
					{#if watches.followed_by && watches.followed_by !== session.handle}<div><button disabled={busy} onclick={() => send(() => api.followPages(id, true))}>{t('watch.takeOver')}</button></div>{/if}
					<p class="soft">{t('watch.monthlyHint')}</p>
				{/if}
			</section>
		{/if}
	{:else}<p class="card">{t('watch.none')}</p>{/if}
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
	h2 { margin: 28px 0 0; font-size: 1.35rem; }
	h3 { margin: 0; font-size: 1.2rem; line-height: 1.4; letter-spacing: 0; overflow-wrap: anywhere; }
	p { margin: 0; }
	.lead { display: grid; gap: 4px; max-width: 46rem; font-size: 1.1rem; }
	.again { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 18px; margin: 18px 0 0; }
	.again p { flex: 1 1 18rem; max-width: 40rem; color: var(--ink-3); }
	.card { display: grid; gap: 12px; margin: 16px 0 0; padding: clamp(16px, 2vw, 26px); border: none; border-radius: 14px; }
	.list { gap: 0; }
	.list h2 { margin: 0 0 8px; }
	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	.tag { display: inline-block; flex: none; padding: 3px 11px; border-radius: 7px; font-weight: 700; color: var(--ink); box-shadow: inset 0 0 0 1px var(--field); }
	.tag.ok { color: var(--claim-ink); background: var(--claim-0); box-shadow: none; }
	.tag.warn { color: var(--claim-ink); background: var(--claim-2); box-shadow: none; }
	.tag.bad { color: var(--attack); box-shadow: inset 0 0 0 2px var(--attack); }
	details { border-top: 1px solid var(--rule); }
	details[open] { padding-bottom: 18px; }
	summary { display: flex; align-items: baseline; gap: 14px; min-height: 44px; padding: 12px 0; cursor: pointer; }
	summary::before { content: '▸'; }
	details[open] > summary::before { content: '▾'; }
	.text { flex: 1; min-width: 0; overflow-wrap: anywhere; }
	.text small { display: block; font-size: 1rem; color: var(--ink-3); }
	.check { display: flex; align-items: center; gap: 12px; min-height: 44px; font-weight: 600; }
	.check input { width: 20px; height: 20px; margin: 0; flex: none; }
	.soft { color: var(--ink-3); }
	@media (max-width: 560px) {
		summary { flex-wrap: wrap; }
		.text { flex-basis: calc(100% - 2rem); }
		summary .tag { margin-left: 26px; }
	}
</style>
