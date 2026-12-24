<script lang="ts">
	// What was read in a post, for its author: published in one click when it is right, and only
	// what is wrong is touched. Once the post was edited, only what changes.
	import { onMount, tick } from 'svelte';
	import { api, errorMessage, waitForJob } from '$lib/api';
	import { ANSWERED, awaits, changeAbout, changes, inDebate, linksFrom, needsSide, readBreakdown, relink, saysIt, sideOf, takeSide, takesSide, toPublish, type Breakdown, type ReadClaim, type ReadLink } from '$lib/breakdown';
	import { t, tOr, type MessageKey } from '$lib/i18n.svelte';
	import type { ClaimRef, Side, StatementKind } from '$lib/types';
	import PointDot from './PointDot.svelte';
	import Skeleton from './Skeleton.svelte';

	/** Keyed by post. */
	let { contributionId, edited = false, jobId, choices, onpublished, onclose }: {
		contributionId: string;
		/** Read again: nothing to say when nothing changes. */
		edited?: boolean;
		/** While the post is being read. */
		jobId?: string;
		/** Claims of the debate it may be about: those of the post it answers, the answers to the question. */
		choices: ClaimRef[];
		/** With what it did, and the claim to look at in the debate if anything was published. */
		onpublished: (done: MessageKey, point?: string) => unknown;
		onclose: () => void;
	} = $props();

	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];
	let b = $state<Breakdown | null>(null);
	let nothing = $state(false); // to decide
	let sided = $state(false); // asked to say, or to check, the side
	let error = $state('');
	let editing = $state(''); // the claim being corrected
	let choosing = $state(false); // what the post is about
	let neither = $state(false); // told to take no side
	let unsaid = $state(false); // asked to publish without saying the side

	// Read once: the debate reloads around it when others write, and corrections must stay.
	onMount(async () => {
		try {
			if (jobId) await waitForJob(jobId);
			const read = readBreakdown(await api.suggestions(contributionId));
			nothing = !awaits(read);
			if (nothing && edited) return onpublished('bd.unchanged');
			sided = !inDebate(read) || takesSide(read);
			choosing = !read.about && choices.length > 0 && sided;
			b = read;
		} catch (e) {
			error = errorMessage(e);
		}
	});

	const again = $derived(!!b && inDebate(b));
	const seen = new Set<string>(); // what there was to look at stays in sight once answered
	const claims = $derived.by(() => {
		for (const c of b ? changes(b) : []) seen.add(c.ref);
		return b?.claims.filter((c) => c.ref !== b!.about && seen.has(c.ref)) ?? [];
	});
	const side = $derived(b ? sideOf(b) || (neither ? 'NEITHER' : '') : '');
	/** What else it may be about, what was read first if it was changed. */
	const others = $derived([
		...(b?.answered && b.about !== ANSWERED ? [{ id: ANSWERED, text: b.answered.text }] : []),
		...choices.filter((c) => c.id !== b?.about && c.id !== b?.answered?.id)
	]);

	function text(end: string): string {
		const own = b!.claims.find((c) => c.ref === end);
		if (own) return own.as ? own.known.find((k) => k.id === own.as)!.text : own.text;
		if (end === ANSWERED) return b!.answered!.text;
		return [...choices, ...b!.clashes.map((c) => c.to)].find((c) => c.id === end)?.text ?? '';
	}
	const short = (s: string) => (s.length > 90 ? s.slice(0, 89).trimEnd() + '…' : s);

	function about(to: string) {
		changeAbout(b!, to);
		choosing = neither = unsaid = false;
	}
	function take(s: Side | 'NEITHER') {
		takeSide(b!, s === 'NEITHER' ? '' : s);
		neither = s === 'NEITHER';
		unsaid = false;
	}

	/** What a claim can be linked to, the claim answered first. */
	function targets(c: ReadClaim): string[] {
		const own = b!.claims.filter((x) => x.kept && x.ref !== c.ref && x.ref !== b!.about).map((x) => x.ref);
		return [...(b!.about ? [b!.about] : []), ...own, ...others.map((x) => x.id)];
	}
	function setLink(c: ReadClaim, l: ReadLink | undefined, s: string, to = l?.to ?? targets(c)[0]) {
		relink(b!, c.ref, l, s as Side | '', to);
		neither = false;
	}
	const clashesOf = (c: ReadClaim) => b!.clashes.filter((x) => x.from === c.ref && !linksFrom(b!, c.ref).some((l) => l.to === x.to.id));
	const dot = (c: ReadClaim) => linksFrom(b!, c.ref)[0]?.side;

	let list = $state<HTMLElement | null>(null);
	async function edit(ref: string) {
		const was = editing;
		editing = ref;
		await tick();
		list?.querySelector<HTMLElement>(ref ? 'textarea, form select' : `[data-ref="${was}"] .fix`)?.focus();
	}

	let sides = $state<HTMLElement | null>(null);
	async function publish() {
		if (b!.about && !side && needsSide(b!)) {
			unsaid = true;
			sides?.querySelector('button')?.focus();
			return;
		}
		error = '';
		try {
			const out = await api.publishBreakdown(contributionId, toPublish(b!));
			// The claim it speaks about shows the new ones under it.
			const linked = saysIt(b!) || b!.links.some((l) => l.to === b!.about);
			const about = b!.about === ANSWERED ? (out.claims[ANSWERED] ?? b!.answered!.id) : b!.about;
			const point = (linked && about) || b!.claims.map((c) => out.claims[c.ref]).find(Boolean);
			onpublished(again ? 'bd.updated' : point ? 'bd.published' : 'bd.nonePublished', point);
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<section class="review" aria-label={t('bd.title')}>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if !b}
		{#if !error}<p class="muted" role="status">{t('bd.reading')}</p><Skeleton variant="lines" count={2} />{/if}
	{:else if nothing}
		<p role="status">{t('bd.nothing')}</p>
		<button onclick={onclose}>{t('common.close')}</button>
	{:else}
		<h3>{t(again ? 'bd.changes' : 'bd.title')}</h3>
		<p class="muted">{t(again ? 'bd.changesIntro' : 'bd.intro')}</p>

		{#if b.about && (sided || takesSide(b))}
			<div class="about">
				<p class="on"><span class="muted">{t('bd.about')}</span> <strong>{text(b.about)}</strong>
					{#if others.length}<button class="linkish" aria-expanded={choosing} onclick={() => (choosing = !choosing)}>{t(choosing ? 'common.close' : 'bd.change')}</button>{/if}
				</p>
				{#if saysIt(b)}<p class="muted">{t('bd.says')}</p>{/if}
				<div class="sides" class:unsaid role="group" aria-label={t('bd.side')} bind:this={sides}>
					<span>{t('bd.side')}</span>
					{#each ['FOR', 'AGAINST', 'NEITHER'] as const as s}
						<button aria-pressed={side === s} onclick={() => take(s)}>{t(`bd.takes.${s}`)}</button>
					{/each}
				</div>
				{#if unsaid}<p class="error" role="alert">{t('bd.unsaid')}</p>
				{:else if side === 'BOTH'}<p class="muted">{t('bd.both')}</p>{/if}
			</div>
		{/if}
		{#if choosing}
			<div class="choices" role="group" aria-label={t('bd.which')}>
				<p>{t('bd.which')}</p>
				{#each others as c (c.id)}<button onclick={() => about(c.id)}>{c.text}</button>{/each}
				<button class="linkish" onclick={() => about('')}>{t('bd.noneOfThese')}</button>
			</div>
		{/if}

		<ul bind:this={list}>
			{#each claims as c (c.ref)}
				<li data-ref={c.ref} class:gone={!c.kept}>
					<PointDot type={dot(c) === 'AGAINST' ? 'objection' : ''} square={dot(c) === 'AGAINST'} read={!!dot(c)} />
					<div class="what">
						{#if editing === c.ref}
							{@const own = linksFrom(b, c.ref)}
							{@const decided = c.published === 'decided'}
							<form onsubmit={(e) => { e.preventDefault(); edit(''); }}>
								{#if decided}
									<p class="text">{c.text}</p>
								{:else}
									{#if c.quote}<p class="muted">{t('bd.from', { x: c.quote })}</p>{/if}
									<textarea rows="2" maxlength="1000" required aria-label={t('bd.wording')} bind:value={c.text} oninput={() => (c.as = '')}></textarea>
									<select aria-label={t('bd.kind')} bind:value={c.kind}>
										{#each KINDS as k}<option value={k}>{tOr(`kindName.${k}`, k)}</option>{/each}
									</select>
								{/if}
								{#each own.length ? own : targets(c).length ? [undefined] : [] as l}
									<div class="link">
										<select aria-label={t('bd.relation')} value={l?.side ?? ''} onchange={(e) => setLink(c, l, e.currentTarget.value)}>
											<option value="">{t('bd.unlinked')}</option>
											<option value="FOR">{t('steps.supports')}</option>
											<option value="AGAINST">{t('bd.disputes')}</option>
										</select>
										{#if l}
											<select aria-label={t('bd.target')} value={l.to} onchange={(e) => setLink(c, l, l.side, e.currentTarget.value)}>
												{#each targets(c) as x (x)}<option value={x}>{short(text(x))}</option>{/each}
											</select>
										{/if}
									</div>
								{/each}
								<div class="row">
									<button type="submit" disabled={!c.text.trim()}>{t('bd.ok')}</button>
									{#if !decided}<button type="button" class="linkish" onclick={() => { c.kept = false; edit(''); }}>{t('bd.drop')}</button>{/if}
								</div>
							</form>
						{:else}
							<p class="text">{c.text}</p>
							{#if c.kept}
								{#each linksFrom(b, c.ref) as l}
									<p class="muted">
										{t(l.side === 'FOR' ? 'bd.supports' : 'bd.objects', { x: short(text(l.to)) })}{#if l.side === 'FOR' && l.from.length > 1}{', '}{t('steps.withOthers', { n: l.from.length - 1 })}{/if}
									</p>
								{:else}
									<p class="muted">{t('bd.unlinked')}</p>
								{/each}
								{#if c.reported}<p class="muted">{t('bd.reported')}</p>{/if}
								{#if c.published}<p class="muted">{t(c.published === 'answered' ? 'bd.answered' : 'bd.decided')}</p>{/if}
								{#if c.former?.change === 'BACK'}<p class="muted">{t('bd.back')}</p>
								{:else if c.former && !c.as}
									<p class="muted">{t(c.apart ? 'bd.added' : 'bd.replaces', { x: short(c.former.text) })} <button class="linkish" onclick={() => (c.apart = !c.apart)}>{t(c.apart ? 'bd.reworded' : 'bd.apart')}</button></p>
								{/if}
								{#if c.as}
									<p class="muted">{t('bd.known', { x: short(text(c.ref)) })} <button class="linkish" onclick={() => (c.as = '')}>{t('bd.keepMine')}</button></p>
								{:else}
									{#each c.known.slice(0, 2) as k (k.id)}
										<p class="muted">{t(k.elsewhere ? 'bd.nearElsewhere' : 'bd.near', { x: short(k.text) })} <button class="linkish" onclick={() => (c.as = k.id)}>{t('bd.isSame')}</button></p>
									{/each}
								{/if}
								{#each clashesOf(c) as x (x.to.id)}
									<p class="muted">{t('bd.clash', { x: short(x.to.text) })} <button class="linkish" onclick={() => setLink(c, undefined, 'AGAINST', x.to.id)}>{t('bd.object')}</button></p>
								{/each}
							{/if}
						{/if}
					</div>
					{#if !c.kept}<button class="fix linkish" onclick={() => (c.kept = true)}>{t('bd.restore')}</button>
					{:else if editing !== c.ref}<button class="fix linkish" onclick={() => edit(c.ref)}>{t('bd.fix')}</button>{/if}
				</li>
			{/each}
		</ul>
		{#if b.gone.length}
			<div>
				<h4>{t('bd.notSaid')}</h4>
				<ul>
					{#each b.gone as g (g.ref)}
						<li class:gone={!g.kept && !g.held}>
							<div class="what">
								<p class="text">{g.text}</p>
								<p class="muted">{t(g.held ? 'bd.held' : g.kept ? 'bd.stays' : 'bd.leaves')}</p>
							</div>
							{#if !g.held}<button class="fix linkish" onclick={() => (g.kept = !g.kept)}>{t(g.kept ? 'bd.remove' : 'bd.keep')}</button>{/if}
						</li>
					{/each}
				</ul>
			</div>
		{/if}
		<div class="row">
			<button class="primary" onclick={publish}>{t('bd.publish')}</button>
			<button class="later" onclick={onclose}>{t('bd.later')}</button>
		</div>
	{/if}
</section>

<style>
	.review { display: grid; gap: 14px; padding: 20px 22px; border: 2px solid var(--ink); border-radius: 14px; background: var(--surface); }
	h3 { margin: 0; font-size: 1.2rem; }
	h3 + p { margin-top: -10px; }
	p { margin: 0; line-height: 1.4; overflow-wrap: anywhere; }

	.about { display: grid; gap: 10px; padding: 14px 16px; border-radius: 10px; background: var(--paper); }
	.on strong { font-weight: 600; }
	.sides { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	.sides span { margin-right: 4px; }
	.sides button { min-height: 40px; padding: 0 16px; border-color: var(--field); border-radius: 999px; font-size: 1rem; }
	.sides button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--surface); font-weight: 600; }
	.unsaid button { border-color: var(--attack); }

	.choices { display: grid; gap: 8px; justify-items: start; }
	.choices button:not(.linkish) { min-height: 44px; padding: 8px 16px; border-color: var(--field); border-radius: 10px; text-align: left; font-size: 1rem; line-height: 1.35; overflow-wrap: anywhere; }

	ul { list-style: none; margin: 0; padding: 0; }
	li { display: flex; gap: 14px; align-items: flex-start; padding: 12px 0; border-top: 1px solid var(--rule); }
	li > :global(.dot) { margin-top: 2px; }
	.what { flex: 1; min-width: 0; display: grid; gap: 4px; }
	.text { font-size: 1.06rem; font-weight: 500; }
	h4 { margin: 0 0 8px; font-size: 1.02rem; }
	.gone .text { color: var(--ink-3); text-decoration: line-through; font-weight: 400; }
	.fix { flex: none; }

	form { display: grid; gap: 10px; }
	textarea { min-height: 4rem; }
	form select { width: auto; justify-self: start; min-height: 40px; }
	.link { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 8px; }
	.link select + select { width: 100%; }
	.row { gap: 8px 16px; }
	.row button:not(.linkish) { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	.row button:not(.primary):not(.linkish) { border-color: var(--field); background: transparent; }
	.linkish { min-height: 24px; padding: 0; border: none; background: none; color: var(--accent); font-size: inherit; text-decoration: underline; text-underline-offset: 3px; }
	@media (max-width: 560px) { .link { grid-template-columns: minmax(0, 1fr); } }
</style>
