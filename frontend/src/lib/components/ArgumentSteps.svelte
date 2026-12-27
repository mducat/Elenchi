<script lang="ts">
	// The arguments of a debate, one point at a time. On the left, the way from the thesis to
	// the point being read; on the right, every point of the debate as a tree to choose from.
	import { onMount, tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { api, errorMessage } from '$lib/api';
	import { inOrder, isObjection, lookOf, looksOf, MANY, pathTo, saidIn, typeOf, type Argument, type Point, type Reading, type Wording } from '$lib/argumentTree';
	import { colourOf, isChanged, lookName, PRESETS, resetColours, setColour, tint, TYPES } from '$lib/typeColours.svelte';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { writer } from '$lib/writing.svelte';
	import type { ArgumentHint, ClaimElsewhere, Repeat, Standing } from '$lib/types';
	import { loadAcceptances } from '$lib/acceptances.svelte';
	import AcceptButton from './AcceptButton.svelte';
	import ArgumentTree from './ArgumentTree.svelte';
	import BreakdownReview from './BreakdownReview.svelte';
	import ClaimArrow from './ClaimArrow.svelte';
	import ContributionEditor from './ContributionEditor.svelte';
	import Elsewhere from './Elsewhere.svelte';
	import LinkElsewhere from './LinkElsewhere.svelte';
	import ObjectionTag from './ObjectionTag.svelte';
	import ObjectionType from './ObjectionType.svelte';
	import PointDot from './PointDot.svelte';
	import ReviseClaim from './ReviseClaim.svelte';
	import SameClaim from './SameClaim.svelte';
	import SetAside from './SetAside.svelte';
	import WithdrawPanel, { type Withdrawal } from './WithdrawPanel.svelte';

	/** Keyed by debate: another debate is another reading. */
	let { debateId, reading, standing, links = [], hints = [], questions = [], onquestions, onchange }: {
		debateId: string; reading: Reading; standing: Standing | null; onquestions: () => void;
		/** The claims that other debates have too. */
		links?: ClaimElsewhere[];
		/** What rules notice in its arguments. */
		hints?: ArgumentHint[];
		/** Every wording of the question, oldest first. */
		questions?: { number: number; text: string }[];
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	const all = $derived(inOrder([...reading.theses, ...reading.loose]));
	const order = $derived(all.filter((p) => !p.elsewhere));
	/** By the id a claim keeps when it is reworded, which can happen while somebody reads it. */
	const points = $derived(new Map(order.flatMap((p) => [p, ...p.wordings].map((w) => [w.first, p] as const))));

	// ---- Where the reader is, kept in the address so that a link opens a point.
	const asked = new URL(location.href);
	// svelte-ignore state_referenced_locally
	let at = $state(order.find((p) => saidIn(p, asked.searchParams.get('point') ?? ''))?.first ?? asked.searchParams.get('point') ?? '');
	const current = $derived(points.get(at) ?? order[0]);
	const known = $derived(links.filter((l) => points.get(l.canonical_id) === current));
	/** Each debate once, by the claim itself rather than by another that says the same. */
	const others = $derived([...known]
		.sort((a, b) => Number(b.canonical_id === current.first) - Number(a.canonical_id === current.first))
		.filter((l, i, all) => all.findIndex((x) => x.debate.id === l.debate.id) === i));
	const way = $derived(current ? pathTo(current) : []);
	let here = $state<HTMLElement | null>(null);
	let trail = $state<string[]>([]);
	let kept = $state(0); // boxes already on screen: only the others are drawn in

	async function show(first: string, focus = false) {
		const before = new Set(way.map((p) => p.key));
		at = first;
		failed = '';
		task = told = null;
		side = 'all';
		whole = false;
		kept = way.filter((p) => before.has(p.key)).length;
		const url = new URL(location.href);
		url.searchParams.set('point', first);
		history.replaceState(history.state, '', url);
		await tick();
		if (focus) here?.focus({ preventScroll: true });
		here?.scrollIntoView({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
	}
	// Opened from a link or from the overview, further down the page.
	let top = $state<HTMLElement | null>(null);
	onMount(() => {
		if (!at || !top || !here) return;
		if (top.getBoundingClientRect().top < 0) top.scrollIntoView();
		here.scrollIntoView({ block: 'nearest' });
	});
	function go(p: Point, focus = false) {
		if (p.first === current.first) return;
		trail.push(current.first);
		show(p.first, focus);
	}
	const behind = $derived(trail.filter((first) => points.has(first))); // what was withdrawn since is gone
	function back() {
		const first = behind.at(-1)!;
		trail = behind.slice(0, -1);
		show(first);
	}

	// ---- What has been read, kept in this browser.
	const key = () => `elenchi.read.${debateId}`;
	function before(): string[] {
		try {
			const ids = JSON.parse(localStorage.getItem(key()) ?? '[]');
			return Array.isArray(ids) ? ids : [];
		} catch {
			return [];
		}
	}
	const read = new SvelteSet<string>(before());
	$effect(() => {
		const seen = way.map((p) => p.id);
		untrack(() => {
			seen.forEach((id) => read.add(id));
			try {
				localStorage.setItem(key(), JSON.stringify([...read]));
			} catch {
				/* storage unavailable: until the page is left */
			}
		});
	});
	const unread = $derived(order.filter((p) => !read.has(p.id)));
	function next() {
		if (unread.length) {
			const i = order.indexOf(current);
			go(order.slice(i + 1).find((p) => !read.has(p.id)) ?? unread[0]);
			return;
		}
		read.clear();
		trail = [];
		show(order[0].first);
	}

	// ---- Below the current point: each argument with what is said against its reasoning,
	// then the objections to the claim itself.
	interface Group { key: string; argument?: Argument; points: Point[] }
	const groups = $derived.by(() => {
		const out: Group[] = [];
		for (const p of current?.children ?? []) {
			if (!out.length || out.at(-1)!.argument?.id !== p.argument?.id) out.push({ key: p.argument?.id ?? p.key, argument: p.argument, points: [] });
			out.at(-1)!.points.push(p);
		}
		return out;
	});
	// When there are many, the first ones only, and one side at a time if the reader wants to.
	const first = $derived(session.user?.settings?.list_length ?? 8);
	type Side = 'all' | 'for' | 'against';
	const many = $derived((current?.children.length ?? 0) > MANY);
	let side = $state<Side>('all');
	let whole = $state(false);
	/** An objection to an argument is shown with it. */
	const ON: Record<Side, (p: Point) => boolean> = { all: () => true, for: (p) => p.link === 'supports', against: isObjection };
	const sides = $derived((['all', 'for', 'against'] as const).map((s) => ({ s, n: current?.children.filter(ON[s]).length ?? 0 })));
	const listed = $derived(many ? groups.filter((g) => g.points.some(ON[side])) : groups);
	const shown = $derived(many && !whole ? listed.slice(0, first) : listed);
	/** The type its points share or, when they differ, that of the argument: the others say theirs. */
	function typeFor(g: Group): string {
		const own = new Set(g.points.filter((p) => p.link === 'supports').map(typeOf));
		return own.size === 1 ? [...own][0] : (g.argument?.scheme ?? '');
	}

	const types = $derived(looksOf(all));
	const role = (p: Point) => (lookOf(p) ? lookName(lookOf(p)) + (p.link || p.answer || p.children.length ? '' : `, ${t('steps.loose')}`) : '');

	// ---- A point can be given another type than its argument, for every reader: by who proposed
	// the argument and by those who may review it.
	const canType = (p: Point) =>
		p.link === 'supports' && !!writer.user && (gave(p) !== undefined || (writer.user.capabilities?.review ?? true));
	let failed = $state('');
	async function setType(p: Point, list: HTMLSelectElement) {
		failed = '';
		const { id, by, again } = p.argument!;
		// Each time the argument was proposed, as far as the reader may: they stay one argument.
		const times = [{ id, by }, ...again].filter((x) => mine(x.by) || (writer.user!.capabilities?.review ?? true));
		try {
			for (const x of times) await api.setPremiseScheme(x.id, p.id, list.value);
			onchange();
		} catch (e) {
			list.value = typeOf(p);
			failed = errorMessage(e);
		}
	}

	// ---- What the reader accepts, read again with the debate: a claim may have been reworded.
	$effect(() => {
		void reading;
		if (session.handle) loadAcceptances().catch(() => {}); // the buttons then show nothing as accepted
	});

	// ---- What the reader does about the current point, without leaving it.
	type Task = { do: 'reply' | 'reword' | 'withdraw' | 'link' | 'same' } | { do: 'check'; post: string; job: string };
	let task = $state<(Task & { on: string }) | null>(null);
	let told = $state<{ text: string; undo?: () => Promise<unknown> } | null>(null);
	function start(next: Task) {
		told = null;
		task = { ...next, on: current.first };
	}
	/** Leaves the form for the point it is about. */
	function close(text?: string) {
		task = null;
		told = text ? { text } : null;
		here?.focus({ preventScroll: true });
	}
	onMount(() => {
		if (!asked.searchParams.has('reply')) return;
		if (writer.handle && points.has(at)) start({ do: 'reply' });
		asked.searchParams.delete('reply');
		history.replaceState(history.state, '', asked);
	});
	// It can leave the debate meanwhile, or have left it since a link to it was made.
	$effect(() => {
		if (!at || !order.length || points.has(at)) return;
		untrack(() => {
			at = order[0].first;
			task = null;
			told = { text: t('steps.gone') };
		});
	});

	const choices = $derived(reading.theses.filter((p) => p.answer).map((p) => ({ id: p.id, text: p.text })));
	function posted(post: string, job?: string) {
		if (job) start({ do: 'check', post, job });
		else close(t('reply.posted'));
		onchange();
	}
	function done(text: string) {
		close(text);
		return onchange();
	}

	// ---- Correcting oneself: a claim is reworded or withdrawn by who made it, and an argument or
	// an objection withdrawn by who proposed it, from the point that makes it.
	const mine = (by?: string) => !!writer.user && writer.user.id === by;
	const link = (p: Point) => (p.link === 'supports' ? p.argument : p.objection);
	/** The argument the reader proposed with a point, among those that are read as one. */
	const gave = (p: Point) => (p.argument && [p.argument, ...p.argument.again].find((x) => mine(x.by)))?.id;
	/** What links the point to the one above, when it is the reader's. */
	const ownLink = (p: Point) => (p.link === 'supports' ? gave(p) : mine(p.objection?.by) ? p.objection!.id : undefined);
	/** What the point above said when this one was written, if it was reworded since. */
	const former = (p: Point) => (p.link === 'supports' ? p.argument!.former : isObjection(p) ? p.objection?.former : undefined);
	const short = (s: string) => (s.length > 90 ? s.slice(0, 89).trimEnd() + '…' : s);
	function withdrawals(p: Point): Withdrawal[] {
		const out: Withdrawal[] = [];
		if (mine(p.by)) out.push({ label: t('withdraw.claim'), effect: t('withdraw.claimEffect'), act: () => withdraw('statements', p.id, p) });
		const own = ownLink(p);
		if (own) {
			const x = short(p.parent!.text);
			out.push(p.link === 'supports'
				? { label: t('withdraw.argument'), effect: t('withdraw.argumentEffect', { n: p.argument!.size, x }), act: () => withdraw('inferences', own, p) }
				: { label: t('withdraw.objection'), effect: t('withdraw.objectionEffect', { x }), act: () => withdraw('conflicts', own, p) });
		}
		return out;
	}
	async function withdraw(kind: 'statements' | 'inferences' | 'conflicts', id: string, p: Point) {
		await api.withdraw(kind, id);
		const next = p.parent ?? order.find((x) => x !== p);
		if (next) await show(next.first, true);
		told = {
			text: t('withdraw.done'),
			undo: async () => {
				await api.putBack(kind, id);
				await onchange();
				show(p.first);
			}
		};
		await onchange();
	}
	// ---- Two claims that say the same thing are read as one point.
	async function same(r: Repeat, p: Point) {
		await onchange();
		if (r.status === 'VALIDATED') show(points.get(p.first)?.first ?? p.first);
		told = {
			text: t(r.status === 'VALIDATED' ? 'same.done' : 'same.proposed'),
			undo: async () => {
				await api.separateClaims(debateId, r.id);
				await onchange();
				show(p.first);
			}
		};
	}
	const canSeparate = (w: Wording, p: Point) =>
		!!writer.user && (mine(w.repeat.by) || mine(w.by) || mine(p.by) || (writer.user.capabilities?.review ?? true));
	async function separate(w: Wording) {
		await undo(async () => {
			await api.separateClaims(debateId, w.repeat.id);
			await onchange();
			told = { text: t('same.separated') };
		});
	}
	async function undo(work: () => Promise<unknown>) {
		failed = '';
		try {
			await work();
		} catch (e) {
			failed = errorMessage(e);
		}
	}

	const MARK: Record<string, 'mark.stands' | 'mark.fails' | 'mark.undecided'> = {
		ACCEPTED: 'mark.stands', REJECTED: 'mark.fails', UNDECIDED: 'mark.undecided'
	};
	const mark = $derived(current && MARK[standing?.statuses[current.id] ?? '']);
</script>

{#snippet swatch(type: string)}
	<input type="color" list="type-colours" value={colourOf(type)} aria-label={t('steps.changeColour', { type: lookName(type) })}
		title={t('steps.changeColour', { type: lookName(type) })} oninput={(e) => setColour(type, e.currentTarget.value)} />
{/snippet}
{#snippet colour(type: string)}
	<label class="colour">{@render swatch(type)}<span aria-hidden="true">{lookName(type)}</span></label>
{/snippet}
{#snippet chooser(p: Point)}
	<span class="chooser">
		<select value={typeOf(p)} aria-label={t('steps.changeType')} title={t('steps.changeType')} onchange={(e) => setType(p, e.currentTarget)}>
			{#each TYPES as type}<option value={type} style={tint(type)}>{lookName(type)}</option>{/each}
		</select>
	</span>
{/snippet}

{#if !current && !reading.aside.length}
	<div class="none">
		<p><strong>{t('map.noArgs')}</strong></p>
		<p class="muted">{t('map.noArgsHint')}</p>
	</div>
{:else if current}
	<section class="reading" aria-label={t('steps.title')} bind:this={top}>
		<div class="bar">
			<button class="big" onclick={back} disabled={!behind.length}>{t('steps.back')}</button>
			<button class="big primary" onclick={next}>{t(unread.length ? 'steps.next' : 'steps.again')}</button>
			<p role="status">{t('steps.progress', { n: order.length - unread.length, total: order.length })}</p>
		</div>

		<div class="left">
			<ol class="way">
				{#each way as p, i (p.key)}
					<li style:--wait={`${Math.max(0, i - kept) * 0.22}s`}>
						{#if p.link}
							<div class="up">
								<ClaimArrow dashed={isObjection(p)}>
									<strong>{t(p.assumed ? 'steps.assumedBy' : `steps.${p.link}`)}</strong>{#if p.link === 'supports' && p.argument!.size > 1}, {t('steps.withOthers', { n: p.argument!.size - 1 })}{/if}{#if p.question}{' : '}{p.question}{/if}
								</ClaimArrow>
							</div>
						{/if}
						{#if p === current}
							<div class="claim-box now" class:thesis={lookOf(p) === 'thesis'} style={tint(lookOf(p))} tabindex="-1" bind:this={here}>
								{#if canType(p)}<span class="colour">{@render swatch(typeOf(p))}{@render chooser(p)}</span>
								{:else if typeOf(p)}{@render colour(typeOf(p))}
								{:else}<span class="type">{role(p)}</span>{/if}
								<p>{p.text}</p>
							</div>
							{#if failed}<p class="error" role="alert">{failed}</p>{/if}
							{#if p.wordings.length}
								<div class="why">{t('steps.wordings')}
									<ul>
										{#each p.wordings as w (w.first)}
											<li><a href={`/statements/${w.id}`}>{w.text}</a>
												{#if w.repeat.toCheck}<span class="pending">{t('map.toCheck')}</span>{/if}
												{#if canSeparate(w, p)}<button class="linkish" title={t('same.separateHint')} onclick={() => separate(w)}>{t('same.separate')}</button>{/if}</li>
										{/each}
									</ul>
								</div>
							{/if}
							{#if p.objection?.reason}<p class="why">{t('steps.why', { x: p.objection.reason })}</p>{/if}
							{#if p.objection && (p.objection.type || p.objection.types.length || writer.handle)}
								{#key p.objection.id}<ObjectionType objection={p.objection} target={p.link === 'undercuts' ? p.argument?.by : p.parent?.by} reply={!!p.parent && isObjection(p.parent)} {onchange} />{/key}
							{/if}
							{#if former(p)}<p class="why">{t('reword.answeredTo', { x: former(p)! })}</p>{/if}
							{#if p.asked}<details class="why"><summary>{t('reword.before')}</summary>{questions.find((q) => q.number === p.asked)?.text}</details>{/if}
							{#if session.handle}<div class="accept"><AcceptButton kind="statements" id={p.id} first={p.first} /></div>{/if}
							<p class="facts">
								{#if mark && p.children.length}<span>{t(mark)}</span>{/if}
								{#if p.link === 'supports' && p.argument!.again.length}<span>{t('steps.given', { n: p.argument!.again.length + 1 })}</span>{/if}
								{#if p.pending}<span class="pending">{t('map.awaitingReview')}</span>{:else if link(p)?.toCheck}<span class="pending">{t('map.toCheck')}</span>{/if}
								{#if writer.handle && task?.on !== p.first}
									<button class="linkish" onclick={() => start({ do: 'reply' })}>{t('reply.button')}</button>
									{#if mine(p.by)}<button class="linkish" onclick={() => start({ do: 'reword' })}>{t('revise.button')}</button>{/if}
									<button class="linkish" onclick={() => start({ do: 'same' })}>{t('same.button')}</button>
									<button class="linkish" onclick={() => start({ do: 'link' })}>{t('links.do')}</button>
									{#if mine(p.by) || ownLink(p)}<button class="linkish" onclick={() => start({ do: 'withdraw' })}>{t('withdraw.button')}</button>{/if}
								{/if}
								<a href={`/statements/${p.id}`}>{p.sources ? t('steps.sources', { n: p.sources }) : t('steps.noSource')}</a>
							</p>
							{#if others.length}<div class="others"><Elsewhere links={others} onchange={onchange} /></div>{/if}
							{#if task?.on === p.first}
								<div class="task">
									{#if task.do === 'reply'}
										<ContributionEditor {debateId} to={{ statement_id: p.id, text: p.text }} onposted={posted} onclose={() => close()} />
									{:else if task.do === 'reword'}
										<ReviseClaim id={p.id} text={p.text} onrevised={() => done(t('revise.done'))} onclose={() => close()} />
									{:else if task.do === 'link'}
										<LinkElsewhere {debateId} id={p.id} text={p.text} {known} onlinked={() => done(t('links.done'))} onclose={() => close()} />
									{:else if task.do === 'same'}
										<SameClaim {debateId} point={p} points={order} onsaid={(r) => { close(); return same(r, p); }} onclose={() => close()} />
									{:else if task.do === 'withdraw'}
										<WithdrawPanel choices={withdrawals(p)} onclose={() => close()} />
									{:else if task.do === 'check'}
										<BreakdownReview contributionId={task.post} jobId={task.job} {choices} onclose={() => close()}
											onpublished={(what) => done(t(what))} />
									{/if}
								</div>
							{:else if told}
								<p class="told" role="status">{told.text} {#if told.undo}<button class="linkish" onclick={() => undo(told!.undo!)}>{t('withdraw.undo')}</button>{/if}</p>
							{/if}
						{:else}
							<button class="claim-box" class:thesis={lookOf(p) === 'thesis'} style={tint(lookOf(p))} onclick={() => go(p, true)}>
								<span class="type">{role(p)}</span>{p.text}
							</button>
						{/if}
					</li>
				{/each}
			</ol>

			{#if groups.length}
				<h2>{t('steps.continue')}</h2>
				{#if many}
					<div class="sides" role="group" aria-label={t('steps.sides')}>
						{#each sides as { s, n } (s)}
							<button aria-pressed={side === s} disabled={!n} onclick={() => { side = s; whole = false; }}>{t(`steps.side.${s}`)} <span>{n}</span></button>
						{/each}
					</div>
					<p class="note order">{t(session.user?.settings?.list_order === 'WRITTEN' ? 'steps.manyWritten' : 'steps.manyOrder')}</p>
				{/if}
				{#each shown as g (g.key)}
					{@const type = typeFor(g)}
					<div class="group">
						{#if g.argument}
							<p class="head">
								<strong>{t(g.argument.size > 1 ? 'steps.together' : 'steps.supports')}</strong><span class="scheme">{lookName(type)}</span>
								{#if g.argument.again.length}<span class="scheme">{t('steps.given', { n: g.argument.again.length + 1 })}</span>{/if}
								{#if g.argument.pending}<span class="pending">{t('map.awaitingReview')}</span>{/if}
								{#if g.argument.openQuestions}<button class="linkish" onclick={onquestions}>{t('count.openQuestions', { n: g.argument.openQuestions })}</button>{/if}
							</p>
						{/if}
						{#each hints.filter((h) => h.argument === g.argument?.id) as h (h.kind)}<p class="note">{t(`hint.${h.kind}`, { x: h.words })}</p>{/each}
						{#if g.argument && session.handle}<div class="accept"><AcceptButton kind="inferences" id={g.argument.id} /></div>{/if}
						{#each g.points as p (p.key)}
							<button class="next" style={tint(lookOf(p))} onclick={() => go(p, true)}>
								<PointDot type={lookOf(p)} square={isObjection(p)} read={read.has(p.id)} />
								<span>
									{#if p.objection?.type}<ObjectionTag type={p.objection.type} />{' '}{/if}
									{#if p.link !== 'supports' || p.assumed}<strong class="verb">{t(p.assumed ? 'steps.assumed' : `steps.${p.link!}`)}</strong>{/if}
									{p.text}
									{#if p.pending && !g.argument?.pending}<span class="pending">{t('map.awaitingReview')}</span>{/if}
								</span>
							</button>
							<!-- A point developed elsewhere opens there: its type in this argument is changed here. -->
							{#if p.link === 'supports' && (typeOf(p) !== type || (p.elsewhere && canType(p)))}
								<p class="own">{#if canType(p)}{@render chooser(p)}{:else}{lookName(typeOf(p))}{/if}</p>
							{/if}
						{/each}
					</div>
				{/each}
				{#if shown.length < listed.length}<button class="big" onclick={() => (whole = true)}>{t('steps.showAll', { n: sides.find((x) => x.s === side)!.n })}</button>{/if}
			{:else if current.link}
				<p class="end">{t('steps.end')}</p>
			{/if}
		</div>

		<div class="right">
			<ArgumentTree theses={reading.theses} loose={reading.loose} {current} {read} onpick={(p) => go(points.get(p.first) ?? p)} />
			<p class="note">{t('steps.key')}</p>
			{#if types.length}
				<h2>{t('steps.colours')}</h2>
				<p class="note">{t('steps.coloursHint')}</p>
				<div class="colours">{#each types as type (type)}{@render colour(type)}{/each}</div>
				{#if isChanged()}<button onclick={resetColours}>{t('steps.resetColours')}</button>{/if}
				<datalist id="type-colours">{#each PRESETS as c}<option value={c}></option>{/each}</datalist>
			{/if}
		</div>
	</section>
{/if}

<SetAside items={reading.aside} {onchange} />

<style>
	.reading {
		background: var(--surface); border-radius: 14px; padding: 0 clamp(20px, 3vw, 36px) clamp(20px, 3vw, 36px);
		display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr); gap: 8px 48px; align-items: start; scroll-margin-top: 140px;
	}
	/* Under the header of the site, which stays on screen too. */
	.bar {
		grid-column: 1 / -1; position: sticky; top: 61px; z-index: 3; display: flex; align-items: center; gap: 10px;
		padding: 18px 0 14px; background: var(--surface); border-radius: 14px;
	}
	.bar p { margin: 0 0 0 10px; color: var(--ink-3); }
	.big { font-size: 1.06rem; font-weight: 700; min-height: 48px; padding: 0 24px; }
	.big:not(.primary) { border: 2px solid var(--ink); background: transparent; }
	h2 { font-size: 1.06rem; margin: 28px 0 10px; }

	/* ---- The way from the thesis: each point under the one it bears on. */
	.way { list-style: none; margin: 0; padding: 0; }
	.claim-box { animation: rise .35s ease-out var(--wait) both; }
	.now { padding: 20px 22px; font-size: clamp(1.2rem, 1.7vw, 1.45rem); line-height: 1.32; font-weight: 600; scroll-margin: 160px 0 200px; }
	.now p { margin: 0; }
	.type { display: block; font-size: .85rem; line-height: 1.3; font-weight: 500; margin-bottom: 2px; }
	.type:empty { display: none; }
	.type::first-letter, .verb::first-letter, .head strong::first-letter, .facts span::first-letter { text-transform: uppercase; }
	.now .type { margin-bottom: 8px; font-size: 1rem; }
	.up { animation: from-below .4s cubic-bezier(.3, .7, .3, 1) var(--wait) both; }
	@keyframes from-below { from { clip-path: inset(100% 0 0 0); } }
	@keyframes rise { from { opacity: 0; transform: translateY(8px); } }
	@media (prefers-reduced-motion: reduce) { .claim-box, .up { animation: none; } }

	.facts { display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 12px 0 0; color: var(--ink-3); }
	.facts span { display: inline-block; }
	.facts .pending, .pending { color: var(--warn); }
	.facts .linkish { margin: 0; font-size: 1rem; font-weight: 600; }
	.why { margin: 12px 0 0; color: var(--ink-2); overflow-wrap: anywhere; }
	.why summary { cursor: pointer; }
	.why ul { display: grid; gap: 4px; margin: 4px 0 0; padding-left: 14px; border-left: 3px solid var(--accent); list-style: none; }
	.why li .linkish { margin-left: 8px; font-size: 1rem; font-weight: 600; }
	.now ~ .accept { margin-top: 14px; }
	.group .accept { margin: 6px 0 8px; }
	.others { margin-top: 16px; }
	.task { margin-top: 14px; }
	.task > :global(.card) { margin: 0; background: var(--paper); }
	.told { margin: 12px 0 0; padding: .6rem .9rem; border-radius: 10px; background: color-mix(in srgb, var(--ok) 12%, transparent); }

	/* ---- What to read from here. */
	.group { margin-bottom: 18px; }
	.head { display: flex; flex-wrap: wrap; gap: 2px 12px; align-items: baseline; margin: 0 0 2px; }
	.head strong, .verb { display: inline-block; }
	.scheme { color: var(--ink-3); }
	.linkish { border: none; background: none; padding: 0; margin-left: auto; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.next {
		display: flex; gap: 14px; align-items: flex-start; width: 100%; min-height: 44px; padding: 10px 12px; border: none; border-radius: 10px;
		background: transparent; text-align: left; font-size: 1.02rem; line-height: 1.4; overflow-wrap: anywhere;
	}
	.next > :global(.dot) { margin-top: 2px; }
	.next:hover, .next:focus-visible { background: var(--t); color: var(--t-ink); }
	.next:hover .pending, .next:focus-visible .pending { color: inherit; }
	.next .pending { font-size: .9rem; white-space: nowrap; }
	.own { margin: -8px 0 6px 46px; font-size: .92rem; color: var(--ink-3); }
	.end { margin: 28px 0 0; color: var(--ink-3); }

	.sides { display: flex; flex-wrap: wrap; gap: 8px; }
	.sides button { min-height: 44px; padding: 0 16px; border-radius: 999px; border-color: var(--field); background: transparent; font-size: 1rem; font-weight: 600; }
	.sides button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }
	.sides span { margin-left: 4px; font-weight: 400; }
	p.order { margin: 10px 0 18px; }

	/* ---- The whole debate. */
	.right { position: sticky; top: 150px; padding-top: 4px; }
	.note { margin: 14px 0 0; font-size: .92rem; color: var(--ink-3); }
	h2 + .note { margin: -8px 0 10px; }
	.colours { display: flex; flex-wrap: wrap; gap: 4px 20px; margin-bottom: 12px; }
	.colour { display: inline-flex; align-items: center; gap: 9px; min-height: 34px; margin: 0; font-size: 1rem; color: var(--ink); cursor: pointer; }
	.colour input { flex: none; width: 24px; height: 24px; padding: 0; border: 1.5px solid color-mix(in srgb, var(--ink) 60%, transparent); border-radius: 50%; background: none; cursor: pointer; overflow: hidden; }
	.colour input::-webkit-color-swatch-wrapper { padding: 0; }
	.colour input::-webkit-color-swatch { border: none; border-radius: 50%; }
	.colour input::-moz-color-swatch { border: none; border-radius: 50%; }
	.colour:hover span { text-decoration: underline; text-underline-offset: 3px; }
	.now .colour { min-height: 32px; margin-bottom: 10px; padding: 0 14px 0 6px; border-radius: 999px; background: rgb(255 255 255 / .62); color: var(--claim-ink); font-weight: 500; }
	.now .colour input { width: 20px; height: 20px; border-color: var(--claim-ink); }
	.now .colour:has(.chooser) { padding-right: 10px; }
	/* A list that reads as text, with a small arrow. */
	.chooser { display: inline-grid; align-items: center; margin-left: -6px; }
	.chooser::after {
		content: ''; grid-area: 1 / 1; justify-self: end; width: 7px; height: 7px; margin: 0 3px 4px 0; pointer-events: none;
		border: solid; border-width: 0 1.5px 1.5px 0; transform: rotate(45deg);
	}
	.chooser select {
		appearance: none; field-sizing: content; grid-area: 1 / 1; width: auto; padding: 3px 20px 3px 6px; border: none; border-radius: 4px;
		background: none; color: inherit; cursor: pointer;
	}
	.chooser select:hover { text-decoration: underline; text-underline-offset: 3px; }
	.chooser select:focus-visible { outline-offset: -1px; }
	.chooser option { background: var(--t); color: var(--t-ink); }

	.none { text-align: center; padding: 3rem 1.25rem; border-radius: 14px; background: var(--surface); }

	/* One column: the way first, then the tree; the buttons stay under the thumb. */
	@media (max-width: 900px) {
		.reading { display: flex; flex-direction: column; align-items: stretch; gap: 24px; padding-top: 20px; padding-bottom: 0; }
		.bar { order: 3; top: auto; bottom: 0; padding: 12px 0; border-top: 1px solid var(--rule); border-radius: 0 0 14px 14px; }
		.bar p { flex: 1; min-width: 0; margin: 0; font-size: .92rem; line-height: 1.3; }
		.big { padding: 0 clamp(12px, 3.4vw, 18px); }
		.right { position: static; }
	}
</style>
