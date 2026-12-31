<script lang="ts">
	// The debate one point at a time. The reader takes one of the views that a point opposes, or adds theirs, then writes: what the
	// message does is known, so it is among the arguments at once, and its author can place it otherwise afterwards.
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { quoted, t } from '$lib/i18n.svelte';
	import { headline, placed, sameStand, UNSURE } from '$lib/points';
	import { spaced } from '$lib/prose';
	import { loginHref, session } from '$lib/session.svelte';
	import { colours } from '$lib/theses';
	import type { Debate, DebatePoints, Point, PointPlace, PointPost, PointSaying, PointView } from '$lib/types';
	import type { Closed } from '$lib/writing.svelte';
	import InOrder from './InOrder.svelte';
	import PointGestures from './PointGestures.svelte';
	import PointNews from './PointNews.svelte';

	let { debate, points, closed, defining, camps, onchange }: {
		debate: Debate; points: DebatePoints; closed: Closed; defining: boolean;
		/** The camps of its agents, in the order that gives them their colour. */
		camps: string[]; onchange: () => Promise<void>;
	} = $props();

	const id = $derived(debate.id);
	const signedIn = $derived(!!session.handle);
	const writes = $derived(signedIn && !closed && !defining);
	const open = $derived(points.points.filter((p) => !p.settled));
	const settled = $derived(points.points.filter((p) => p.settled));

	let at = $state(''); // the point on screen, once the reader went to one
	let guess = $state<Record<string, string>>({}); // what somebody who is not signed in chose, on this page only
	const viewOn = (p?: Point) => (signedIn ? p?.choice : guess[p?.id ?? '']);
	/** The points that wait for a view of the reader. Theirs alone make the count go down: that a point is still disputed among others is no work left for them. */
	const waiting = $derived(open.filter((p) => !viewOn(p)));
	const taken = $derived(open.filter((p) => viewOn(p)));
	const left = $derived(waiting.length + (signedIn ? points.more : 0));
	const point = $derived(points.points.find((p) => p.id === at) ?? waiting[0] ?? points.points[0]);
	let ended = $state(false); // the reader said so
	/** Nothing waits for them. Where they can write, the point that they were on is still a conversation to come back to. */
	const finished = $derived(!waiting.length && !points.points.some((p) => p.id === at) && (ended || !writes));
	const choice = $derived(viewOn(point));
	const chosen = $derived(point?.views.find((v) => v.key === choice));
	let inOrder = $state(false);
	let read = $state(false); // the news
	const news = $derived(read || inOrder ? undefined : points.news);
	let reply = $state<{ claim: PointSaying; limits: boolean; point: string } | null>(null);
	let text = $state('');
	let adding = $state(false);
	let proposal = $state('');
	let why = $state('');
	let editing = $state('');
	let sent = $state(''); // the message just written, to be shown
	let busy = $state(false);
	let error = $state('');
	let box = $state<HTMLTextAreaElement | null>(null);
	let top = $state<HTMLElement | null>(null);

	const paint = $derived(colours([], camps));
	const TINTS = ['--claim-1', '--claim-3', '--claim-2', '--claim-0'];
	const colour = (camp?: string) => (camp && camps.includes(camp) ? paint({ model: `(${camp})` }) : '');
	/** The colour of a camp, or one by place for the others. */
	const tint = (v: PointView, n: number) => colour(v.camps[0]) || `--camp: var(${TINTS[n % TINTS.length]})`;
	const by = (c: PointSaying) => c.camp ?? c.author ?? c.llm ?? '';

	/** What to answer: the strongest thing said against the view taken, that is not in a message shown below. */
	const facing = $derived.by(() => {
		if (!point || !choice) return undefined;
		const written = new Set(point.posts.map((p) => p.claim?.id));
		const said = chosen ? [...chosen.against, ...point.views.filter((v) => v !== chosen).flatMap((v) => v.for)] : point.views.flatMap((v) => v.for);
		return said.find((c) => !written.has(c.id) && !(c.author && c.author === session.handle));
	});
	const together = $derived(point && sameStand(point));
	const others = (all: Point[]) => all.filter((p) => finished || p !== point);
	const next = $derived(others(waiting));

	async function attempt(what: () => Promise<unknown>): Promise<boolean> {
		if (busy) return false;
		busy = true;
		error = '';
		try {
			await what();
			await onchange();
			return true;
		} catch (e) {
			error = errorMessage(e);
			return false;
		} finally {
			busy = false;
		}
	}
	async function show(p: string) {
		ended = false;
		[at, reply, adding, editing, error] = [p, null, false, '', ''];
		await tick();
		scrollTo({ top: 0 });
		top?.focus({ preventScroll: true });
	}
	async function finish() {
		await show('');
		ended = true;
	}
	function choose(key: string) {
		const to = choice === key ? undefined : key;
		at = point.id; // it stays on screen, though it is no longer the first without a view
		reply = null;
		adding = false;
		if (!signedIn) {
			if (to) guess[point.id] = to;
			else delete guess[point.id];
			return;
		}
		return attempt(() => api.chooseView(id, point.id, to));
	}
	async function toReply(claim: PointSaying, limits: boolean, where?: string) {
		reply = reply?.claim.id === claim.id && reply.limits === limits ? null : { claim, limits, point: where ?? point.id };
		await tick();
		if (reply) box?.focus();
	}
	async function send() {
		const said = text.trim();
		if (!said) return;
		if (inOrder) {
			if (await attempt(() => api.contribute(id, said, debate.language, false))) text = '';
			return;
		}
		const place: PointPlace = reply ? { answers: reply.claim.id, limits: reply.limits } : chosen ? { view: chosen.key } : {};
		const where = reply?.point ?? point.id;
		at = where;
		if (await attempt(async () => (sent = (await api.postOnPoint(id, where, said, place)).contribution_id))) {
			[text, reply] = ['', null];
			if (news) await done();
			await tick();
			document.getElementById(`post-${sent}`)?.scrollIntoView({ block: 'center' });
		}
	}
	async function add() {
		at = point.id;
		if (await attempt(() => api.addView(id, point.id, proposal.trim(), why.trim()))) [proposal, why, adding] = ['', '', false];
	}
	async function place(p: PointPost, to: PointPlace) {
		at = point.id;
		if (await attempt(() => api.placePost(p.id, to))) editing = '';
	}
	async function done() {
		read = true;
		api.visit(id, true).catch(() => {}); // told again next time, no more
	}
	function keys(e: KeyboardEvent) {
		if (e.key !== 'Enter' || e.shiftKey || e.isComposing || matchMedia('(pointer: coarse)').matches) return;
		e.preventDefault();
		send();
	}
	const same = (a: PointPlace, b: PointPlace) => a.view === b.view && a.answers === b.answers && !!a.limits === !!b.limits;
	const places = (p: PointPost): PointPlace[] => [
		...point.views.map((v) => ({ view: v.key })),
		...(p.answered ? [{ answers: p.answered.id }, { answers: p.answered.id, limits: true }] : []), {}
	];
</script>

{#snippet gestures(c: PointSaying, where?: string)}
	<PointGestures claim={c} {writes} {signedIn} replying={reply?.claim.id === c.id ? (reply.limits ? 'limit' : 'against') : undefined}
		onreply={(limits) => toReply(c, limits, where)} {onchange} />
{/snippet}

{#snippet goTo(p: Point)}<button onclick={() => show(p.id)}>{spaced(p.text)}</button>{/snippet}

{#if point}
	<div class="points">
		<div class="row">
			{#if !news && !inOrder && !finished}
				<div class="prog">
					<small>{left ? t('points.left', { n: left }) : t(open.length ? 'points.allSeen' : 'points.allSettled')}</small>
					<div aria-hidden="true">{#each taken as p (p.id)}<i class="on"></i>{/each}{#each { length: Math.min(left, 12) }}<i></i>{/each}</div>
				</div>
			{/if}
			<button class="link order" aria-pressed={inOrder} onclick={() => { inOrder = !inOrder; reply = null; }}>{t(inOrder ? 'points.byPoint' : 'points.inOrder')}</button>
		</div>

		{#if inOrder}
			<InOrder debateId={id} version={points} {colour} />
		{:else if news}
			<PointNews {news} {left} {by} {gestures} {colour} onopen={(p) => { done(); show(p); }} onread={() => { done(); show(at); }} />
		{:else}
			{#if finished}
				<h2 bind:this={top} tabindex="-1">{t(open.length ? 'points.allSeen' : 'points.allSettled')}</h2>
				<p>{t('points.afterwards')}{#if !signedIn && points.more}{' '}{t('points.moreSignedIn', { n: points.more })}{/if}</p>
				<p class="row"><a class="btn" href="/debates/{id}/own-view">{t('own.title')}</a><a href="/debates/{id}?tab=overview">{t('tab.overview')}</a></p>
			{:else}
			<h2 bind:this={top} tabindex="-1">{spaced(point.text)}</h2>
			{#if point.claim}<p><span class="dim">{t('points.about')}</span> {spaced(quoted(point.claim))}</p>{/if}
			{#if together !== undefined}<p class="result"><strong>{t(together ? 'points.allAgree' : 'points.noneAgrees')}</strong>{#if point.views.some((v) => v.camps.length && v.text)}{' '}{t('points.proposalsDiffer')}{/if}</p>
			{:else if point.settled}<p class="result"><strong><span class="tick" aria-hidden="true">✓</span> {t('points.isSettled')}</strong></p>{/if}
			{#if point.result}<p class="result"><strong>{t('points.soFar')}</strong> {spaced(point.result)}</p>{/if}
			{#if point.kind === 'CLAIM'}<p class="dim">{t('points.claimAsk')}</p>{/if}

			<div class="views" role="group" aria-label={t('points.views')}>
				{#each point.views as v, n (v.key)}
					<button class="view" class:off={choice && choice !== v.key} style={tint(v, n)} aria-pressed={choice === v.key} disabled={busy} onclick={() => choose(v.key)}>
						{#if v.camps.length || v.author}<small>{v.camps.join(', ') || v.author}</small>{/if}
						<strong>{spaced(headline(v))}</strong>
						{#if v.text && v.stand !== undefined && together === undefined}<span class="stand">{t(v.stand ? 'points.agreesWith' : 'points.disagreesWith')}</span>{/if}
						{#if v.reason && v.reason !== v.text}<span>{spaced(v.reason)}</span>{/if}
						{#if v.answer}<span class="instead"><small>{t('points.proposes')}</small>{spaced(v.answer)}</span>{/if}
					</button>
				{/each}
			</div>
			{#if !point.views.length}<p class="dim">{t('points.noView')}</p>{/if}

			<div class="none">
				{#if point.views.length > 1}<button class="link" aria-pressed={choice === UNSURE} disabled={busy} onclick={() => choose(UNSURE)}>{t('points.unsure')}</button>{/if}
				{#if writes && !adding}<button class="link" onclick={() => { adding = true; reply = null; }}>{t(point.views.length ? 'points.addMine' : 'points.addFirst')}</button>{/if}
			</div>
			{#if adding}
				<form class="card add" onsubmit={(e) => { e.preventDefault(); add(); }}>
					<label>{t('points.propose')}<textarea bind:value={proposal} rows="2" maxlength="500" required placeholder={t('points.proposePh')}></textarea></label>
					<label>{t('points.why')}<textarea bind:value={why} rows="2" maxlength="1000"></textarea></label>
					<div class="row"><button class="primary" disabled={busy || proposal.trim().length < 3}>{t('common.add')}</button>
						<button type="button" onclick={() => (adding = false)}>{t('common.cancel')}</button></div>
				</form>
			{/if}

			{#if facing}
				<article class="card said">
					<small><i class="dot" style={colour(facing.camp)}></i>{by(facing)}</small>
					<p>{spaced(facing.text)}</p>
					{@render gestures(facing)}
				</article>
			{/if}

			{#if point.posts.length}
				<ol class="posts" aria-label={t('points.messages')}>
					{#each point.posts as p (p.id)}
						<li id="post-{p.id}" class:mine={p.mine}>
							{#if !p.mine}<small>{p.author}</small>{/if}
							{#if p.answered}<q>{spaced(p.answered.text)}</q>{/if}
							<p>{spaced(p.text)}</p>
							{#if !p.mine && p.claim}{@render gestures(p.claim)}{/if}
						</li>
						{#if p.mine}
							<li class="filed" role={sent === p.id ? 'status' : undefined}>
								{#if p.adds}{t('points.asView')}
								{:else if editing === p.id}
									<div class="places" role="group" aria-label={t('points.placeAs')}>
										{#each places(p) as to (JSON.stringify(to))}<button aria-pressed={same(to, p.place)} disabled={busy} onclick={() => (same(to, p.place) ? (editing = '') : place(p, to))}>{placed(point, to)}</button>{/each}
									</div>
								{:else}{t('points.placed', { x: placed(point, p.place) })}{#if writes}{' '}<button class="link" onclick={() => (editing = p.id)}>{t('points.change')}</button>{/if}{/if}
							</li>
						{/if}
					{/each}
				</ol>
			{/if}

			{#if choice && (next.length || !writes || open.length > 1)}<button class="primary go" onclick={() => (next.length ? show(next[0].id) : finish())}>{t(next.length ? 'points.next' : 'points.finish')}</button>{/if}
			{/if}
			{#if next.length || taken.length || settled.length}
				<nav aria-label={t('points.others')}>
					{#if next.length}<small>{t('points.then')}</small>{/if}
					{#each next as p (p.id)}{@render goTo(p)}{/each}
					{#if others(taken).length}
						<details>
							<summary>{t('points.seen', { n: others(taken).length })}</summary>
							{#each others(taken) as p (p.id)}{@render goTo(p)}{/each}
						</details>
					{/if}
					{#if settled.length}
						<details>
							<summary><span class="tick" aria-hidden="true">✓</span> {t(settled.some((p) => p.kind === 'ISSUE') ? 'points.together' : 'points.settledCount', { n: settled.length })}</summary>
							{#each settled as p (p.id)}{@render goTo(p)}{/each}
						</details>
					{/if}
				</nav>
			{/if}
		{/if}

		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if writes && (news || finished && !inOrder) && !reply}<!-- what is new comes first: one answers it there, or goes on to the points -->
		{:else if writes}
			<form class="say" onsubmit={(e) => { e.preventDefault(); send(); }}>
				{#if reply}<small>{t(reply.limits ? 'points.limiting' : 'points.objecting', { x: by(reply.claim) })} <button type="button" class="link" onclick={() => (reply = null)}>{t('common.cancel')}</button></small>{/if}
				<textarea bind:this={box} bind:value={text} rows="1" maxlength="1000" aria-label={t('points.message')} onkeydown={keys}
					placeholder={t(inOrder ? 'points.message' : reply || chosen ? 'points.sayWhy' : 'points.sayAnything')}></textarea>
				<button class="primary send" aria-label={t('common.submit')} disabled={busy || !text.trim()}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20V5M5 12l7-7 7 7" /></svg></button>
			</form>
		{:else if !signedIn && !closed}
			<p class="card">{t('debate.needIdentity')}{#if session.mode === 'oidc'}{' '}<a href={loginHref()} data-sveltekit-reload>{t('layout.signIn')}</a>{/if}</p>
		{:else if closed === 'models'}
			<p class="card">{t('points.modelsOnly')}{#if debate.can_set}{' '}<a href="/debates/{id}/settings">{t('points.openIt')}</a>{/if}</p>
		{/if}
	</div>
{/if}

<style>
	.points { display: grid; gap: 14px; max-width: 820px; margin: 0 auto; }
	h2, p { margin: 0; }
	h2 { font-size: clamp(1.35rem, 3vw, 1.75rem); line-height: 1.25; letter-spacing: -.015em; text-wrap: balance; overflow-wrap: anywhere; }
	h2:focus { outline: none; }
	small { font-size: .92rem; }
	.dim, .prog small, nav small { color: var(--ink-3); }
	.points :global(.card) { margin: 0; }
	button { min-height: 44px; border-radius: 10px; border-color: var(--field); font-size: 1rem; }
	.link { padding: 0 2px; border: none; background: none; text-decoration: underline; text-underline-offset: 3px; }
	.link[aria-pressed='true']:not(.order) { font-weight: 700; }
	.row { display: flex; flex-wrap: wrap; gap: 10px 20px; align-items: center; }
	.order { margin-left: auto; }
	.prog { flex: 1 1 12rem; display: grid; gap: 6px; }
	.prog div { display: flex; gap: 5px; }
	.prog i { flex: 1; height: 6px; border-radius: 3px; background: var(--rule); }
	.prog i.on { background: var(--ok); }
	.tick { color: var(--ok); font-weight: 700; }

	.views { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr)); gap: 12px; }
	.view { display: flex; flex-direction: column; gap: 6px; align-items: stretch; padding: 14px 16px 16px; border: none; border-radius: 14px; background: var(--camp); color: var(--claim-ink); text-align: left; line-height: 1.4; white-space: normal; overflow-wrap: anywhere; }
	.view strong { font-size: 1.15rem; line-height: 1.3; }
	.view[aria-pressed='true'] { box-shadow: inset 0 0 0 3px var(--claim-ink), 0 0 0 2px var(--ink); }
	.view.off { opacity: .65; }
	.view:disabled { cursor: progress; }
	.stand { font-weight: 600; }
	.instead { margin-top: 4px; }
	.instead small { display: block; }
	.none { display: flex; flex-wrap: wrap; gap: 4px 24px; }
	.add, .said { display: grid; gap: 12px; }
	.add label { font-size: 1rem; }
	.dot { display: inline-block; width: 10px; height: 10px; margin-right: 6px; border-radius: 50%; background: var(--camp, var(--field)); }
	.said p, .posts p { white-space: pre-line; overflow-wrap: anywhere; }

	.posts { display: flex; flex-direction: column; gap: 10px; margin: 0; padding: 0; list-style: none; }
	.posts li { display: grid; gap: 8px; align-self: flex-start; max-width: min(92%, 36rem); padding: 10px 14px; border-radius: 16px 16px 16px 4px; background: var(--surface); }
	.posts small { font-weight: 600; }
	.posts li.mine { align-self: flex-end; border-radius: 16px 16px 4px 16px; background: var(--ink); color: var(--paper); }
	.posts li.filed { display: block; align-self: flex-end; margin-top: -6px; padding: 0; background: none; color: var(--ink-3); font-size: .95rem; text-align: right; }
	.posts q { padding: 6px 10px; border-radius: 8px; quotes: none; background: var(--paper); color: var(--ink-3); font-size: .92rem; overflow-wrap: anywhere; }
	.places { display: flex; flex-wrap: wrap; gap: 6px; justify-content: flex-end; }
	.places button { white-space: normal; background: transparent; }
	.places [aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }

	.go { justify-self: start; padding-inline: 24px; }
	nav { display: grid; gap: 4px; padding-top: 12px; border-top: 1px solid var(--rule); }
	nav button { padding: 8px 0; border: none; background: none; text-align: left; white-space: normal; overflow-wrap: anywhere; }
	nav button:hover { text-decoration: underline; text-underline-offset: 3px; }
	summary { display: list-item; min-height: 44px; padding: 10px 0; cursor: pointer; }

	.say { position: sticky; bottom: 0; z-index: 2; display: flex; flex-wrap: wrap; gap: 6px 8px; align-items: end; padding: 10px 0 12px; border-top: 1px solid var(--rule); background: var(--paper); }
	.say small { flex: 1 0 100%; }
	.say small .link { min-height: 32px; font-size: inherit; }
	.say textarea { flex: 1; min-height: 44px; max-height: 9rem; padding: 9px 16px; border-radius: 22px; resize: none; font-size: 1rem; field-sizing: content; }
	.send { flex: none; width: 44px; padding: 0; border-radius: 50%; }
	.send svg { display: block; width: 20px; margin: auto; fill: none; stroke: currentColor; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
</style>
