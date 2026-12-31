<script lang="ts">
	// Where the reader stands in a debate. They say whether they agree with the points that decide it,
	// one at a time, then see which answers follow from what they said. The server picks the
	// questions and works out the result; what they answer is theirs, and nobody else reads it.
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t, quoted } from '$lib/i18n.svelte';
	import { loginHref, session } from '$lib/session.svelte';
	import type { Debate, OwnAnswer, OwnChoices, OwnFate, OwnMove, OwnView } from '$lib/types';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const ROUND = 10; // questions before the result is shown; whoever wants more goes on

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let view = $state<OwnView | null>(null);
	let stage = $state<'start' | 'ask' | 'result'>('start');
	let lean = $state('');
	let limit = $state(ROUND);
	let before = $state<{ choices: OwnChoices; stage: typeof stage }[]>([]); // to go back
	let error = $state('');
	let redo = $state<OwnMove | null>(null); // an objection whose effect they say again
	const weighed = $derived(redo ?? view?.weigh);
	let saving = $state(false);
	let turn = 0;

	$effect(() => {
		void i18n.locale; // what moderation masks is said in the language
		const who = session.handle;
		const mine = ++turn;
		error = '';
		[debate, view, stage, lean, limit, before, saving, redo] = [null, null, 'start', '', ROUND, [], false, null];
		Promise.all([api.getDebate(id), who ? api.ownView(id) : null]).then(
			([d, v]) => {
				if (mine !== turn) return;
				[debate, view, lean] = [d, v, v?.choices.lean ?? ''];
				if (v?.choices.claims.length) stage = 'result';
				limit = Math.max(ROUND, v?.choices.claims.length ?? 0);
			},
			(e) => { if (mine === turn) error = errorMessage(e); });
	});

	const claims = $derived(new Map(view?.claims.map((c) => [c.id, c])));
	/** In plain words when an agent wrote some: this is what the reader answers to. */
	const text = (claim: string) => claims.get(claim)?.plain ?? claims.get(claim)?.text ?? '';
	const originals = (ids: string[]) => ids.flatMap((x) => (claims.get(x)?.plain ? [claims.get(x)!.text] : []));
	const answers = $derived(new Map(view?.answers.map((a) => [a.statement_id, a])));
	const said = $derived(new Map(view?.choices.claims.map((c) => [c.id, c.agrees])));
	const count = $derived(view?.choices.claims.length ?? 0);
	const checksOf = (ids: string[]) => view?.checks.filter((c) => ids.includes(c.claim.id)) ?? [];

	/** Shows a stage from its top, for the eyes and for a screen reader. */
	async function show(next: typeof stage) {
		stage = next;
		await tick();
		scrollTo(0, 0);
		document.querySelector<HTMLElement>('[data-top]')?.focus({ preventScroll: true });
	}
	/** Whether there is something to ask in this round. */
	const asking = (v: OwnView) => !!v.weigh || (!!v.next && v.choices.claims.length < limit);

	async function save(change: (c: OwnChoices) => void, back = true): Promise<boolean> {
		if (!view || saving) return false;
		const was = $state.snapshot(view.choices) as OwnChoices;
		const next = structuredClone(was);
		change(next);
		const mine = turn;
		saving = true;
		error = '';
		try {
			const found = await api.setOwnView(id, next);
			if (mine !== turn) return false;
			if (back) before.push({ choices: was, stage });
			view = found;
			return true;
		} catch (e) {
			if (mine === turn) error = errorMessage(e);
			return false;
		} finally {
			if (mine === turn) saving = false;
		}
	}
	/** Saves an answer to a question, then asks the next one. */
	async function reply(change: (c: OwnChoices) => void) {
		if (!(await save(change))) return;
		redo = null;
		await show(asking(view!) ? 'ask' : 'result');
	}
	const agree = (claim: string, agrees?: boolean) => (c: OwnChoices) => {
		c.claims.push({ id: claim, ...(agrees !== undefined && { agrees }) });
	};
	const weigh = (m: OwnMove, effect: 'FELLS' | 'LIMITS' | 'UNSURE') => (c: OwnChoices) => {
		c.objections = [...c.objections.filter((o) => o.id !== m.id), { id: m.id, effect }];
	};
	const begin = () => reply((c) => { if (lean) c.lean = lean; else delete c.lean; });
	async function goBack() {
		if (redo) {
			redo = null;
			return show('result');
		}
		const last = before.pop();
		if (!last) return show(count ? 'result' : 'start');
		if (last.stage === 'start') return show('start');
		if (await save((c) => Object.assign(c, last.choices), false)) await show('ask');
		else before.push(last);
	}
	async function goOn() {
		if (!view?.weigh) limit = count + ROUND;
		before = [];
		await show('ask');
	}

	// ---- The result, where every answer can be changed.
	const moves = $derived([...(view?.answers.flatMap((a) => a.objections) ?? []), ...(view?.replies ?? [])]);
	/** Another answer about a claim: what it did, as an objection, is to be said again. */
	const change = (claim: string, agrees?: boolean) => save((c) => {
		const own = c.claims.find((x) => x.id === claim)!;
		if (own.agrees === agrees) return;
		if (agrees === undefined) delete own.agrees;
		else own.agrees = agrees;
		c.objections = c.objections.filter((o) => !moves.some((m) => m.id === o.id && m.claims.includes(claim)));
	}, false);
	async function weighAgain(m: OwnMove) {
		redo = m;
		before = [];
		await show('ask');
	}
	const decide = (first: string, second: string, together: boolean) => save((c) => {
		c.pairs = [...c.pairs.filter((p) => !(samePair(p, first, second))), { first, second, together }];
	}, false);
	const samePair = (p: { first: string; second: string }, a: string, b: string) => [p.first, p.second].includes(a) && [p.first, p.second].includes(b);
	async function erase() {
		saving = true;
		error = '';
		try {
			await api.eraseOwnView(id);
			view = await api.ownView(id);
			[before, lean, limit] = [[], '', ROUND];
			await show('start');
		} catch (e) {
			error = errorMessage(e);
		} finally {
			saving = false;
		}
	}

	const RANK: OwnFate[] = ['FOLLOWS', 'FOLLOWS_WITH_LIMITS', 'DOUBTFUL', 'OPEN', 'UNSUPPORTED', 'SET_ASIDE'];
	const good = (f?: OwnFate) => f === 'FOLLOWS' || f === 'FOLLOWS_WITH_LIMITS' || f === 'DOUBTFUL';
	const ranked = $derived([...(view?.answers ?? [])].sort((a, b) => RANK.indexOf(a.fate) - RANK.indexOf(b.fate)));
	const led = $derived(ranked.filter((a) => good(a.fate)));
	const leaned = $derived(answers.get(view?.choices.lean ?? ''));
	const clashes = $derived((view?.exclusive ?? []).filter((r) => good(answers.get(r.first)?.fate) && good(answers.get(r.second)?.fate)).map((r) => ({
		...r, together: view!.choices.pairs.find((p) => samePair(p, r.first, r.second))?.together
	})));
	const limits = $derived([...led.flatMap((a) => a.objections), ...(view?.replies.filter((m) => said.get(m.to)) ?? [])].filter((m) => m.effect === 'LIMITS'));
	const hinges = $derived.by(() => {
		const by = new Map<string, OwnView['hinges']>();
		for (const h of view?.hinges ?? []) by.set(h.claim, [...(by.get(h.claim) ?? []), h]);
		return [...by];
	});
	const becomes = (f: OwnFate) => t(f === 'DOUBTFUL' ? 'own.becomesDoubtful' : good(f) ? 'own.becomesGood' : f === 'OPEN' ? 'own.becomesOpen' : 'own.becomesBad');
	const reason = (m: OwnMove) => t(m.state === 'AGREED' ? 'own.reasonAgreed' : m.state === 'REFUSED' ? 'own.reasonRefused' : 'own.reasonOpen');
	const objection = (m: OwnMove) => t(m.state === 'REFUSED' ? 'own.objectionRefused' : m.state === 'OPEN' ? 'own.objectionOpen'
		: m.effect === 'FELLS' ? 'own.objectionFells' : m.effect === 'LIMITS' ? 'own.objectionLimits' : 'own.objectionUnsure');
	const point = (claim: string) => `/debates/${id}?tab=arguments&point=${claim}`;
	const CHOICES = [[true, 'own.agree'], [false, 'own.disagree'], [undefined, 'own.unsure']] as const;
	const WEIGHTS = [['LIMITS', 'own.limits'], ['FELLS', 'own.fells'], ['UNSURE', 'own.unsure']] as const;
</script>

<svelte:head><title>{t('own.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#snippet found(ids: string[])}
	{#each checksOf(ids) as c (c.id)}
		<details>
			<summary>{t('own.checked')}</summary>
			<p>{c.finding}{#if c.url}{' '}<a href={c.url} target="_blank" rel="noopener noreferrer nofollow">{c.source || new URL(c.url).hostname}</a>{/if}</p>
		</details>
	{/each}
{/snippet}
{#snippet original(ids: string[])}
	{@const texts = originals(ids)}
	{#if texts.length}
		<details><summary>{t('own.original', { n: texts.length })}</summary>{#each texts as x (x)}<p>{x}</p>{/each}</details>
	{/if}
{/snippet}
{#snippet why(a: OwnAnswer)}
	<ul class="lines">
		{#each a.reasons as m (m.id)}<li><strong>{reason(m)}</strong> {m.claims.map(text).join(' ')}</li>{/each}
		{#each a.objections as m (m.id)}
			<li><strong>{objection(m)}</strong> {m.claims.map(text).join(' ')}
				{#if m.effect}<button class="link" disabled={saving} onclick={() => weighAgain(m)}>{t('own.weighAgain')}</button>{/if}</li>
		{/each}
		{#if !a.reasons.length}<li>{t('own.noReason')}</li>{/if}
	</ul>
{/snippet}
{#snippet progress(n: number)}
	<p class="count">{t('own.count', { n, max: limit })}</p>
	<div class="bar" aria-hidden="true">{#each { length: ROUND }, i}<i class:on={i < ROUND - (limit - n)}></i>{/each}</div>
{/snippet}
{#snippet foot()}
	<div class="foot">
		<button class="link" disabled={saving} onclick={goBack}>{t(!redo && before.at(-1)?.stage === 'ask' ? 'own.previous' : 'own.back')}</button>
		{#if count > 1}<button class="link" disabled={saving} onclick={() => { redo = null; show('result'); }}>{t('own.seeResult')}</button>{/if}
	</div>
{/snippet}

{#if debate && (view || !session.handle)}
	<div class="page">
		<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
		{#if view && stage !== 'start'}<p class="asked">{debate.question}</p>{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}

		{#if !view || stage === 'start'}
			<h1 data-top tabindex="-1">{t('own.title')}</h1>
			<p class="question">{debate.question}</p>
			<p>{t('own.intro', { n: ROUND })}</p>
			{#if !view}
				<div class="card">
					<p>{t('own.signIn')}</p>
					{#if session.mode === 'oidc'}<a class="btn primary" href={loginHref()} data-sveltekit-reload>{t('layout.signIn')}</a>{/if}
				</div>
			{:else if !view.next && !count}
				<p class="card">{t('own.nothing')}</p>
			{:else}
				<fieldset>
					<legend>{t('own.lean')}</legend>
					{#each view.answers as a (a.statement_id)}
						<label class="option"><input type="radio" name="lean" value={a.statement_id} bind:group={lean} /><span>{text(a.statement_id)}</span></label>
					{/each}
					<label class="option"><input type="radio" name="lean" value="" bind:group={lean} /><span>{t('own.leanUnsure')}</span></label>
				</fieldset>
				<button class="primary go" disabled={saving} onclick={begin}>{t('own.begin')}</button>
				<p class="note">{t('own.private')}</p>
			{/if}

		{:else if stage === 'ask' && weighed}
			{@const m = weighed}
			{@const answer = answers.has(m.to)}
			{@render progress(count)}
			<h1 class="ask" data-top tabindex="-1">{t('own.weigh')}</h1>
			<div class="pair two">
				<div><strong>{t('own.weighAgreed')}</strong>{#each m.claims as c (c)}<p>{text(c)}</p>{/each}</div>
				<div class="target"><strong>{t(answer ? 'own.weighAnswer' : m.reasoning ? 'own.weighReasoning' : 'own.weighClaim')}</strong><p>{text(m.to)}</p></div>
			</div>
			<p>{t('own.weighBoth')}</p>
			<div class="three">
				{#each WEIGHTS as [effect, label] (effect)}
					<button disabled={saving} onclick={() => reply(weigh(m, effect))}>{t(effect === 'FELLS' && !answer ? 'own.fellsClaim' : label)}</button>
				{/each}
			</div>
			{@render original([...m.claims, m.to])}
			{@render foot()}

		{:else if stage === 'ask' && view.next}
			{@const q = view.next}
			{@render progress(count + 1)}
			{#if q.reply_to}
				<p class="to"><strong>{t('own.replyTo')}</strong> {text(q.reply_to)}</p>
			{/if}
			<h1 class="ask" id="ask" data-top tabindex="-1">{t(q.reply_to ? 'own.askReply' : 'own.ask')}</h1>
			<p class="point">{text(q.claim)}</p>
			<div class="three" role="group" aria-labelledby="ask">
				{#each CHOICES as [agrees, label] (label)}<button disabled={saving} onclick={() => reply(agree(q.claim, agrees))}>{t(label)}</button>{/each}
			</div>
			{@render original([q.claim])}
			{@render found([q.claim])}
			{@render foot()}
			<p class="note">{t('own.campLater')}</p>

		{:else}
			{#if led.length === 1}<p class="leads">{t('own.leadsTo')}</p>{/if}
			<h1 data-top tabindex="-1">{led.length === 1 ? text(led[0].statement_id) : t(led.length ? 'own.several' : 'own.none', { n: led.length })}</h1>
			<p>{#if leaned}{good(leaned.fate) ? t(led.length > 1 ? 'own.leanAmong' : 'own.leanSame') : t('own.leanOther', { x: text(leaned.statement_id) })}{' '}{/if}{t('own.caution')}</p>
			{#if view.asked_again.length}
				<div class="card"><p>{t('own.reworded', { n: view.asked_again.length })}</p><ul class="lines">{#each view.asked_again as c (c.id)}<li>{c.text}</li>{/each}</ul></div>
			{/if}
			{#if view.weigh || view.next}<button class="primary go" disabled={saving} onclick={goOn}>{t('own.more')}</button>{/if}

			<h2>{t('own.answers')}</h2>
			{#each ranked as a (a.statement_id)}
				<section class="card answer">
					<span class="tag {a.fate}">{t(`own.fate.${a.fate}`)}</span>
					<h3>{text(a.statement_id)}</h3>
					<details><summary>{t('own.why')}</summary>{@render why(a)}{@render original([a.statement_id])}</details>
				</section>
			{/each}

			{#if clashes.length || leaned?.fate === 'UNSUPPORTED'}
				<h2>{t('own.toSettle')}</h2>
				{#each clashes as c (c.first + c.second)}
					<div class="card">
						<p>{t(c.together === undefined ? 'own.clash' : c.together ? 'own.together' : 'own.apart')}</p>
						<div class="pair"><div class="target">{text(c.first)}</div><div class="target">{text(c.second)}</div></div>
						<p class="note">{t('own.moderator')} {c.reason}</p>
						<div class="row">
							<button aria-pressed={c.together === true} disabled={saving} onclick={() => decide(c.first, c.second, true)}>{t('own.both')}</button>
							<button aria-pressed={c.together === false} disabled={saving} onclick={() => decide(c.first, c.second, false)}>{t('own.choose')}</button>
						</div>
					</div>
				{/each}
				{#if leaned?.fate === 'UNSUPPORTED'}<p class="card">{t('own.leanUnsupported', { x: text(leaned.statement_id) })}</p>{/if}
			{/if}

			{#if limits.length}
				<h2>{t('own.limitsTitle')}</h2>
				<ul class="card lines">
					{#each limits as m (m.id)}
						<li>{m.claims.map(text).join(' ')}<small>{t('own.about')} {text(m.to)}</small>
							<button class="link" disabled={saving} onclick={() => weighAgain(m)}>{t('own.weighAgain')}</button></li>
					{/each}
				</ul>
			{/if}

			<h2>{t('own.hinges')}</h2>
			{#if hinges.length}
				<div class="card">
					<p>{t('own.hingesIntro')}</p>
					<ul class="lines">
						{#each hinges as [claim, effects] (claim)}
							<li>{text(claim)}{#each effects as h (h.answer)}<small>{quoted(text(h.answer))} {becomes(h.fate)}</small>{/each}</li>
						{/each}
					</ul>
				</div>
			{:else}<p>{t('own.noHinge')}</p>{/if}

			<h2>{t('own.yours')}</h2>
			<ul class="card lines">
				{#each view.choices.claims.filter((c) => claims.has(c.id)) as c (c.id)}
					{@const claim = claims.get(c.id)!}
					<li class="mine">
						<div>
							<a href={point(c.id)}>{text(c.id)}</a>
							{#if claim.llm || claim.author}<small>{t('own.by')} {claim.llm || claim.author}</small>{/if}
							{@render original([c.id])}
							{@render found([c.id])}
						</div>
						<div class="segments" role="group" aria-label={t('own.yourAnswer')}>
							{#each CHOICES as [agrees, label] (label)}<button aria-pressed={c.agrees === agrees} disabled={saving} onclick={() => change(c.id, agrees)}>{t(label)}</button>{/each}
						</div>
					</li>
				{/each}
			</ul>
			<button disabled={saving} onclick={erase}>{t('own.erase')}</button>
			<p class="note">{t('own.private')}</p>
			<details>
				<summary>{t('own.how')}</summary>
				<p>{t('own.how1')}</p><p>{t('own.how2')}</p><p>{t('own.how3')}</p>{#if view.claims.some((c) => c.plain)}<p>{t('own.how4')}</p>{/if}
			</details>
		{/if}
	</div>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else}
	<Skeleton variant="header" />
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.page { max-width: 820px; margin: 0 auto; }
	.crumb { color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	h1 { margin: 14px 0 10px; font-size: clamp(1.9rem, 4vw, 2.6rem); line-height: 1.1; letter-spacing: -.03em; text-wrap: balance; overflow-wrap: anywhere; }
	h1:focus { outline: none; } /* moved to by the page itself, at each step */
	h2 { margin: 34px 0 12px; }
	h3 { margin: 10px 0 4px; font-size: 1.15rem; line-height: 1.35; overflow-wrap: anywhere; }
	p { max-width: 46rem; }
	.question { font-size: 1.15rem; font-weight: 600; }
	.asked { color: var(--ink-2); }
	.note, .count { font-size: .95rem; color: var(--ink-3); }
	.note { margin-top: 18px; }
	.card { margin: 0 0 12px; padding: 18px 20px; border: none; border-radius: 14px; }
	.card > :last-child { margin-bottom: 0; }

	button, .btn { min-height: 44px; padding: 9px 16px; border-color: var(--field); border-radius: 10px; font-size: 1rem; }
	button:hover:enabled { border-color: var(--ink); }
	button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); font-weight: 600; }
	.link { padding: 9px 0; border: none; background: none; text-decoration: underline; text-underline-offset: 3px; }
	.go { margin: 8px 0; padding-inline: 24px; }
	.row { gap: 10px; margin-top: 14px; }

	fieldset { margin: 26px 0 8px; padding: 0; border: none; }
	legend { margin-bottom: 10px; padding: 0; font-size: 1.15rem; font-weight: 600; }
	.option { display: flex; gap: 12px; align-items: flex-start; margin-bottom: 8px; padding: 14px 16px; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); cursor: pointer; }
	.option input { flex: none; width: 18px; height: 18px; margin: 3px 0 0; accent-color: var(--accent); }
	.option:has(:checked) { border-color: var(--ink); box-shadow: inset 0 0 0 1px var(--ink); }

	.count { margin: 20px 0 8px; }
	.bar { display: flex; gap: 5px; }
	.bar i { flex: 1; height: 7px; border-radius: 4px; background: var(--rule); }
	.bar i.on { background: var(--ink); }
	.ask { margin: 24px 0 12px; font-size: clamp(1.4rem, 3vw, 1.75rem); }
	.to { margin: 20px 0 0; }
	.point { display: flex; align-items: center; max-width: none; min-height: 7rem; margin: 0 0 14px; padding: clamp(18px, 4vw, 32px); border-radius: 14px; background: var(--claim-1); color: var(--claim-ink); font-size: clamp(1.15rem, 2.4vw, 1.4rem); line-height: 1.4; font-weight: 500; overflow-wrap: anywhere; }
	.three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; margin-bottom: 14px; }
	.three button { min-height: 56px; font-weight: 600; }
	.foot { display: flex; flex-wrap: wrap; gap: 8px 20px; justify-content: space-between; }

	.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin: 12px 0; }
	.pair > div { padding: 14px 16px; border-radius: 10px; background: var(--claim-1); color: var(--claim-ink); line-height: 1.4; overflow-wrap: anywhere; }
	.pair > .target { background: var(--claim-2); }
	.pair p { margin: 8px 0 0; }
	.two { font-size: 1.1rem; }
	.two strong { font-size: .95rem; }

	.leads { margin: 14px 0 0; font-size: 1.15rem; }
	.leads + h1 { margin-top: 2px; }
	.tag { display: inline-block; padding: 3px 10px; border-radius: 6px; font-size: .92rem; font-weight: 600; color: var(--claim-ink); background: var(--claim-0); }
	.tag.DOUBTFUL { background: var(--claim-1); }
	.tag.OPEN { background: var(--claim-2); }
	.tag.SET_ASIDE, .tag.UNSUPPORTED { background: var(--claim-3); }
	summary { display: flex; align-items: center; min-height: 44px; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
	summary::before { content: '+'; display: inline-block; width: 1.1em; font-weight: 700; }
	details[open] > summary::before { content: '−'; }
	.lines { margin: 0; list-style: none; }
	.lines:not(.card) { padding: 0; }
	.card.lines { margin-bottom: 12px; padding-block: 6px; }
	.lines li { padding: 12px 0; border-top: 1px solid var(--rule); overflow-wrap: anywhere; }
	.lines li:first-child { border-top: none; }
	.lines .link { display: block; min-height: 32px; padding: 4px 0 0; font-size: .95rem; }
	small { display: block; margin-top: 4px; font-size: .92rem; color: var(--ink-3); }
	.mine { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px 20px; align-items: center; }
	.mine a:not([target]) { color: inherit; text-decoration-color: var(--field); text-underline-offset: 3px; }
	.segments { display: flex; }
	.segments button { margin-left: -1px; padding: 8px 12px; border-radius: 0; font-size: .92rem; }
	.segments button:first-child { border-radius: 10px 0 0 10px; }
	.segments button:last-child { border-radius: 0 10px 10px 0; }
	@media (max-width: 640px) {
		.three, .pair, .mine { grid-template-columns: minmax(0, 1fr); }
	}
</style>
