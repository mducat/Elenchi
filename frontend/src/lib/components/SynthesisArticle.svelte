<script lang="ts">
	// What a debate comes to, as an article: its answers, what is agreed, what is still disputed, what
	// is missing. A point first shows only what leaves it unsettled; the whole exchange opens under it.
	import { tick } from 'svelte';
	import { day, t, tOr, unbroken } from '$lib/i18n.svelte';
	import type { ClaimElsewhere, Synthesis, SynthesisPoint, SynthesisThread } from '$lib/types';

	import { reference, sourceHref } from '$lib/sources';
	import LinkedDebates from './LinkedDebates.svelte';

	let { synthesis: s, links = [], still = false }: {
		synthesis: Synthesis;
		/** The claims of the debate that others have too, now. */
		links?: ClaimElsewhere[];
		/** Out of the application: every exchange is told in full, and nothing leads back to it. */
		still?: boolean;
	} = $props();

	const claims = $derived(new Map(s.claims.map((c) => [c.id, c])));
	const sentence = (text: string) => unbroken(/[.!?…]\s*["»”’)]*$/.test(text.trim()) ? text : `${text}.`);
	/** Each claim that some threads are made of, in reading order. */
	function* told(threads: SynthesisThread[] | undefined): Generator<{ thread: SynthesisThread; point: SynthesisPoint }> {
		for (const thread of threads ?? []) {
			for (const point of thread.points ?? []) {
				yield { thread, point };
				yield* told(point.threads);
			}
			yield* told(thread.reasoning);
		}
	}

	// ---- The points for and against each answer. Two answers against each other are said with them.
	const answers = $derived(s.answers.map((a) => a.claim));
	/** A, B…, when there are several. */
	const letter = (i: number) => (answers.length < 2 ? '' : i < 26 ? String.fromCharCode(65 + i) : String(i + 1));
	const isRival = (th: SynthesisThread) => th.kind === 'OBJECTION' && !!th.points?.length && th.points.every((p) => answers.includes(p.claim));
	const rivals = $derived(new Set(s.answers.flatMap((a, i) =>
		(a.threads ?? []).filter(isRival).flatMap((th) => th.points!.map((p) => [i, answers.indexOf(p.claim)].sort((x, y) => x - y).map(letter).join()))
	)));
	const entries = $derived(s.answers.flatMap((a, i) => (a.threads ?? []).filter((th) => !isRival(th)).map((thread) => ({
		thread, side: `${t(thread.kind === 'REASON' ? 'summary.for' : 'summary.against')} ${letter(i)}`.trim()
	}))));
	/** An objection that holds is no common ground: it is why its answer does not. */
	const unanswered = $derived(entries.filter((e) => e.thread.state === 'HOLDS' && e.thread.kind === 'OBJECTION'));
	/** It holds and leaves the answer standing: a limit to keep in mind. */
	const limits = $derived(entries.filter((e) => e.thread.state === 'LIMITS'));
	const admitted = $derived(entries.filter((e) => e.thread.state === 'HOLDS' && e.thread.kind !== 'OBJECTION'));
	const disputed = $derived(entries.filter((e) => e.thread.state === 'UNDECIDED' || e.thread.state === 'DEFEATED'));

	function standing(a: Synthesis['answers'][number]) {
		const objections = (a.threads ?? []).filter((th) => th.kind === 'OBJECTION');
		const [holding, pending] = ['HOLDS', 'PENDING'].map((state) => objections.filter((th) => th.state === state).length);
		if (a.standing === 'ACCEPTED') return pending ? t('synthesis.unreviewed', { n: pending }) : objections.some((th) => th.state === 'LIMITS') ? t('synthesis.limited') : t(objections.length ? 'synthesis.holds' : 'synthesis.unopposed');
		if (a.standing === 'REJECTED') return holding ? t('synthesis.fails', { n: holding }) : t('synthesis.unsupported');
		if (a.standing === 'UNDECIDED') return t('synthesis.undecided');
		return t((a.threads ?? []).some((th) => th.state === 'PENDING') ? 'synthesis.awaiting' : 'synthesis.unargued');
	}

	// ---- An exchange. What is settled is there only when all of it is asked for.
	const settled = (th: SynthesisThread) =>
		th.state === 'PENDING' || (th.kind === 'OBJECTION' ? th.state === 'DEFEATED' : th.kind !== 'CONCEDED' && th.state === 'HOLDS');
	/** `on`: the claims it is about, near and far. One that answers its own objection is not told again. */
	const shown = (threads: SynthesisThread[] | undefined, all: boolean, on: string[]) =>
		(threads ?? []).filter((th) => (all || !settled(th)) && !(th.points?.length && th.points.every((p) => p.elsewhere && on.includes(p.claim))));
	const size = (threads: SynthesisThread[] | undefined, all: boolean, on: string[]): number =>
		shown(threads, all, on).reduce((n, th) => n + 1 + inside(th, all, on), 0);
	const inside = (th: SynthesisThread, all: boolean, on: string[] = []): number =>
		size(th.reasoning, all, on) + (th.points ?? []).reduce((n, p) => n + size(p.threads, all, [...on, p.claim]), 0);

	/** `against`: it is said against the point of the entry, or to back what is. */
	function label(th: SynthesisThread, against: boolean, reasoning: boolean) {
		const word = th.kind === 'REASON' ? 'reason' : th.kind === 'REPLY' ? 'question' : th.kind === 'CONCEDED' ? 'conceded'
			: against ? 'reply' : reasoning ? 'toReasoning' : 'objection';
		const nature = word === 'objection' && th.nature ? ` ${t(`synthesis.nature.${th.nature}`)}` : '';
		const state = tOr(`synthesis.state.${word}.${th.state}`, '');
		const type = th.objection_type ? ` (${t(`otype.${th.objection_type}`).toLowerCase()})` : '';
		return t('synthesis.says', { x: `${t(`synthesis.${word}`)}${type}${nature}${state && `, ${state}`}` });
	}
	/** Sentences that follow each other, and those that something is said of, each on its own. */
	function paragraphs(points: SynthesisPoint[], all: boolean, on: string[]) {
		const out: { points: SynthesisPoint[]; threads: SynthesisThread[] }[] = [];
		for (const p of points) {
			const threads = shown(p.threads, all, [...on, p.claim]);
			const last = out.at(-1);
			if (threads.length || !last || last.threads.length) out.push({ points: [p], threads });
			else last.points.push(p);
		}
		return out;
	}

	let open = $state<Record<string, boolean>>({});
	/** Which entry tells a claim. */
	const places = $derived(new Map(entries.flatMap((e) => [...told([e.thread])].filter((x) => !x.point.elsewhere).map((x) => [x.point.claim, e.thread.id]))));
	async function reveal(claim: string) {
		const entry = places.get(claim);
		if (entry) open[entry] = true;
		await tick();
		const el = document.getElementById(`c-${claim}`);
		el?.scrollIntoView({ block: 'center' });
		el?.focus({ preventScroll: true });
	}

	// ---- The meanings given to words. One that was just told against another is not repeated.
	const definitions = $derived(s.definitions.filter((d, i) => {
		const before = s.definitions.slice(0, i).filter((x) => shown(x.threads, true, []).some((th) => th.points?.some((p) => p.claim === d.claim)));
		return !before.length || size(d.threads, true, before.map((x) => x.claim)) > 0;
	}));

	// ---- What is missing.
	const FEW = { claims: 3, questions: 2 };
	const byClaim = (list: Synthesis['questions']) =>
		[...new Set(list.map((q) => q.claim))].map((claim) => ({ claim, questions: list.filter((q) => q.claim === claim) }));
	const first = $derived(byClaim(s.questions.filter((q) => q.decisive)).slice(0, FEW.claims).map((x) => ({ ...x, questions: x.questions.slice(0, FEW.questions) })));
	const others = $derived(s.questions.filter((q) => !first.some((x) => x.questions.includes(q))));
	const retracted = $derived(new Set(s.sources.filter((x) => x.correction_status === 'RETRACTED').map((x) => x.id)));
	const unsourced = $derived(s.claims.filter((c) => c.kind === 'FACT' && !s.unlinked.includes(c.id) && !c.sources.some((x) => x.role !== 'CONTESTS' && !retracted.has(x.id))).map((c) => c.id));
	const pending = $derived([...new Set([...s.answers, ...s.definitions].flatMap((p) => [...told(p.threads)]).filter((x) => x.thread.state === 'PENDING').map((x) => x.point.claim))]);
	const nothing = $derived(!s.questions.length && !s.research.length && !unsourced.length && !pending.length && !s.unlinked.length);

	// ---- Sources are numbered as they come.
	const sources = $derived.by(() => {
		const order = [...answers, ...[...unanswered, ...limits, ...admitted, ...disputed, ...entries].flatMap((e) => [...told([e.thread])].map((x) => x.point.claim)), ...claims.keys()];
		const ids = [...new Set(order.flatMap((id) => claims.get(id)?.sources.map((x) => x.id) ?? []))];
		return ids.map((id) => s.sources.find((x) => x.id === id)!);
	});

	// ---- The claims told here that other debates have too.
	const also = $derived(links.filter((l) => s.claims.some((c) => c.canonical_id === l.canonical_id)));
	function alsoIn(first: string) {
		const debates = new Map(also.filter((l) => l.canonical_id === first).map((l) => [l.debate.id, l.debate.question]));
		return debates.size ? t('links.alsoIn', { n: debates.size, x: [...debates.values()][0] }) : '';
	}
	const number = $derived(new Map(sources.map((x, i) => [x.id, i + 1])));
</script>

{#snippet claim(id: string, elsewhere = true, link = false)}
	{@const c = claims.get(id)}
	{#if c}
		<svelte:element this={still ? 'span' : 'a'} class="claim" id={elsewhere ? undefined : `c-${id}`} href={still ? undefined : `/statements/${id}`}>{sentence(c.text)}</svelte:element>{#each c.sources as x (x.id)}{@const n = number.get(x.id)!}{@const against = x.role === 'CONTESTS'}<sup class:against><a href={`#s-${n}`} title={t(against ? 'synthesis.contestedBy' : 'synthesis.source', { x: sources[n - 1].title })}>{against ? '≠' : ''}{n}</a></sup>{/each}{@const where = alsoIn(c.canonical_id)}{#if where}<sup><a href="#also" title={where} aria-label={where}>↗</a></sup>{/if}
		{#if link && elsewhere && still}<a href={`#c-${id}`}>{t('synthesis.elsewhere')}</a>
		{:else if link && elsewhere}<button class="link" onclick={() => reveal(id)}>{t('synthesis.elsewhere')}</button>{/if}
	{/if}
{/snippet}

{#snippet body(points: SynthesisPoint[], reasoning: SynthesisThread[] | undefined, all: boolean, against: boolean, on: string[], lead: string)}
	{#each paragraphs(points, all, on) as par, i (par.points[0].claim)}
		<p>{#if i === 0 && lead}<strong>{lead}</strong>{' '}{/if}{#each par.points as p (p.claim)}{@render claim(p.claim, !!p.elsewhere, places.has(p.claim))}{' '}{/each}</p>
		{@render exchange(par.threads, all, against, [...on, par.points[0].claim], false)}
	{/each}
	{@render exchange(shown(reasoning, all, on), all, against, on, true)}
{/snippet}

{#snippet exchange(threads: SynthesisThread[], all: boolean, against: boolean, on: string[], reasoning: boolean)}
	{#if threads.length}
		<ul class="exchange">
			{#each threads as th (th.id)}
				{@const question = s.prompts[th.id]}
				<li class:unanswered={th.kind === 'OBJECTION' && !against && (th.state === 'HOLDS' || th.state === 'UNDECIDED')}>
					{#if question}<p><strong>{label(th, against, reasoning)}</strong> <q>{question}</q></p>{/if}
					{@render body(th.points ?? [], th.reasoning, all, th.kind === 'OBJECTION' ? !against : against, on, question ? t('synthesis.says', { x: t('synthesis.reply') }) : label(th, against, reasoning))}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

{#snippet points(list: typeof entries)}
	{#each list as { thread, side }, i (thread.id)}
		{@const rest = inside(thread, true) - inside(thread, false)}
		<div class="entry" class:same={list[i - 1]?.side === side}>
			<h3 class:visually-hidden={list[i - 1]?.side === side}>{side}</h3>
			<div>
				{@render body(thread.points ?? [], thread.reasoning, still || (open[thread.id] ?? false), false, [], '')}
				{#if rest && !still}
					<button class="link" aria-expanded={open[thread.id] ?? false} onclick={() => (open[thread.id] = !open[thread.id])}>
						{open[thread.id] ? t('synthesis.less') : t('synthesis.all', { n: rest })}
					</button>
				{/if}
			</div>
		</div>
	{/each}
{/snippet}

{#snippet about(list: typeof first)}
	{#each list as x (x.claim)}
		<p class="about">{@render claim(x.claim)}</p>
		<ul class="plain">{#each x.questions as q (q.id)}<li>{s.prompts[q.id]}</li>{/each}</ul>
	{/each}
{/snippet}
{#snippet list(ids: string[])}
	<ul class="plain">{#each ids as id (id)}<li>{@render claim(id)}</li>{/each}</ul>
{/snippet}

<section>
	<h2>{t(s.listed ? 'synthesis.answers' : 'synthesis.positions', { n: s.answers.length })}</h2>
	{#each s.answers as a, i (a.claim)}
		<div class="answer">
			{#if letter(i)}<span class="letter">{letter(i)}</span>{/if}
			<div>
				<p class="text">{@render claim(a.claim, false)}</p>
				<p class="standing {a.standing}">{standing(a)}</p>
			</div>
		</div>
	{:else}
		<p class="hint">{t('synthesis.nothing')}</p>
	{/each}
	{#each rivals as pair}<p class="hint">{t('synthesis.rivals', { a: pair.split(',')[0], b: pair.split(',')[1] })}</p>{/each}
</section>

{#if unanswered.length}
	<section>
		<h2>{t('synthesis.unanswered', { n: unanswered.length })}</h2>
		<p class="hint">{t('synthesis.unansweredHint')}</p>
		{@render points(unanswered)}
	</section>
{/if}

{#if limits.length}
	<section>
		<h2>{t('synthesis.limits', { n: limits.length })}</h2>
		<p class="hint">{t('synthesis.limitsHint')}</p>
		{@render points(limits)}
	</section>
{/if}

{#if unanswered.length + limits.length + admitted.length + disputed.length}
	<section>
		<h2>{t('synthesis.admitted')}</h2>
		<p class="hint">{t(admitted.length ? 'synthesis.admittedHint' : 'synthesis.noneAdmitted')}</p>
		{@render points(admitted)}
	</section>
	<section>
		<h2>{t('synthesis.disputed')}</h2>
		<p class="hint">{t(disputed.length ? 'synthesis.disputedHint' : unanswered.length ? 'synthesis.nothingElse' : 'synthesis.noneDisputed')}</p>
		{@render points(disputed)}
	</section>
{/if}

{#if entries.length || !nothing}
	<section>
		<h2>{t('synthesis.missing')}</h2>
		{#if nothing}<p class="hint">{t('synthesis.noneMissing')}</p>{/if}
		{#if first.length}
			<p class="hint">{t('synthesis.decisive')}</p>
			{@render about(first)}
		{/if}
		{#if s.research.length}
			<p class="hint">{t('synthesis.research')}</p>
			<ul class="plain">{#each s.research as r (r.id)}<li>{sentence(r.title)}</li>{/each}</ul>
		{/if}
		{#if others.length}<details><summary>{t(first.length ? 'synthesis.moreQuestions' : 'synthesis.questions', { n: others.length })}</summary>{@render about(byClaim(others))}</details>{/if}
		{#if unsourced.length}<details><summary>{t('synthesis.unsourced', { n: unsourced.length })}</summary>{@render list(unsourced)}</details>{/if}
		{#if pending.length}<details><summary>{t('synthesis.pending', { n: pending.length })}</summary>{@render list(pending)}</details>{/if}
		{#if s.unlinked.length}<details><summary>{t('synthesis.unlinked', { n: s.unlinked.length })}</summary>{@render list(s.unlinked)}</details>{/if}
	</section>
{/if}

{#if definitions.length}
	<section>
		<h2>{t('synthesis.definitions')}</h2>
		{#each definitions as d (d.claim)}{@render body([d], undefined, true, false, [], '')}{/each}
	</section>
{/if}

{#if also.length}
	<section id="also">
		<h2>{t('links.title')}</h2>
		<p class="hint">{s.conclusion ? t('links.since', { date: day(s.conclusion.concluded_at) }) : t('links.hint')}</p>
		<LinkedDebates links={also} />
	</section>
{/if}

{#if sources.length}
	<section>
		<h2>{t('synthesis.sources')}</h2>
		<ol>
			{#each sources as x, i (x.id)}
				<li id={`s-${i + 1}`}>
					{#if x.uri}<a href={sourceHref(x.uri)} target="_blank" rel="noopener noreferrer nofollow">{x.title}</a>{:else}{x.title}{/if}{#if reference(x)}, {reference(x)}{/if}.
					{#if retracted.has(x.id)}<strong class="retracted">{t('source.retracted')}</strong>{/if}
				</li>
			{/each}
		</ol>
	</section>
{/if}

<style>
	section { margin-top: 40px; scroll-margin: 90px; }
	.retracted { color: var(--attack); }
	#also .hint { margin-bottom: 14px; }
	h2 { margin: 0 0 4px; font-size: 1.5rem; }
	h3 { margin: 0; font-size: 1rem; }
	p { margin: 0; }
	ul, ol { margin: 0; padding: 0; }
	ul { list-style: none; }
	.hint { color: var(--ink-3); }
	h2 + p:not(.hint) { margin-top: 10px; }

	.answer { display: flex; gap: 14px; margin-top: 14px; }
	.letter { flex: none; display: grid; place-items: center; width: 32px; height: 32px; border-radius: 50%; background: var(--ink); color: var(--surface); font-weight: 700; }
	.text { font-size: 1.3rem; line-height: 1.35; font-weight: 600; }
	.standing { margin-top: 4px; color: var(--ink-3); }
	.standing.ACCEPTED { color: var(--ok); }
	.standing.REJECTED { color: var(--attack); }
	.answer ~ .hint { margin-top: 14px; }

	.claim { color: inherit; text-decoration: none; overflow-wrap: anywhere; scroll-margin: 90px; }
	a.claim:hover { text-decoration: underline; text-underline-offset: 3px; }
	sup { margin-left: 2px; font-size: .72em; line-height: 0; font-weight: 600; }
	sup a { text-decoration: none; }
	.against a { color: var(--attack); }

	/* The side in the margin, its points in the column. */
	.entry { display: grid; grid-template-columns: 5.5rem minmax(0, 1fr); gap: 4px 16px; margin-top: 24px; }
	.entry.same { margin-top: 16px; }
	.entry h3 { line-height: 1.62rem; color: var(--ink-3); }
	.entry > div { grid-column: -2; }
	.entry > div > p { font-size: 1.08rem; line-height: 1.5; }
	.exchange { display: grid; gap: 8px; margin: 8px 0; padding-left: 14px; border-left: 2px solid var(--rule); color: var(--ink-2); }
	.exchange strong { font-weight: 600; color: var(--ink-3); }
	.unanswered > p:first-child > strong { color: var(--attack); }
	.link { min-height: 28px; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; text-align: left; text-decoration: underline; text-underline-offset: 3px; }

	.plain { display: grid; gap: 4px; margin-top: 4px; padding-left: 1.1rem; list-style: disc; }
	.about { margin-top: 12px; font-weight: 600; }
	h2 + .hint ~ .hint { margin-top: 20px; }
	details { margin-top: 14px; }
	summary { min-height: 28px; cursor: pointer; font-weight: 600; }
	details .about { font-weight: 400; color: var(--ink-3); }
	ol { display: grid; gap: 6px; margin-top: 8px; padding-left: 1.4rem; }
	li { scroll-margin: 90px; }
	li:target { background: color-mix(in srgb, var(--accent) 12%, transparent); }

	@media (max-width: 640px) { .entry { grid-template-columns: minmax(0, 1fr); } }
</style>
