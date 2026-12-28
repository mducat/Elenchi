<script lang="ts">
	// What each answer of a debate rests on: its reasons, the objections and the replies as a tree,
	// the points that carry it ringed, and what would become of it if some were refuted. The server
	// works out every state; nothing tried here is written.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { reaches, size, supportTree, type SupportNode } from '$lib/supportTree';
	import type { AnswerSupport, Debate, DebateSupport } from '$lib/types';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	const wanted = $derived(page.url.searchParams.get('answer'));
	let debate = $state<Debate | null>(null);
	let written = $state<DebateSupport | null>(null); // as the debate stands
	let supposed = $state<DebateSupport | null>(null); // with the claims below refuted
	let refuted = $state<string[]>([]);
	let picked = $state('');
	let toggled = $state<Record<string, boolean>>({});
	let error = $state('');
	let load = 0;
	let turn = 0;

	$effect(() => {
		void [session.handle, i18n.locale]; // what moderation masks is said in the language
		const mine = ++load;
		turn++;
		error = '';
		[debate, written, supposed, refuted, picked, toggled] = [null, null, null, [], '', {}];
		Promise.all([api.getDebate(id), api.support(id)]).then(
			(found) => { if (mine === load) [debate, written] = found; },
			(e) => { if (mine === load) error = errorMessage(e); });
	});
	// Another answer starts again from the debate as it stands.
	$effect(() => {
		void wanted;
		turn++;
		[supposed, refuted, picked] = [null, [], ''];
	});

	const at = $derived(Math.max(0, written?.answers.findIndex((a) => a.statement_id === wanted) ?? 0));
	const before = $derived(written?.answers[at]);
	const now = $derived((supposed ?? written)?.answers[at]);
	const tree = $derived(now && supportTree(now));
	const claims = $derived(new Map(now?.claims.map((c) => [c.id, c])));
	const ringed = $derived(new Set(now?.pivots.flat()));
	const selected = $derived((claims.has(picked) && picked) || before?.pivots[0]?.[0] || before?.statement_id || '');
	const partners = $derived([...new Set(now?.pivots.filter((p) => p.length > 1 && p.includes(selected)).flat())].filter((x) => x !== selected));
	const standing = $derived(written?.answers.filter((a) => a.standing === 'ACCEPTED').map((a) => a.statement_id) ?? []);
	// What moderators said of the answers, two by two: of the one shown, then of those that stand together.
	const related = $derived(written?.relations.filter((r) => [r.first, r.second].includes(before?.statement_id ?? '')).map((r) => ({
		...r, other: written!.answers.find((a) => a.statement_id === (r.first === before!.statement_id ? r.second : r.first))
	})).filter((r) => r.other) ?? []);
	const together = $derived(written?.relations.filter((r) => standing.includes(r.first) && standing.includes(r.second)) ?? []);
	const clash = $derived(together.some((r) => r.exclusive));
	const untold = $derived(together.length < (standing.length * (standing.length - 1)) / 2);
	const holds = (a: AnswerSupport) => a.standing === 'ACCEPTED' || (a.standing === 'UNARGUED' && !!a.links.length);

	async function suppose(next: string[]) {
		picked = selected;
		const mine = ++turn;
		error = '';
		try {
			const found = next.length ? await api.support(id, next) : null;
			if (mine === turn) [supposed, refuted] = [found, next];
		} catch (e) {
			if (mine === turn) error = errorMessage(e);
		}
	}

	const STATE = { ACCEPTED: 'support.holds', REJECTED: 'support.falls', UNDECIDED: 'support.undecided', UNARGUED: 'support.unargued' } as const;
	const tone = (claim: string) => (refuted.includes(claim) ? 'REJECTED' : claim === now!.statement_id ? now!.standing : claims.get(claim)!.status);
	// What was found online changes no state, but a claim that a page contradicts is not said to hold without a word.
	const checksOf = (claim: string) => written!.checks.filter((c) => c.claim.id === claim);
	const doubted = (claim: string) => tone(claim) === 'ACCEPTED' && checksOf(claim).some((c) => c.verdict === 'CONTRADICTED' && !c.said);
	const doubts = $derived(now && written ? now.claims.filter((c) => c.id !== now.statement_id && doubted(c.id)).length : 0);
	const look = (claim: string) => (doubted(claim) ? 'DOUBTED' : tone(claim));
	const word = (claim: string) => t(refuted.includes(claim) ? 'support.refuted' : doubted(claim) ? 'support.doubted' : STATE[tone(claim)]);

	/** Its own side admitted what brings the answer down. */
	const admitted = $derived(!!now?.links.some((l) => l.admitted && l.to === now.statement_id && claims.get(l.from)!.status === 'ACCEPTED'));

	/** What the answer hangs on, or what the refutations did to it. */
	const verdict = $derived.by(() => {
		if (!before || !now) return '';
		if (refuted.length) {
			if (before.standing === now.standing) return t('support.unchanged');
			if (holds(now)) return t('support.rises');
			if (now.standing === 'UNDECIDED') return t('support.becomesUndecided');
			const left = new Set(now.links.filter((l) => l.kind === 'REASON' && l.to === now.statement_id && claims.get(l.from)!.status === 'ACCEPTED').map((l) => l.from)).size;
			return left ? t('support.fallsWith', { n: left }) : t('support.fallsWithout');
		}
		if (!now.links.length) return t('support.nothing');
		if (admitted) return t('support.whyAdmitted');
		const up = !holds(now);
		if (!now.pivots.length) return now.searched ? t(up ? 'support.moreToRise' : 'support.moreToFall', { n: now.searched }) : t('support.tooBig');
		if (now.pivots[0].length > 1) return t(up ? 'support.pairToRise' : 'support.pairToFall');
		return t(up ? 'support.oneToRise' : 'support.oneToFall', { n: now.pivots.length });
	});

	/** Why the selected claim is in its state. */
	const why = $derived.by(() => {
		const claim = claims.get(selected);
		if (!claim || !now) return '';
		if (refuted.includes(selected)) return t('support.whyRefuted');
		if (claim.status === 'UNDECIDED') return t('support.whyUndecided');
		if (doubted(selected)) return t('support.whyDoubted');
		const to = now.links.filter((l) => l.to === selected);
		const objections = to.filter((l) => l.kind === 'OBJECTION');
		if (claim.status === 'REJECTED' && admitted && selected === now.statement_id) return t('support.whyAdmitted');
		if (claim.status === 'REJECTED')
			return objections.some((l) => claims.get(l.from)!.status === 'ACCEPTED') ? t('support.whyObjected') : to.some((l) => l.kind === 'REASON') ? t('support.whyNoReason') : '';
		if (limits.length) return t('support.whyLimited');
		if (objections.length) return t('support.whyAnswered');
		return selected === now.statement_id && !to.length ? '' : t('support.whyUnopposed');
	});

	/** What the selected claim is held with. */
	const limits = $derived(now?.links.filter((l) => l.limits && l.to === selected) ?? []);
	/** How many limits bear on what speaks for the answer. */
	const limited = $derived.by(() => {
		const count = (n: SupportNode, speaksFor: boolean): number => n.children.reduce((sum, c) => {
			const against = c.role === 'objection' || c.role === 'reply' || c.role === 'undercut';
			return sum + (c.limits && speaksFor ? 1 : 0) + count(c, against ? !speaksFor : speaksFor);
		}, 0);
		return tree ? count(tree, true) : 0;
	});

	// A long tree opens on what is close to the answer and on what carries it.
	const small = $derived((now?.claims.length ?? 0) <= 40);
	const open = (n: SupportNode, depth: number) => toggled[n.key] ?? (small || depth < 2 || n.children.some((c) => reaches(c, ringed)));
</script>

<svelte:head><title>{t('support.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#snippet branch(n: SupportNode, depth: number)}
	<li class={n.role}>
		<div class="node">
			<button class="claim {look(n.claim.id)}" class:ringed={ringed.has(n.claim.id)} aria-pressed={selected === n.claim.id} onclick={() => (picked = n.claim.id)}>
				<span class="text">{n.claim.text}</span>
				<strong>{t(`support.role.${n.role}`)}{#if n.type}{' '}({t(`otype.${n.type}`).toLowerCase()}){/if}{t('support.colon')}{word(n.claim.id)}</strong>
				{#if n.limits}<small>{t('support.asLimit')}</small>{/if}
				{#if n.needs}<small>{t('support.needs', { n: n.needs })}</small>{/if}
				{#if n.again}<small>{t('support.again')}</small>{/if}
				{#if ringed.has(n.claim.id)}<span class="visually-hidden">{t('support.carries')}</span>{/if}
			</button>
			{#if n.children.length && !(small || depth < 2)}
				<button class="fold" aria-expanded={open(n, depth)} onclick={() => (toggled[n.key] = !open(n, depth))}>{open(n, depth) ? t('support.fold') : t('support.unfold', { n: size(n) - 1 })}</button>
			{/if}
		</div>
		{#if n.children.length && open(n, depth)}<ul>{#each n.children as c (c.key)}{@render branch(c, depth + 1)}{/each}</ul>{/if}
	</li>
{/snippet}

{#if debate && written}
	<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
	<h1>{t('support.title')}</h1>
	<p class="intro">{t('support.intro')}</p>
	{#if before && now && tree}
		{#if written.answers.length > 1}
			<nav aria-label={t('support.which')}>
				{#each written.answers as a (a.statement_id)}
					<a href={`?answer=${a.statement_id}`} aria-current={a === before ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-noscroll data-sveltekit-keepfocus>{a.claims[0].text}</a>
				{/each}
			</nav>
		{:else}<h2 class="only">{before.claims[0].text}</h2>{/if}
		<p class="verdict" role="status"><strong class="tag {now.standing}">{word(now.statement_id)}</strong><span>{verdict}</span></p>
		{#if limited}<p class="doubts">{t('support.limited', { n: limited })}</p>{/if}
		{#if doubts}<p class="doubts">{t('support.doubts', { n: doubts })}</p>{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}

		{#if now.links.length}
			<div class="work">
				<section class="card map" aria-label={t('support.tree')}>
					<!-- svelte-ignore a11y_no_noninteractive_tabindex (a wide tree is scrolled with the keyboard) -->
					<div class="scroll" tabindex="0" role="group" aria-label={t('support.tree')}><ul class="tree">{@render branch(tree, 0)}</ul></div>
					<p class="legend">{t('support.legend')}</p>
				</section>
				<section class="card side" aria-label={t('support.selected')}>
					<span class="tag {look(selected)}">{word(selected)}</span>
					{#if refuted.length}<p class="fate" aria-hidden="true">{verdict}</p>{/if}
					<p class="full">{claims.get(selected)!.text}</p>
					{#if why}<p class="why">{why}</p>{/if}
					{#if limits.length}
						<ul class="partners">{#each limits as l (l.id + l.from)}<li><button onclick={() => (picked = l.from)}>{claims.get(l.from)!.text}</button></li>{/each}</ul>
					{/if}
					{#each checksOf(selected) as c (c.id)}
						<div class="check">
							<p><a href={`/debates/${id}?tab=overview#fact-${c.id}`}>{t(`facts.mark.${c.verdict}`)}</a>{#if c.said}{' '}{t('facts.reworded')}{/if}</p>
							<p>{c.finding}{#if c.url}{' '}<a href={c.url} target="_blank" rel="noopener noreferrer nofollow">{c.source || new URL(c.url).hostname}</a>{/if}</p>
							{#each c.answers as a, i (i)}<p>{t(a.accepts ? 'facts.accepts' : 'facts.contests', { x: !a.side ? (a.by ?? t('facts.somebody')) : a.side === 'FOR' || a.side === 'AGAINST' ? t(`agents.side.${a.side}`) : a.side })} {a.text}</p>{/each}
						</div>
					{/each}
					{#if partners.length && !refuted.includes(selected)}
						<p class="why">{t('support.together')}</p>
						<ul class="partners">{#each partners as p (p)}<li><button onclick={() => (picked = p)}>{claims.get(p)!.text}</button></li>{/each}</ul>
					{/if}
					{#if selected !== now.statement_id}
						<button class="try" onclick={() => suppose(refuted.includes(selected) ? refuted.filter((x) => x !== selected) : [...refuted, selected])}>{t(refuted.includes(selected) ? 'support.undo' : 'support.try')}</button>
					{/if}
					{#if refuted.length > 1}<button class="try" onclick={() => suppose([])}>{t('support.reset')}</button>{/if}
					<a class="read" href={`/debates/${id}?tab=arguments&point=${selected}`}>{t('support.read')}</a>
				</section>
			</div>
		{/if}

		{#if related.length}
			<section class="card limits">
				<h2>{t('support.others')}</h2>
				<ul>
					{#each related as r (r.other!.statement_id)}
						<li><strong>{t(r.exclusive ? 'support.excludes' : 'support.allows')}</strong>{t('support.colon')}<a href={`?answer=${r.other!.statement_id}`} data-sveltekit-replacestate>{r.other!.claims[0].text}</a><br />{r.reason}</li>
					{/each}
				</ul>
				<p class="legend">{t('support.saidBy', { model: [...new Set(related.map((r) => r.model))].join(', ') })}</p>
			</section>
		{/if}
		<section class="card limits">
			<h2>{t('support.limits')}</h2>
			<ul>
				{#if clash}<li>{t('support.limitClash', { n: standing.length })}</li>
				{:else if untold}<li>{t('support.limitExclusive', { n: standing.length })}</li>{/if}
				{#if now.links.some((l) => l.assumed)}<li>{t('support.limitAssumed')}</li>{/if}
				<li>{t('support.limitLinks')}</li>
				{#if written.awaiting_review}<li>{t('support.limitReview', { n: written.awaiting_review })} <a href={`/debates/${id}?tab=review`}>{t('support.toReview')}</a></li>{/if}
				{#if written.open_questions}<li>{t('support.limitQuestions', { n: written.open_questions })} <a href={`/debates/${id}?tab=questions`}>{t('support.toQuestions')}</a></li>{/if}
			</ul>
		</section>
	{:else}<p class="card">{t('support.none')}</p>{/if}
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
	.intro { max-width: 46rem; margin-bottom: 22px; color: var(--ink-3); }
	.card { margin: 0; padding: clamp(16px, 2vw, 24px); border: none; border-radius: 14px; }
	ul { list-style: none; margin: 0; padding: 0; }

	nav { display: flex; flex-wrap: wrap; gap: 8px; }
	nav a { display: flex; align-items: center; min-height: 44px; max-width: 34rem; padding: 8px 18px; border: 1px solid var(--field); border-radius: 22px; line-height: 1.3; color: var(--ink); text-decoration: none; overflow-wrap: anywhere; }
	nav a:hover { border-color: var(--ink); }
	nav a[aria-current] { background: var(--ink); border-color: var(--ink); color: var(--paper); font-weight: 600; }
	.only { margin: 0; font-size: 1.35rem; }
	.verdict { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: baseline; margin: 20px 0; font-size: 1.15rem; line-height: 1.4; }
	.verdict > span { flex: 1 1 16rem; }
	.tag { display: inline-block; padding: 3px 11px; border-radius: 7px; font-size: 1rem; font-weight: 700; color: var(--claim-ink); background: var(--claim-0); }
	.tag::first-letter { text-transform: uppercase; }
	.tag.REJECTED { color: var(--attack); background: var(--surface); box-shadow: inset 0 0 0 2px var(--attack); }
	.tag.UNDECIDED { background: var(--claim-2); }
	.tag.DOUBTED { color: var(--ink); background: var(--surface); box-shadow: inset 0 0 0 2px var(--field); }
	.tag.UNARGUED { color: var(--ink); background: var(--surface); box-shadow: inset 0 0 0 1px var(--field); }

	.work { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: 16px; align-items: start; }
	.scroll { overflow-x: auto; padding: 6px; margin: -6px; }
	.legend { max-width: 46rem; margin: 18px 0 0; font-size: .95rem; color: var(--ink-3); }

	/* From left to right: the claim, then a line to each of those that bear on it. */
	.tree { --gap: 34px; width: max-content; }
	.tree li { position: relative; display: flex; align-items: center; }
	.node { width: 210px; padding: 7px 0; }
	.tree ul { position: relative; padding-left: var(--gap); }
	.tree ul::before { content: ''; position: absolute; left: 0; top: 50%; width: calc(var(--gap) / 2); border-top: 2px solid var(--field); }
	.tree ul > li::before { content: ''; position: absolute; left: calc(var(--gap) / -2); top: 50%; width: calc(var(--gap) / 2); border-top: 2px solid var(--field); }
	.tree ul > li::after { content: ''; position: absolute; left: calc(var(--gap) / -2); top: 0; bottom: 0; border-left: 2px solid var(--field); }
	.tree ul > li:first-child::after { top: 50%; }
	.tree ul > li:last-child::after { bottom: 50%; }
	.tree ul > li:only-child::after { display: none; }
	.tree ul > :is(.objection, .undercut, .reply)::before { border-top: 2px dashed var(--attack); }

	.claim { display: block; width: 100%; padding: 9px 11px; border: none; border-radius: 10px; font-size: .92rem; line-height: 1.32; text-align: left; color: var(--claim-ink); background: var(--claim-0); }
	.claim .text { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 4; line-clamp: 4; overflow: hidden; margin-bottom: 4px; overflow-wrap: anywhere; }
	.claim small { display: block; }
	.claim.UNDECIDED { background: var(--claim-2); }
	.claim.UNARGUED { color: var(--ink); background: var(--surface); box-shadow: inset 0 0 0 1px var(--field); }
	.claim.DOUBTED { color: var(--ink); background: var(--surface); box-shadow: inset 0 0 0 2px var(--field); }
	.claim.REJECTED { color: var(--ink); background: var(--surface); box-shadow: inset 0 0 0 2px var(--attack); }
	.claim.REJECTED strong { color: var(--attack); }
	.claim.ringed { outline: 3px solid var(--ring); outline-offset: 2px; }
	.claim[aria-pressed='true'] { box-shadow: inset 0 0 0 3px var(--ink); }
	.claim:focus-visible { outline: 3px solid var(--accent); outline-offset: 2px; }
	.map { --ring: light-dark(#c96a00, #ffa53d); }
	.fold { margin-top: 4px; min-height: 32px; padding: 0 4px; border: none; background: none; font-size: .92rem; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }

	.side { position: sticky; top: 16px; max-height: calc(100vh - 32px); overflow-y: auto; }
	.full { margin: 12px 0; font-size: 1.1rem; line-height: 1.45; overflow-wrap: anywhere; }
	.fate { display: none; margin: 10px 0 0; font-weight: 700; } /* where the verdict is out of sight */
	.why { margin: 0 0 12px; color: var(--ink-3); }
	.doubts { margin: -8px 0 20px; font-weight: 600; }
	.check { margin: 0 0 14px; padding-left: 12px; border-left: 3px solid var(--field); font-size: .95rem; overflow-wrap: anywhere; }
	.check p { margin: 0 0 6px; }
	.partners { display: grid; gap: 6px; margin: -4px 0 12px; }
	.partners button { padding: 0; border: none; background: none; font-size: 1rem; line-height: 1.35; text-align: left; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.try { width: 100%; min-height: 44px; margin-bottom: 8px; border: 2px solid var(--ink); background: transparent; font-size: 1rem; font-weight: 700; }
	.read { display: inline-block; padding: 8px 0 0; }

	.limits { margin-top: 16px; }
	.limits h2 { margin: 0 0 10px; font-size: 1.3rem; }
	.limits ul { display: grid; gap: 10px; }
	.limits li { max-width: 50rem; }

	/* On a narrow screen, one claim under another, and the one selected stays at hand. */
	@media (max-width: 900px) {
		.work { grid-template-columns: minmax(0, 1fr); }
		.tree { --gap: 18px; width: auto; }
		.tree li { display: block; }
		.node { width: auto; }
		.scroll { overflow: visible; }
		.tree ul { margin-left: 8px; }
		.tree ul::before { display: none; }
		.tree ul > li::before, .tree ul > li::after { left: calc(var(--gap) * -1); }
		.tree ul > li::before { top: 30px; width: var(--gap); }
		.tree ul > li:first-child::after { top: -8px; }
		.tree ul > li:only-child::after { display: block; }
		.tree ul > li:last-child::after { bottom: auto; height: 30px; }
		.tree ul > li:only-child::after { height: 38px; }
		.side { top: auto; bottom: 0; max-height: 42vh; border-radius: 14px 14px 0 0; box-shadow: 0 -6px 24px rgb(0 0 0 / .18); }
		.fate { display: block; }
		.side .full { font-size: 1rem; }
	}
</style>
