<script lang="ts">
	// The arguments of a debate, one point at a time. On the left, the way from the thesis to
	// the point being read; on the right, every point of the debate as a tree to choose from.
	import { onMount, tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { api, errorMessage } from '$lib/api';
	import { inOrder, isObjection, pathTo, typeOf, type Argument, type Point, type Reading } from '$lib/argumentTree';
	import { colourOf, isChanged, PRESETS, resetColours, setColour, tint, TYPES } from '$lib/typeColours.svelte';
	import { t, tOr } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Standing } from '$lib/types';
	import ArgumentTree from './ArgumentTree.svelte';
	import BreakdownReview from './BreakdownReview.svelte';
	import ClaimArrow from './ClaimArrow.svelte';
	import ContributionEditor from './ContributionEditor.svelte';
	import PointDot from './PointDot.svelte';

	/** Keyed by debate: another debate is another reading. */
	let { debateId, reading, standing, onquestions, onchange }: {
		debateId: string; reading: Reading; standing: Standing | null; onquestions: () => void;
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	const all = $derived(inOrder([...reading.theses, ...reading.loose]));
	const order = $derived(all.filter((p) => !p.elsewhere));
	const points = $derived(new Map(order.map((p) => [p.id, p])));

	// ---- Where the reader is, kept in the address so that a link opens a point.
	let at = $state(new URL(location.href).searchParams.get('point') ?? '');
	const current = $derived(points.get(at) ?? order[0]);
	const way = $derived(current ? pathTo(current) : []);
	let here = $state<HTMLElement | null>(null);
	let trail = $state<string[]>([]);
	let kept = $state(0); // boxes already on screen: only the others are drawn in

	async function show(id: string, focus = false) {
		const before = new Set(way.map((p) => p.key));
		at = id;
		failed = '';
		replying = reviewing = null;
		told = '';
		kept = way.filter((p) => before.has(p.key)).length;
		const url = new URL(location.href);
		url.searchParams.set('point', id);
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
		if (p.id === current.id) return;
		trail.push(current.id);
		show(p.id, focus);
	}
	function back() {
		const id = trail.pop();
		if (id) show(id);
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
		show(order[0].id);
	}

	// ---- Below the current point: each argument with what is said against its reasoning,
	// then the objections to the claim itself.
	interface Group { key: string; argument?: Argument; points: Point[] }
	const groups = $derived.by(() => {
		const out: Group[] = [];
		for (const p of current?.children ?? []) {
			const of = p.argument?.id ?? '';
			if (out.at(-1)?.key !== of) out.push({ key: of, argument: p.argument, points: [] });
			out.at(-1)!.points.push(p);
		}
		return out;
	});
	/** The type its points share or, when they differ, that of the argument: the others say theirs. */
	function typeFor(g: Group): string {
		const own = new Set(g.points.filter((p) => p.link === 'supports').map(typeOf));
		return own.size === 1 ? [...own][0] : (g.argument?.scheme ?? '');
	}

	const types = $derived([...new Set(all.map(typeOf).filter(Boolean))]);
	const typeName = (type: string) => (type === 'objection' ? t('steps.objection') : tOr(`scheme.${type}`, type));
	const role = (p: Point) => (typeOf(p) ? typeName(typeOf(p)) : p.link ? '' : p.answer ? t('steps.possibleAnswer') : p.children.length ? t('steps.thesis') : t('steps.loose'));

	// ---- A point can be given another type than its argument, for every reader: by who proposed
	// the argument and by those who may review it.
	const canType = (p: Point) =>
		p.link === 'supports' && !!session.user && (session.user.id === p.argument!.by || (session.user.capabilities?.review ?? true));
	let failed = $state('');
	async function setType(p: Point, list: HTMLSelectElement) {
		failed = '';
		try {
			await api.setPremiseScheme(p.argument!.id, p.id, list.value);
			onchange();
		} catch (e) {
			list.value = typeOf(p);
			failed = errorMessage(e);
		}
	}

	// ---- Answering the current point, without leaving it.
	const asked = new URL(location.href);
	let replying = $state(asked.searchParams.has('reply') && session.handle ? asked.searchParams.get('point') : null);
	let reviewing = $state<{ post: string; job?: string } | null>(null);
	let told = $state('');
	const choices = $derived(reading.theses.filter((p) => p.answer).map((p) => ({ id: p.id, text: p.text })));
	if (asked.searchParams.has('reply')) {
		asked.searchParams.delete('reply');
		history.replaceState(history.state, '', asked);
	}
	function reply() {
		told = '';
		reviewing = null;
		replying = current.id;
	}
	function posted(post: string, job?: string) {
		replying = null;
		if (job) reviewing = { post, job };
		else told = t('reply.posted');
		onchange();
	}

	const MARK: Record<string, 'mark.stands' | 'mark.fails' | 'mark.undecided'> = {
		ACCEPTED: 'mark.stands', REJECTED: 'mark.fails', UNDECIDED: 'mark.undecided'
	};
	const mark = $derived(current && MARK[standing?.statuses[current.id] ?? '']);
</script>

{#snippet swatch(type: string)}
	<input type="color" list="type-colours" value={colourOf(type)} aria-label={t('steps.changeColour', { type: typeName(type) })}
		title={t('steps.changeColour', { type: typeName(type) })} oninput={(e) => setColour(type, e.currentTarget.value)} />
{/snippet}
{#snippet colour(type: string)}
	<label class="colour">{@render swatch(type)}<span aria-hidden="true">{typeName(type)}</span></label>
{/snippet}
{#snippet chooser(p: Point)}
	<span class="chooser">
		<select value={typeOf(p)} aria-label={t('steps.changeType')} title={t('steps.changeType')} onchange={(e) => setType(p, e.currentTarget)}>
			{#each TYPES as type}<option value={type} style={tint(type)}>{typeName(type)}</option>{/each}
		</select>
	</span>
{/snippet}

{#if !current && !reading.discarded.length}
	<div class="none">
		<p><strong>{t('map.noArgs')}</strong></p>
		<p class="muted">{t('map.noArgsHint')}</p>
	</div>
{:else if current}
	<section class="reading" aria-label={t('steps.title')} bind:this={top}>
		<div class="bar">
			<button class="big" onclick={back} disabled={!trail.length}>{t('steps.back')}</button>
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
									<strong>{t(`steps.${p.link}`)}</strong>{#if p.link === 'supports' && p.argument!.size > 1}, {t('steps.withOthers', { n: p.argument!.size - 1 })}{/if}{#if p.question}{' : '}{p.question}{/if}
								</ClaimArrow>
							</div>
						{/if}
						{#if p === current}
							<div class="claim-box now" class:thesis={!p.link} style={tint(typeOf(p))} tabindex="-1" bind:this={here}>
								{#if canType(p)}<span class="colour">{@render swatch(typeOf(p))}{@render chooser(p)}</span>
								{:else if typeOf(p)}{@render colour(typeOf(p))}
								{:else}<span class="type">{role(p)}</span>{/if}
								<p>{p.text}</p>
							</div>
							{#if failed}<p class="error" role="alert">{failed}</p>{/if}
							<p class="facts">
								{#if mark && p.children.length}<span>{t(mark)}</span>{/if}
								{#if p.pending}<span class="pending">{t('map.awaitingReview')}</span>{/if}
								{#if session.handle && !replying && !reviewing}<button class="linkish" onclick={reply}>{t('reply.button')}</button>{/if}
								<a href={`/statements/${p.id}`}>{p.sources ? t('steps.sources', { n: p.sources }) : t('steps.noSource')}</a>
							</p>
							{#if replying === p.id}
								<div class="answering">
									<ContributionEditor {debateId} to={{ statement_id: p.id, text: p.text }} onposted={posted} onclose={() => (replying = null)} />
								</div>
							{:else if reviewing}
								<div class="answering">
									<BreakdownReview contributionId={reviewing.post} jobId={reviewing.job} {choices} onclose={() => (reviewing = null)}
										onpublished={(point) => { reviewing = null; told = t(point ? 'bd.published' : 'bd.nonePublished'); onchange(); }} />
								</div>
							{:else if told}<p class="told" role="status">{told}</p>{/if}
						{:else}
							<button class="claim-box" class:thesis={!p.link} style={tint(typeOf(p))} onclick={() => go(p, true)}>
								<span class="type">{role(p)}</span>{p.text}
							</button>
						{/if}
					</li>
				{/each}
			</ol>

			{#if groups.length}
				<h2>{t('steps.continue')}</h2>
				{#each groups as g (g.key)}
					{@const type = typeFor(g)}
					<div class="group">
						{#if g.argument}
							<p class="head">
								<strong>{t(g.argument.size > 1 ? 'steps.together' : 'steps.supports')}</strong><span class="scheme">{typeName(type)}</span>
								{#if g.argument.pending}<span class="pending">{t('map.awaitingReview')}</span>{/if}
								{#if g.argument.openQuestions}<button class="linkish" onclick={onquestions}>{t('count.openQuestions', { n: g.argument.openQuestions })}</button>{/if}
							</p>
						{/if}
						{#each g.points as p (p.key)}
							<button class="next" style={tint(typeOf(p))} onclick={() => go(p, true)}>
								<PointDot type={typeOf(p)} square={isObjection(p)} read={read.has(p.id)} />
								<span>
									{#if p.link !== 'supports'}<strong class="verb">{t(`steps.${p.link!}`)}</strong>{/if}
									{p.text}
									{#if p.pending && !g.argument?.pending}<span class="pending">{t('map.awaitingReview')}</span>{/if}
								</span>
							</button>
							<!-- A point developed elsewhere opens there: its type in this argument is changed here. -->
							{#if p.link === 'supports' && (typeOf(p) !== type || (p.elsewhere && canType(p)))}
								<p class="own">{#if canType(p)}{@render chooser(p)}{:else}{typeName(typeOf(p))}{/if}</p>
							{/if}
						{/each}
					</div>
				{/each}
			{:else if current.link}
				<p class="end">{t('steps.end')}</p>
			{/if}
		</div>

		<div class="right">
			<ArgumentTree theses={reading.theses} loose={reading.loose} {current} {read} onpick={(p) => go(points.get(p.id) ?? p)} />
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

{#if reading.discarded.length}
	<details class="aside">
		<summary>{t('steps.discarded')} ({reading.discarded.length})</summary>
		<ul>
			{#each reading.discarded as d (d.id)}
				<li>
					<span class="muted">{t(`steps.discarded.${d.kind}`, { x: d.on.label })}</span>
					{#each d.points as p (p.id)}<a href={`/statements/${p.id}`}>{p.label}</a>{/each}
				</li>
			{/each}
		</ul>
	</details>
{/if}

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
	.answering { margin-top: 14px; }
	.answering > :global(form) { margin: 0; background: var(--paper); }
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

	.aside { margin-top: 16px; padding: 16px 22px; border-radius: 14px; background: var(--surface); }
	.aside summary { cursor: pointer; font-weight: 600; }
	.aside ul { list-style: none; margin: 12px 0 0; padding: 0; display: grid; gap: 12px; }
	.aside li .muted { display: block; font-size: .92rem; }
	.aside a { color: var(--ink); text-underline-offset: 3px; }
	.none { text-align: center; padding: 3rem 1.25rem; border-radius: 14px; background: var(--surface); }

	/* One column: the way first, then the tree; the buttons stay under the thumb. */
	@media (max-width: 900px) {
		.reading { display: flex; flex-direction: column; align-items: stretch; gap: 24px; padding-top: 20px; padding-bottom: 0; }
		.bar { order: 3; top: auto; bottom: 0; padding: 12px 0; border-top: 1px solid var(--rule); border-radius: 0 0 14px 14px; }
		.bar p { flex: 1; min-width: 0; margin: 0; font-size: .92rem; line-height: 1.3; }
		.big { padding: 0 18px; }
		.right { position: static; }
	}
</style>
