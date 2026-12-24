<script lang="ts">
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import type { AnalysisPreview } from '$lib/types';
	import { keepDraft } from '$lib/draft';
	import { i18n, t } from '$lib/i18n.svelte';

	let { onstart }: {
		/** No debate talks about the text: start one with it (empty for the example). */
		onstart: (text: string) => void;
	} = $props();

	const MAX = 1500; // same limit as the API
	/** Text typed by the visitor; the example until then. */
	let own = $state<string | null>(null);
	const text = $derived(own ?? t('home.example'));
	let editing = $state(false);
	let draft = $state('');

	let read = $state<{ text: string; language: string; data: AnalysisPreview } | null>(null);
	let error = $state('');
	$effect(() => {
		const asked = { text, language: i18n.locale };
		let current = true;
		error = '';
		read = null;
		api.previewAnalysis(asked.text, asked.language)
			.then((data) => {
				if (!current) return;
				read = { ...asked, data };
				show(2);
			})
			.catch((e) => current && (error = errorMessage(e)));
		return () => (current = false);
	});

	// ---- Steps. Every press plays the arrows again; going from 2 to 3 only draws the new ones.
	const STEPS = ['home.cut', 'home.link', 'home.match'] as const;
	let step = $state(2);
	let run = $state(0);
	let linksStay = $state(false);
	function show(next: number, from = -1) {
		linksStay = next === 2 && from === 1;
		step = next;
		run++;
	}

	// ---- The text, cut into claims, the words that link them, and the rest.
	type Piece = { text: string; claim?: number; cue?: boolean };
	const pieces = $derived.by((): Piece[] => {
		if (!read || error) return [{ text }];
		const chars = [...read.text];
		const cues = new Set(read.data.links.map((l) => l.cue.toLowerCase()).filter(Boolean));
		const out: Piece[] = [];
		const between = (s: string) => {
			const words = [...cues].map((c) => c.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).sort((a, b) => b.length - a.length);
			const parts = words.length ? s.split(new RegExp(`(?<!\\p{L})(${words.join('|')})(?!\\p{L})`, 'iu')) : [s];
			for (const p of parts) if (p) out.push({ text: p, cue: cues.has(p.toLowerCase()) });
		};
		let at = 0;
		read.data.claims.forEach((c, claim) => {
			if (c.start < at) return;
			between(chars.slice(at, c.start).join(''));
			out.push({ text: chars.slice(c.start, c.end).join(''), claim });
			at = c.end;
		});
		between(chars.slice(at).join(''));
		return out;
	});

	// ---- One row per link, with what a debate already says at the end of it.
	type Match = AnalysisPreview['matches'][number];
	interface Row { left: number; link?: { kind: 'support' | 'objection'; back: boolean }; right?: number; match?: Match }
	const rows = $derived.by((): Row[] => {
		if (!read) return [];
		const { claims, links, matches } = read.data;
		const left = new Map(matches.map((m) => [m.claim, m]));
		const take = (claim: number) => {
			const m = left.get(claim);
			left.delete(claim);
			return m;
		};
		const drawn = new Set<number>();
		const out: Row[] = [];
		for (const l of links) {
			for (const from of l.from) {
				// The arrow starts at the reason or the objection. A claim found in a debate goes on
				// the right, next to it; otherwise reasons read forwards and objections backwards.
				const back = left.has(from) !== left.has(l.to) ? left.has(from) : l.kind === 'objection';
				const right = back ? from : l.to;
				out.push({ left: back ? l.to : from, link: { kind: l.kind, back }, right, match: take(right) });
				drawn.add(from).add(l.to);
			}
		}
		claims.forEach((_, i) => {
			if (!drawn.has(i) || left.has(i)) out.push({ left: i, match: take(i) });
		});
		return out;
	});

	function edit() {
		draft = own ?? '';
		editing = true;
	}
	function analyse(e: SubmitEvent) {
		e.preventDefault();
		if (!draft.trim()) return;
		own = draft.trim();
		editing = false;
	}
	function write(debate: string) {
		keepDraft(own ?? ''); // never the example: nobody means to publish it
		goto(`/debates/${debate}?tab=discussion&write=1`);
	}
	const focus = (el: HTMLElement) => el.focus();
</script>

{#snippet box(claim: number)}
	<div class="box" style:background={`var(--claim-${claim % 4})`}>{read!.data.claims[claim].text}</div>
{/snippet}
{#snippet arrow(label: string, spoken: string, head: 'start' | 'end' | 'none', kind: string, shown: boolean, late: boolean, still: boolean)}
	<div class="link {kind}" class:off={!shown} class:late class:still>
		<span class="word"><span aria-hidden="true">{label}</span><span class="visually-hidden">{spoken}</span></span>
		<span class="line {head}" aria-hidden="true">
			{#if head !== 'none'}<svg viewBox="0 0 14 16"><path d={head === 'end' ? 'M0 0 14 8 0 16z' : 'M14 0 0 8 14 16z'} /></svg>{/if}
		</span>
	</div>
{/snippet}

<section class="workshop" aria-label={t('home.steps')}>
	{#if editing}
		<form class="edit" onsubmit={analyse}>
			<label for="own">{t('home.yourText')}</label>
			<textarea id="own" bind:value={draft} maxlength={MAX} required placeholder={t('home.example')} use:focus></textarea>
			<div class="row">
				<button class="primary big" type="submit">{t('home.analyse')}</button>
				<button class="big" type="button" onclick={() => (editing = false)}>{t('home.cancel')}</button>
			</div>
		</form>
	{:else}
		<div class="source">
			<p class="text">{#each pieces as p}{#if p.claim !== undefined}<mark style:background={`var(--claim-${p.claim % 4})`}>{p.text}</mark>{:else if p.cue}<strong>{p.text}</strong>{:else}<span>{p.text}</span>{/if}{/each}</p>
			<button onclick={edit}>{t('home.edit')}</button>
		</div>
	{/if}

	<div class="steps" role="group" aria-label={t('home.steps')}>
		{#each STEPS as key, i}
			<button aria-pressed={step === i} onclick={() => show(i, step)}>{t(key)}</button>
		{/each}
	</div>

	{#if error}
		<p class="error" role="alert">{error}</p>
	{:else if read && !rows.length}
		<p class="note">{t('home.nothing')}</p>
	{:else if read}
		{#key run}
			<ul class="rows">
				{#each rows as r}
					<li>
						{@render box(r.left)}
						{#if r.link && r.right !== undefined}
							{@render arrow(t(`home.${r.link.kind}`), t(r.link.back ? (r.link.kind === 'support' ? 'home.supported' : 'home.objected') : `home.${r.link.kind}`),
								r.link.back ? 'start' : 'end', r.link.kind, step > 0, false, linksStay)}
							{@render box(r.right)}
						{/if}
						{#if r.match}
							{@const verdict = t(`home.verdict.${r.match.verdict}`)}
							{@render arrow(verdict, verdict, 'none', 'match', step > 1, !linksStay, false)}
							<a class="box known" class:off={step < 2} class:late={!linksStay} href={`/statements/${r.match.statement_id}`}>
								<span class="where">{t('home.already')}</span>{r.match.text}
							</a>
						{/if}
					</li>
				{/each}
			</ul>
		{/key}
	{:else}
		<div role="status" aria-busy="true">
			<span class="visually-hidden">{t('common.loading')}</span>
			<ul class="rows" aria-hidden="true">
				{#each Array(3) as _}
					<li><span class="box sk"></span><span class="wire sk"></span><span class="box sk"></span><span class="wire sk"></span><span class="box sk"></span></li>
				{/each}
			</ul>
		</div>
	{/if}

	{#if read && rows.length && !error}
		<div class="end">
			<p class="note">
				{#if read.data.debate}
					{t('home.closest')} <a href={`/debates/${read.data.debate.id}`}>{read.data.debate.title}</a>.
				{:else}
					{t(read.language === 'fr' ? 'home.noMatch' : 'home.frenchOnly')}
				{/if}
				{t('home.validate')}
			</p>
			{#if read.data.debate}
				{@const debate = read.data.debate.id}
				<button class="primary big" onclick={() => write(debate)}>{t('home.write')}</button>
			{:else}
				<button class="primary big" onclick={() => onstart(own ?? '')}>{t('home.start')}</button>
			{/if}
		</div>
	{/if}
</section>

<style>
	.workshop { background: var(--surface); border-radius: 14px; padding: clamp(20px, 3vw, 36px); display: flex; flex-direction: column; gap: 28px; }
	.source { display: flex; flex-direction: column; align-items: flex-start; gap: 14px; }
	.text { margin: 0; font-size: clamp(1.3rem, 2.3vw, 1.75rem); line-height: 1.75; overflow-wrap: anywhere; }
	.text mark { color: var(--claim-ink); padding: 3px 7px; border-radius: 5px; box-decoration-break: clone; -webkit-box-decoration-break: clone; }
	.text strong { border-bottom: 3px solid var(--ink); }
	.text span { color: var(--ink-3); }
	.edit label { font-size: 1rem; font-weight: 600; color: var(--ink); margin-bottom: .4rem; }
	.edit textarea { font-size: 1.25rem; line-height: 1.6; min-height: 9rem; margin-bottom: .8rem; }
	.big { font-size: 1.1rem; font-weight: 700; min-height: 52px; padding: 0 26px; }

	.steps { display: flex; flex-wrap: wrap; gap: 8px; }
	.steps button { flex: 1 1 200px; text-align: left; font-size: 1.1rem; font-weight: 700; min-height: 54px; padding: 0 18px; border: none; background: var(--paper); }
	.steps button[aria-pressed='true'] { background: var(--ink); color: var(--surface); }

	.rows { list-style: none; margin: 0; padding: 8px 0; display: flex; flex-direction: column; gap: 28px; }
	.rows li { display: grid; grid-template-columns: minmax(0, 1fr) 158px minmax(0, 1fr) 158px minmax(0, 1fr); gap: 12px; align-items: center; }
	.box {
		min-height: 104px; display: flex; flex-direction: column; justify-content: center; padding: 16px 18px; border-radius: 10px;
		color: var(--claim-ink); font-size: 1.18rem; line-height: 1.35; font-weight: 600; overflow-wrap: anywhere;
	}
	.known { border: 2px dashed var(--ink-3); color: var(--ink); font-size: 1.06rem; font-weight: 400; text-decoration: none; }
	.known { animation: fade .4s ease-out .35s both; }
	.known.late { animation-delay: 1.1s; }
	.known:hover { border-style: solid; }
	.where { font-size: .875rem; color: var(--ink-3); margin-bottom: 3px; }
	.off { visibility: hidden; }
	.wire { height: 3px; }

	/* Arrows are drawn from the claim that supports or objects. */
	.link { --wait: .1s; display: flex; flex-direction: column; gap: 6px; text-align: center; }
	.link.late { --wait: .85s; }
	.word { font-weight: 700; line-height: 1.25; animation: fade .4s ease-out calc(var(--wait) + .25s) both; }
	.line { position: relative; display: block; height: 16px; animation: from-left .65s cubic-bezier(.3, .7, .3, 1) var(--wait) both; }
	.line.start { animation-name: from-right; }
	.line::before { content: ''; position: absolute; inset: 6.5px 0 auto; border-top: 3px solid var(--ink); }
	.objection .line::before { border-top-style: dashed; }
	.line.end::before { right: 6px; }
	.line.start::before { left: 6px; }
	.line svg { position: absolute; top: 0; width: 14px; height: 16px; fill: var(--ink); }
	.line.end svg { right: 0; }
	.line.start svg { left: 0; }
	.still .word, .still .line { animation: none; }
	@keyframes from-left { from { clip-path: inset(0 100% 0 0); } }
	@keyframes from-right { from { clip-path: inset(0 0 0 100%); } }
	@keyframes fade { from { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) { .word, .line, .known { animation: none; } }

	.end { display: flex; flex-wrap: wrap; gap: 16px 24px; align-items: center; justify-content: space-between; }
	.note { margin: 0; flex: 1 1 320px; font-size: 1.06rem; color: var(--ink-3); }

	/* One claim above the other: the arrows turn with them. */
	@media (max-width: 900px) {
		.rows li { display: flex; flex-direction: column; align-items: stretch; }
		.box { min-height: 0; }
		.box.sk { min-height: 4rem; }
		.wire { width: 3px; height: 32px; margin-left: 26px; }
		.link { flex-direction: row-reverse; justify-content: flex-end; align-items: center; gap: 0; height: 56px; text-align: left; }
		.line { width: 56px; flex: none; transform: rotate(90deg); }
		.off { display: none; }
	}
</style>
