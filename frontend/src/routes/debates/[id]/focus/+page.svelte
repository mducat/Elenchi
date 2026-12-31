<script lang="ts">
	// Focus mode: one card at a time — the most consequential thing you can do in this
	// debate right now — and, after each action, what it changed.
	import { closedBy } from '$lib/writing.svelte';
	import { fly, scale } from 'svelte/transition';
	import { page } from '$app/state';
	import { api, errorMessage, HttpError } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { day, i18n, t, quoted } from '$lib/i18n.svelte';
	import { argOf, buildDeck, changes, tone, type Card, type Claim } from '$lib/focus';
	import DoiLookup from '$lib/components/DoiLookup.svelte';
	import ReviewHistory from '$lib/components/ReviewHistory.svelte';
	import SayWhy from '$lib/components/SayWhy.svelte';
	import type { CriticalQuestion, CrucialQuestion, Debate, Graph, SourceFound, Standing, TrustIndicator as Trust } from '$lib/types';

	const id = $derived((page.params as Record<string, string>).id);

	let debate = $state<Debate | null>(null);
	let graph = $state<Graph | null>(null);
	let standing = $state<Standing | null>(null);
	let crucial = $state<CrucialQuestion[]>([]);
	let questions = $state<CriticalQuestion[]>([]);
	let error = $state('');
	let done = $state(new Set<string>());
	let recent = $state<Card['kind'][]>([]);
	let touched = $state(new Set<string>());
	let busy = $state(false);
	let changed = $state(new Set<string>());

	// Where an action left its mark: the discussion and/or the map.
	type Link = { href: string; label: string };
	type Impact = { tone: 'good' | 'neutral'; title: string; lines: string[]; claims: { label: string; to: string; main: boolean }[];
		trust?: [Trust | null, Trust | null]; links: Link[] };
	let impact = $state<Impact | null>(null);
	// What this session did, for the recap at the end.
	let log = $state<{ kind: Card['kind']; text: string; links: Link[] }[]>([]);

	async function load() {
		const [d, g, s, c, q] = await Promise.all([api.getDebate(id), api.graph(id), api.standing(id), api.crucialQuestions(id), api.criticalQuestions(id)]);
		[debate, graph, standing, crucial, questions] = [d, g, s, c, q];
	}

	// The deck is dealt once and worked through; it is not reshuffled after each action
	// (that made the count jump). Cards that stop making sense meanwhile — a question
	// someone else answered — drop out; new work is offered at the end.
	let queue = $state<Card[] | null>(null);
	const eligible = () => graph && standing ? buildDeck({ graph, standing, crucial, questions, me: session.user?.id,
		canReview: session.user?.capabilities?.review ?? !!session.handle, done, recent, touched }, 12) : [];
	let dealt = $state(0);
	function deal() {
		queue = eligible();
		dealt = queue.length;
	}
	$effect(() => {
		void id;
		load().then(deal).catch((e) => (error = errorMessage(e)));
	});
	function prune() {
		if (!queue || !graph || !standing) return;
		const still = new Set(buildDeck({ graph, standing, crucial, questions, me: session.user?.id,
			canReview: session.user?.capabilities?.review ?? !!session.handle, done }, 10_000).map((c) => c.key));
		queue = queue.filter((c) => still.has(c.key));
	}
	const card = $derived<Card | undefined>(queue?.[0]);
	const count = $derived(log.length);
	const more = $derived(queue && !queue.length && !impact ? eligible().length : 0);
	const labelOf = $derived(new Map(graph?.nodes.map((n) => [n.id, n.label]) ?? []));
	const mains = $derived((standing?.main_claims ?? []).map((m) => ({ id: m, label: labelOf.get(m) ?? '…', tone: tone(standing?.statuses[m]) })));

	const short = (s: string, n = 110) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);

	// Form state for the current card.
	let answer = $state('');
	let srcTitle = $state('');
	let srcUrl = $state('');
	let srcFound = $state<SourceFound | null>(null); // what its DOI says it is
	let srcType = $state<'study' | 'official' | 'article'>('study');
	let srcRole = $state<'SUPPORTS' | 'CONTESTS'>('SUPPORTS');
	let trustBefore = $state<Trust | null>(null);
	let refusing = $state(false); // until the reason is written
	let cardError = $state('');
	$effect(() => {
		const c = card;
		refusing = false;
		answer = srcTitle = srcUrl = cardError = '';
		srcRole = 'SUPPORTS';
		trustBefore = null;
		if (c?.kind === 'source') api.statement(c.claim.id).then((d) => card?.key === c.key && (trustBefore = d.trust ?? null)).catch(() => {});
	});

	function leave(c: Card) {
		done = new Set([...done, c.key]);
		recent = [...recent, c.kind].slice(-2);
		const a = argOf(c);
		if (a) touched = new Set([...touched, a]);
		queue = queue?.filter((x) => x.key !== c.key) ?? null;
	}
	function skip() {
		if (card) leave(card);
	}

	const onMap = (node: string): Link => ({ href: `/debates/${id}/graph?select=${node}`, label: t('focus.onMap') });

	async function act(work: () => Promise<Partial<Impact> & { text: string }>) {
		if (!card || !standing) return;
		const c = card, before = standing;
		busy = true;
		cardError = '';
		try {
			const extra = await work();
			await load();
			const diff = changes(before, standing!);
			changed = new Set(diff.map((d) => d.id));
			setTimeout(() => (changed = new Set()), 2600);
			leave(c);
			prune();
			const links = extra.links ?? [];
			log = [...log, { kind: c.kind, text: extra.text, links }];
			impact = {
				tone: diff.length ? 'good' : 'neutral', title: extra.title ?? t('focus.thanks'), lines: extra.lines ?? [], links,
				claims: diff.slice(0, 3).map((d) => ({ label: labelOf.get(d.id) ?? '…', to: d.to, main: d.main })), trust: extra.trust
			};
		} catch (e) {
			if (e instanceof HttpError && ['self_review', 'self_assessment', 'already_reviewed', 'second_reviewer', 'not_open', 'review_not_allowed'].includes(e.body?.code ?? '')) {
				leave(c);
				impact = { tone: 'neutral', title: t('focus.yours'), lines: [], claims: [], links: [] };
			} else {
				cardError = errorMessage(e);
				if (e instanceof HttpError && ['debate_concluded', 'models_only'].includes(e.body?.code ?? '')) await load();
			}
		} finally {
			busy = false;
		}
	}

	const SRC = { study: ['SCIENTIFIC_PUBLICATION', 2], official: ['STATISTICAL_AGENCY', 2], article: ['MEDIA', 4] } as const;
	// An answer is a post in the discussion, linked to the claim it states: it shows there
	// ("answers a critical question") and on the map.
	const doAnswer = (c: Extract<Card, { kind: 'question' }>) => act(async () => {
		const text = answer.trim(), language = debate?.language ?? i18n.locale;
		const post = await api.contribute(id, text, language, false);
		const q = await api.answerQuestion(c.questionId, { mode: 'ANSWER', answer: { text, kind: 'FACT', language,
			occurrence: { contribution_id: post.contribution_id, start: 0, end: [...text].length } } });
		const links: Link[] = [{ href: `/debates/${id}?tab=discussion#c-${post.contribution_id}`, label: t('focus.inDiscussion') }];
		if (q.answer_statement_id) links.push(onMap(q.answer_statement_id));
		return { text: t('focus.log.question', { q: c.prompt }), title: t('focus.covered'), links,
			lines: [c.stakes ? t('focus.restedOn', { n: c.stakes }) : '', t('focus.othersJudge')].filter(Boolean) };
	});
	/** `refusal`: why, when it is one. */
	const doReview = (c: Extract<Card, { kind: 'argument' | 'objection' }>, refusal?: string) => act(async () => {
		const ok = !refusal;
		if (c.kind === 'argument') await api.reviewInference(c.arg.id, ok ? 'VALIDATE' : 'REJECT', refusal);
		else await api.reviewConflict(c.conflictId, ok ? 'VALIDATE' : 'REJECT', refusal);
		const what = c.kind === 'argument' ? c.arg.conclusion : c.from;
		return { text: t(`focus.log.${c.kind}${ok ? 'In' : 'Out'}`, { c: short(what.label, 70) }), links: [onMap(c.kind === 'argument' ? c.arg.id : c.from.id)],
			title: ok ? t(c.kind === 'argument' ? 'focus.argIn' : 'focus.objIn') : t(c.kind === 'argument' ? 'focus.argOut' : 'focus.objOut') };
	});
	const doSource = (c: Extract<Card, { kind: 'source' }>) => act(async () => {
		const [type, level] = SRC[srcType];
		await api.attachSource(c.claim.id, { source: { ...srcFound?.source, source_type: type, title: srcTitle.trim(), uri: srcUrl.trim() || undefined, hierarchy_level: level }, role: srcRole });
		const after = (await api.statement(c.claim.id)).trust ?? null;
		return { text: t('focus.log.source', { s: srcTitle.trim(), c: short(c.claim.label, 70) }), title: t('focus.sourced'), trust: [trustBefore, after],
			links: [{ href: `/statements/${c.claim.id}`, label: t('focus.onClaim') }, onMap(c.claim.id)] };
	});
	const doJudge = (c: Extract<Card, { kind: 'judge' }>, v: 'SETTLES' | 'PARTLY' | 'DOES_NOT_SETTLE') => act(async () => {
		await api.assessAnswer(c.questionId, v);
		return { text: t('focus.log.judge', { a: short(c.answer.label, 70) }), title: t('focus.judged'), links: [onMap(c.answer.id)] };
	});

	function onkey(e: KeyboardEvent) {
		if (impact && (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowRight')) { e.preventDefault(); impact = null; }
		else if (!impact && e.key === 'ArrowRight' && !(e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement)) skip();
	}
</script>

<svelte:window onkeydown={onkey} />

{#snippet claimChip(c: Claim, strong = false)}
	<span class="claim" class:strong>{short(c.label)}</span>
{/snippet}
{#snippet argument(a: { premises: Claim[]; conclusion: Claim }, weak = false)}
	<div class="arg" class:weak>
		{#each a.premises as p (p.id)}{@render claimChip(p)}{/each}
		<span class="arrow" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M12 4v15m-6-6 6 6 6-6" /></svg></span>
		{@render claimChip(a.conclusion, true)}
	</div>
{/snippet}

{#snippet verdict(c: Extract<Card, { kind: 'argument' | 'objection' }>, yes: string, no: string)}
	<ReviewHistory reviews={c.reviews} />
	{#if refusing}
		<SayWhy label={t('refuse.why')} hint={t('refuse.hint')} submit={t('refuse.submit')} onsay={(reason) => doReview(c, reason)} onclose={() => (refusing = false)} />
	{:else}
		<div class="actions big">
			<button class="yes" disabled={busy} onclick={() => doReview(c)}>{yes}</button>
			<button class="no" disabled={busy} onclick={() => (refusing = true)}>{no}</button>
			<button class="ghost" onclick={skip}>{t('focus.unsure')}</button>
		</div>
	{/if}
{/snippet}

<div class="focus">
	<header class="top">
		<a class="close" href={`/debates/${id}`} aria-label={t('focus.exit')}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
		</a>
		<p class="q">{debate?.question ?? ''}</p>
		{#if count}<span class="score">{t('focus.done', { n: count })}</span>{/if}
	</header>

	{#if mains.length}
		<div class="stakes" aria-label={t(standing?.answers ? 'answers.title' : 'focus.mainClaims')}>
			<span class="lbl">{t(standing?.answers ? 'answers.title' : 'focus.mainClaims')}</span>
			<ul>
				{#each mains as m (m.id)}
					<li class={`tok t-${m.tone}`} class:pulse={changed.has(m.id)} title={`${m.label} — ${t(`focus.tone.${m.tone}`)}`}>
						<span class="shape" aria-hidden="true"></span><span class="visually-hidden">{m.label} — {t(`focus.tone.${m.tone}`)}</span>
					</li>
				{/each}
			</ul>
			<span class="tally">
				{#each (['stands', 'falls', 'open'] as const) as k}
					{@const n = mains.filter((m) => m.tone === k).length}
					{#if n}<span class={`t-${k}`}><span class="shape" aria-hidden="true"></span>{t(`focus.count.${k}`, { n })}</span>{/if}
				{/each}
			</span>
		</div>
	{/if}

	{#if error}
		<p class="error" role="alert">{error}</p>
	{:else if queue === null}
		<div class="card sk" aria-hidden="true"></div>
	{:else if debate?.archived_at}
		<section class="card end">
			<h2>{t('aside.since', { date: day(debate.archived_at) })}</h2>
			<p>{t('aside.closed')}</p>
			<div class="actions"><a class="btn primary" href={`/debates/${id}`}>{t('participants.read')}</a></div>
		</section>
	{:else if debate?.concluded_at}
		<section class="card end">
			<h2>{t('conclude.since', { date: day(debate.concluded_at) })}</h2>
			<p>{t('err.debate_concluded')}</p>
			<div class="actions"><a class="btn primary" href={`/debates/${id}/synthesis`}>{t('synthesis.open')}</a></div>
		</section>
	{:else if closedBy(debate)}
		<section class="card end">
			<h2>{t('participants.among')}</h2>
			<p>{t('participants.closed')}</p>
			<div class="actions"><a class="btn primary" href={`/debates/${id}`}>{t('participants.read')}</a></div>
		</section>
	{:else if impact}
		<section class={`impact i-${impact.tone}`} in:scale={{ start: 0.92, duration: 220 }} aria-live="polite">
			<div class="burst" aria-hidden="true">
				<svg viewBox="0 0 24 24"><path d="M4 12.5 9.5 18 20 6.5" /></svg>
			</div>
			<h2>{impact.title}</h2>
			{#each impact.claims as c}
				<p class={`moved t-${tone(c.to)}`}>
					<span class="shape" aria-hidden="true"></span>
					<span>{#if c.main}<b>{t(standing?.answers ? 'focus.possibleAnswer' : 'focus.mainClaim')}</b>{' '}{/if}{quoted(short(c.label, 90))} {t(`focus.now.${tone(c.to)}`)}</span>
				</p>
			{/each}
			{#if impact.trust}
				{@const [b, a] = impact.trust}
				<p class="trustmove">
					<span>{t(`trust.label.${b?.label ?? 'UNSOURCED'}`)}</span>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h15m-6-6 6 6-6 6" /></svg>
					<strong>{t(`trust.label.${a?.label ?? 'UNSOURCED'}`)}</strong>
				</p>
			{/if}
			{#each impact.lines as l}<p class="line">{l}</p>{/each}
			{#if impact.links.length}
				<p class="where">
					{#each impact.links as l}<a href={l.href}>{l.label} →</a>{/each}
				</p>
			{/if}
			<button class="primary next" onclick={() => (impact = null)}>{queue?.length ? t('focus.next') : t('focus.finish')}</button>
		</section>
	{:else if card}
		{#key card.key}
			<section class={`card k-${card.kind}`} in:fly={{ x: 40, duration: 220 }} aria-labelledby="card-h">
				<p class="tag">
					<span class="ico" aria-hidden="true">
						{#if card.kind === 'question'}<svg viewBox="0 0 24 24"><path d="M9.2 9a3 3 0 1 1 4.3 2.7c-.9.5-1.5 1.2-1.5 2.3M12 17.5v.5" /></svg>
						{:else if card.kind === 'source'}<svg viewBox="0 0 24 24"><path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1" /></svg>
						{:else if card.kind === 'judge'}<svg viewBox="0 0 24 24"><path d="M12 4v16M5 8h14M5 8l-2.5 6a3 3 0 0 0 5 0zM19 8l-2.5 6a3 3 0 0 0 5 0z" /></svg>
						{:else}<svg viewBox="0 0 24 24"><path d="M4 12.5 9.5 18 20 6.5" /></svg>{/if}
					</span>
					{t(`focus.kind.${card.kind}`)}
					{#if card.main}<span class="hot">{t('focus.key')}</span>{/if}
				</p>

				{#if card.kind === 'question'}
					{@render argument(card.arg, true)}
					<h2 id="card-h" class="ask">{card.prompt}</h2>
					{#if card.stakes}<p class="stakesline">{t('focus.hangs', { n: card.stakes })}</p>{/if}
					<form onsubmit={(e) => { e.preventDefault(); doAnswer(card as Extract<Card, { kind: 'question' }>); }}>
						<textarea bind:value={answer} rows="2" maxlength="1000" placeholder={t('focus.answerPh')} aria-label={t('focus.answerPh')} disabled={!session.handle}></textarea>
						<div class="actions">
							<button class="primary" type="submit" disabled={busy || answer.trim().length < 3}>{t('focus.answer')}</button>
							<button type="button" class="ghost" onclick={skip}>{t('focus.skip')}</button>
						</div>
					</form>

				{:else if card.kind === 'argument'}
					<h2 id="card-h" class="ask">{t('focus.followQ')}</h2>
					{@render argument(card.arg)}
					{@render verdict(card, t('focus.follows'), t('focus.notFollows'))}

				{:else if card.kind === 'objection'}
					<h2 id="card-h" class="ask">{t('focus.fairQ')}</h2>
					<div class="versus">
						{@render claimChip(card.from, true)}
						<span class="vs">{t(card.onArgument ? 'focus.weakensLink' : 'focus.against')}</span>
						{#if card.onArgument}{@render argument(card.onArgument)}{:else}{@render claimChip(card.to)}{/if}
					</div>
					{#if card.reason}<p class="stakesline">{t('steps.why', { x: card.reason })}</p>{/if}
					{@render verdict(card, t('focus.fair'), t('focus.offTarget'))}

				{:else if card.kind === 'source'}
					<h2 id="card-h" class="ask">{quoted(short(card.claim.label, 160))}</h2>
					<p class="stakesline">{t('focus.noSource')} {t('focus.feeds')} {quoted(short(card.feeds.label, 80))}</p>
					{#if trustBefore && trustBefore.label !== 'UNSOURCED'}<p class="small muted">{t(`trust.label.${trustBefore.label}`)}</p>{/if}
					<form onsubmit={(e) => { e.preventDefault(); doSource(card as Extract<Card, { kind: 'source' }>); }}>
						<div class="seg" role="group" aria-label={t('focus.role')}>
							<button type="button" class:on={srcRole === 'SUPPORTS'} aria-pressed={srcRole === 'SUPPORTS'} onclick={() => (srcRole = 'SUPPORTS')}>{t('focus.confirms')}</button>
							<button type="button" class:on={srcRole === 'CONTESTS'} aria-pressed={srcRole === 'CONTESTS'} onclick={() => (srcRole = 'CONTESTS')}>{t('focus.contradicts')}</button>
						</div>
						<input bind:value={srcTitle} required minlength="3" maxlength="500" placeholder={t('focus.srcTitle')} aria-label={t('focus.srcTitle')} disabled={!session.handle} />
						<div class="row2">
							<input bind:value={srcUrl} inputmode="url" placeholder={t('source.uriPh')} aria-label={t('focus.srcLink')} disabled={!session.handle} />
							<select bind:value={srcType} aria-label={t('focus.srcType')}>
								<option value="study">{t('focus.type.study')}</option>
								<option value="official">{t('focus.type.official')}</option>
								<option value="article">{t('focus.type.article')}</option>
							</select>
						</div>
						<DoiLookup uri={srcUrl} bind:title={srcTitle} bind:found={srcFound} onfound={() => (srcType = 'study')} />
						<div class="actions">
							<button class="primary" type="submit" disabled={busy || srcTitle.trim().length < 3}>{t('focus.addSource')}</button>
							<button type="button" class="ghost" onclick={skip}>{t('focus.skip')}</button>
						</div>
					</form>

				{:else if card.kind === 'judge'}
					{@render argument(card.arg, true)}
					<p class="qsmall">{card.prompt}</p>
					<h2 id="card-h" class="ask answer">{quoted(short(card.answer.label, 200))}</h2>
					<p class="stakesline">{t('focus.settleQ')}</p>
					<div class="actions big">
						<button class="yes" disabled={busy} onclick={() => doJudge(card as Extract<Card, { kind: 'judge' }>, 'SETTLES')}>{t('focus.settles')}</button>
						<button class="mid" disabled={busy} onclick={() => doJudge(card as Extract<Card, { kind: 'judge' }>, 'PARTLY')}>{t('focus.partly')}</button>
						<button class="no" disabled={busy} onclick={() => doJudge(card as Extract<Card, { kind: 'judge' }>, 'DOES_NOT_SETTLE')}>{t('focus.notSettles')}</button>
					</div>
					<button class="ghost skipline" onclick={skip}>{t('focus.skip')}</button>
				{/if}

				{#if !session.handle}<p class="small muted">{t('debate.needIdentity')}</p>{/if}
				{#if cardError}<p class="error small" role="alert">{cardError}</p>{/if}
			</section>
		{/key}
		<div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax={dealt} aria-valuenow={dealt - (queue?.length ?? 0)} aria-label={t('focus.left', { n: queue?.length ?? 0 })}>
			<span style:width={`${dealt ? (100 * (dealt - (queue?.length ?? 0))) / dealt : 0}%`}></span>
		</div>
		<p class="left small muted">{t('focus.left', { n: queue?.length ?? 0 })} · <kbd>→</kbd> {t('focus.skip').toLowerCase()}</p>
	{:else}
		<section class="card end" in:scale={{ start: 0.95, duration: 200 }}>
			<h2>{count ? t('focus.allDone', { n: count }) : t('focus.nothing')}</h2>
			{#if log.length}
				<ul class="recap">
					{#each log as l, i (i)}
						<li>
							<span class={`dot k-${l.kind}`} aria-hidden="true"></span>
							<span class="what">{l.text}</span>
							{#each l.links as k}<a href={k.href}>{k.label}</a>{/each}
						</li>
					{/each}
				</ul>
			{/if}
			<div class="actions">
				{#if more}<button class="primary" onclick={deal}>{t('focus.more', { n: more })}</button>{/if}
				<a class={more ? 'btn' : 'btn primary'} href={`/debates/${id}/graph`}>{t('focus.seeMap')}</a>
				<a class="btn" href={`/debates/${id}?tab=discussion`}>{t('focus.backDebate')}</a>
			</div>
		</section>
	{/if}
</div>

<style>
	.focus { max-width: 36rem; min-width: 0; margin: 0 auto; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; }
	.top { display: flex; align-items: center; gap: .8rem; }
	.close { display: grid; place-items: center; width: 2.2rem; height: 2.2rem; border-radius: 50%; color: var(--ink-3); flex: none; }
	.close:hover { background: color-mix(in srgb, var(--ink) 7%, transparent); }
	.close svg, .arrow svg, .ico svg, .burst svg, .trustmove svg { width: 1.2rem; height: 1.2rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
	.q { flex: 1; min-width: 0; margin: 0; font-size: .85rem; color: var(--ink-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.score { flex: none; padding: .35rem .8rem; border-radius: 999px; background: var(--accent); color: var(--accent-ink); font-size: .85rem; font-weight: 700; }

	.stakes { display: flex; flex-wrap: wrap; align-items: center; gap: .35rem .7rem; font-size: .8rem; color: var(--ink-3); }
	.stakes .lbl { font-weight: 700; letter-spacing: .05em; text-transform: uppercase; font-size: .7rem; }
	.stakes ul { list-style: none; margin: 0; padding: 0; display: flex; gap: .35rem; }
	.tok { display: grid; place-items: center; width: 1.6rem; height: 1.6rem; border-radius: 50%; background: var(--surface); border: 1px solid var(--rule); cursor: help; }
	.tally { display: inline-flex; flex-wrap: wrap; gap: .2rem .7rem; margin-left: auto; }
	.tally > span { display: inline-flex; align-items: center; gap: .3rem; }
	.tally .shape { width: .6rem; height: .6rem; }
	.shape { width: .8rem; height: .8rem; flex: none; background: var(--c); }
	.t-stands { --c: var(--ok); }
	.t-stands .shape { border-radius: 50%; }
	.t-falls { --c: var(--attack); }
	.t-falls .shape { transform: rotate(45deg) scale(.85); }
	.t-open { --c: var(--warn); }
	.t-open .shape { border-radius: 50%; background: none; border: 2.5px solid var(--c); }
	.pulse { animation: pulse 1.2s ease 2; border-color: var(--c); }
	@keyframes pulse { 50% { box-shadow: 0 0 0 6px color-mix(in srgb, var(--c) 25%, transparent); } }

	.card { position: relative; background: var(--surface); border: 1px solid var(--rule); border-radius: 18px; padding: 1.3rem 1.3rem 1.1rem;
		box-shadow: 0 10px 30px -18px rgb(0 0 0 / .35); display: grid; gap: .9rem; }
	.card.sk { height: 22rem; background: linear-gradient(90deg, var(--surface), color-mix(in srgb, var(--rule) 50%, var(--surface)), var(--surface)); background-size: 200% 100%; animation: sh 1.2s infinite; }
	@keyframes sh { to { background-position: -200% 0; } }
	.tag { margin: 0; display: flex; align-items: center; gap: .45rem; font-size: .75rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--kc, var(--ink-3)); }
	.k-question { --kc: var(--warn); }
	.k-source { --kc: var(--accent); }
	.k-objection { --kc: var(--attack); }
	.k-argument, .k-judge { --kc: var(--ok); }
	.ico { display: grid; place-items: center; width: 1.8rem; height: 1.8rem; border-radius: 50%; background: color-mix(in srgb, var(--kc) 12%, transparent); }
	.hot { margin-left: auto; padding: .1rem .5rem; border-radius: 999px; background: color-mix(in srgb, var(--kc) 14%, transparent); letter-spacing: .03em; }

	.arg { display: grid; justify-items: start; gap: .25rem; padding: .7rem .8rem; border-radius: 12px; background: color-mix(in srgb, var(--ink) 4%, transparent); }
	.arg.weak .arrow { color: var(--warn); }
	.arg.weak .arrow svg { stroke-dasharray: 3 3; }
	.claim { font-size: .88rem; color: var(--ink-2); line-height: 1.35; }
	.claim.strong { color: var(--ink); font-weight: 600; }
	.arrow { color: var(--ink-3); padding-left: .2rem; }
	.ask { margin: 0; font-size: 1.35rem; line-height: 1.3; font-weight: 600; }
	.ask.answer { font-size: 1.2rem; }
	.qsmall { margin: 0; font-size: .9rem; color: var(--ink-3); }
	.stakesline { margin: -.4rem 0 0; font-size: .85rem; color: var(--ink-3); }
	.versus { display: grid; gap: .45rem; }
	.vs { font-size: .75rem; font-weight: 700; text-transform: uppercase; letter-spacing: .06em; color: var(--attack); }

	form { display: grid; gap: .6rem; }
	textarea { resize: vertical; font-size: 1rem; }
	.row2 { display: grid; grid-template-columns: 1fr auto; gap: .5rem; }
	.seg { display: inline-flex; justify-self: start; padding: 3px; border-radius: 999px; background: color-mix(in srgb, var(--ink) 6%, transparent); }
	.seg button { border: none; background: none; border-radius: 999px; padding: .3rem .9rem; font-size: .85rem; font-weight: 600; color: var(--ink-3); }
	.seg button.on { background: var(--surface); color: var(--ink); box-shadow: 0 1px 2px rgb(0 0 0 / .12); }
	.actions { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
	.actions.big button { flex: 1 1 8rem; padding: .75rem 1rem; font-size: 1rem; font-weight: 600; border-radius: 12px; }
	.yes { background: color-mix(in srgb, var(--ok) 12%, var(--surface)); border-color: color-mix(in srgb, var(--ok) 45%, transparent); color: var(--ok); }
	.no { background: color-mix(in srgb, var(--attack) 10%, var(--surface)); border-color: color-mix(in srgb, var(--attack) 40%, transparent); color: var(--attack); }
	.mid { background: color-mix(in srgb, var(--warn) 10%, var(--surface)); border-color: color-mix(in srgb, var(--warn) 40%, transparent); color: var(--warn); }
	.ghost { border-color: transparent; background: none; color: var(--ink-3); }
	.actions.big .ghost { flex: 0 1 auto; font-weight: 500; }
	.skipline { justify-self: start; padding-left: 0; }
	.left { margin: -.4rem 0 0; text-align: center; }
	.progress { height: 4px; border-radius: 999px; background: var(--rule); overflow: hidden; }
	.progress span { display: block; height: 100%; background: var(--accent); transition: width .3s ease; }
	.where { margin: .2rem 0 0; display: flex; flex-wrap: wrap; justify-content: center; gap: .4rem 1.2rem; font-size: .9rem; font-weight: 600; }
	.where a { text-decoration: none; }
	.where a:hover { text-decoration: underline; }
	.recap { list-style: none; margin: .2rem 0 .4rem; padding: 0; width: 100%; max-width: 30rem; display: grid; gap: .45rem; text-align: left; }
	.recap li { display: flex; flex-wrap: wrap; align-items: baseline; gap: .3rem .6rem; font-size: .9rem; padding-bottom: .45rem; border-bottom: 1px solid var(--rule); }
	.recap .what { flex: 1 1 calc(100% - 1.5rem); min-width: 0; color: var(--ink-2); }
	.recap a:first-of-type { margin-left: .9rem; }
	.recap a { font-size: .82rem; font-weight: 600; text-decoration: none; }
	.recap .dot { width: .55rem; height: .55rem; border-radius: 50%; flex: none; background: var(--kc, var(--ink-3)); transform: translateY(-.05rem); }
	kbd { font-size: .7rem; padding: 0 .3rem; border: 1px solid var(--rule); border-radius: 4px; }

	.impact { text-align: center; display: grid; justify-items: center; gap: .6rem; padding: 2rem 1.3rem 1.5rem; border-radius: 18px; background: var(--surface); border: 1px solid var(--rule); }
	.burst { display: grid; place-items: center; width: 3.6rem; height: 3.6rem; border-radius: 50%; color: var(--accent-ink); background: var(--accent); }
	.burst { animation: pop .45s ease; }
	.i-good .burst { background: var(--ok); }
	.burst svg { width: 1.8rem; height: 1.8rem; stroke-width: 2.6; }
	@keyframes pop { 0% { transform: scale(.6); } 70% { transform: scale(1.12); } }
	.impact h2 { margin: 0; font-size: 1.4rem; }
	.moved { margin: 0; display: flex; gap: .55rem; align-items: flex-start; text-align: left; max-width: 30rem; font-size: .95rem; }
	.moved .shape { margin-top: .3rem; align-self: flex-start; }
	.trustmove { margin: 0; display: flex; gap: .5rem; align-items: center; font-size: .95rem; }
	.line { margin: 0; color: var(--ink-3); font-size: .9rem; }
	.next { margin-top: .6rem; padding: .7rem 2.2rem; border-radius: 999px; font-size: 1rem; }
	.end { text-align: center; justify-items: center; padding: 2.5rem 1.3rem; }
	.end h2 { margin: 0; }
	@media (max-width: 520px) { .row2 { grid-template-columns: 1fr; } .ask { font-size: 1.2rem; } }
	@media (prefers-reduced-motion: reduce) { .pulse, .burst, .card.sk { animation: none; } }
</style>
