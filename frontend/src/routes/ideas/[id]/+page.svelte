<script lang="ts">
	// An idea: what every debate that the reader can see disputes, cites and grants about it, in the words of these debates.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { sources, titled } from '$lib/ideas';
	import { day, t, unbroken } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import IdeaSource from '$lib/components/IdeaSource.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import { FACT_VERDICTS, type IdeaClaim, type IdeaPage } from '$lib/types';

	const ISSUES = 6, AGREED = 4;
	/** Around the idea, in % of the figure. The broader one is on top. */
	const FEW = [[], [[50, 89]], [[18, 78], [82, 78]], [[17, 26], [82, 24], [50, 91]]];
	const MANY = [[17, 26], [82, 24], [16, 76], [83, 76], [50, 91]];
	const TOP = [50, 9];

	let idea = $state.raw<IdeaPage | null>(null);
	let error = $state('');
	let near = $state(0);
	let unfolded = $state(0);
	let place = $state('');
	let allIssues = $state(false);
	let allAgreed = $state(false);

	const id = $derived(page.params.id!);
	const read = async () => (idea = await api.idea(id));
	$effect(() => {
		void session.handle;
		const wanted = id;
		let live = true;
		idea = null;
		error = '';
		near = unfolded = 0;
		allIssues = allAgreed = completing = closing = false;
		api.idea(wanted).then((i) => live && (idea = i)).catch((e) => live && (error = errorMessage(e)));
		return () => (live = false);
	});

	const from = $derived(sources(idea?.debates ?? []));
	const around = $derived([
		...(idea?.neighbours ?? []).map((n, i) => ({ key: n.id, name: titled(n.name), says: t('ideas.common', { n: n.claims }), at: (FEW[idea!.neighbours.length] ?? MANY)[i], line: Math.min(6, 1 + n.claims / 2), broader: false })),
		...(idea?.broader ? [{ key: 'broader', name: titled(idea.broader), says: t('ideas.broader'), at: TOP, line: 2, broader: true }] : [])
	]);
	const chosen = $derived(around[near]);
	const neighbour = $derived(chosen && !chosen.broader ? idea?.neighbours[near] : undefined);
	const cited = $derived(idea?.cases.find((c) => c.place === place) ?? idea?.cases[0]);
	const checked = $derived(FACT_VERDICTS.map((v) => ({ v, n: cited?.claims.filter((c) => c.check?.verdict === v).length ?? 0 })).filter((x) => x.n));
	const talkative = $derived(Math.max(1, ...(idea?.debates ?? []).map((d) => d.claims)));

	const who = (x: { camp?: string; role?: IdeaClaim['role'] }) => x.camp ?? (x.role === 'FOR' || x.role === 'AGAINST' ? t(`agents.role.${x.role}`) : undefined);
	const grantedBy = (by: { camp?: string; role?: IdeaClaim['role'] }[]) => [...new Set(by.map(who).filter(Boolean))].join(', ');
	const count = (claims: IdeaClaim[]) => new Set(claims.map((c) => c.debate_id)).size;

	// What people add: a definition and other names.
	let completing = $state(false);
	let closing = $state(false);
	let definition = $state('');
	let name = $state('');
	let refused = $state('');
	async function change(act: () => Promise<unknown>) {
		refused = '';
		try {
			await act();
			await read();
			return true;
		} catch (e) {
			refused = errorMessage(e);
			return false;
		}
	}
	async function addName(e: SubmitEvent) {
		e.preventDefault();
		if (await change(() => api.nameIdea(id, name))) name = '';
	}
	async function close() {
		if (!closing) return void (closing = true);
		refused = '';
		try {
			await api.closeIdea(id);
			await goto('/ideas');
		} catch (e) {
			refused = errorMessage(e);
		}
	}
</script>

<svelte:head><title>{idea ? titled(idea.name) : t('ideas.title')} · Elenchi</title></svelte:head>

{#snippet said(c: IdeaClaim)}
	<div class="said"><p>{unbroken(c.text)}</p><IdeaSource from={from.get(c.debate_id)} claim={c.id} camp={who(c)} check={c.check} /></div>
{/snippet}

<p class="back"><a href="/ideas">{t('ideas.all')}</a></p>
{#if error}<p class="error" role="alert">{error}</p>
{:else if !idea}<Skeleton variant="block" height="28rem" />
{:else}
	<section class="top">
		<div class="what">
			<h1>{titled(idea.name)}</h1>
			{#if idea.definition}<p class="definition">{idea.definition}</p>{/if}
			{#if idea.other_names.length}<p class="muted">{t('ideas.alsoCalled', { x: idea.other_names.map((n) => n.name).join(', ') })}</p>{/if}
			<p>{t('ideas.spoken', { n: idea.claims, d: t('ideas.inDebates', { n: idea.debates.length }) })}
				{#if idea.issues.length}{t('ideas.open.points', { n: idea.issues.length })}{/if}</p>
			{#if session.handle}<p><button class="quiet" aria-expanded={completing} onclick={() => { completing = !completing; definition = idea!.definition ?? ''; }}>{t('ideas.complete')}</button></p>{/if}
		</div>
		{#if around.length}
			<div class="star" role="group" aria-label={t('ideas.near')}>
				<svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
					{#each around as n, i (n.key)}<line x1="50" y1="50" x2={n.at[0]} y2={n.at[1]} class:on={i === near} stroke-width={n.line} stroke-dasharray={n.broader ? '5 5' : undefined} vector-effect="non-scaling-stroke" />{/each}
				</svg>
				<strong class="centre">{titled(idea.name)}</strong>
				{#each around as n, i (n.key)}
					<button class="node" class:on={i === near} aria-pressed={i === near} style:left="{n.at[0]}%" style:top="{n.at[1]}%" onclick={() => (near = i)}>{n.name}<span>{n.says}</span></button>
				{/each}
			</div>
			<div class="with" aria-live="polite">
				{#if neighbour}
					<h2>{neighbour.claims > neighbour.examples.length ? t('ideas.with', { x: titled(neighbour.name), k: neighbour.examples.length, n: neighbour.claims }) : t('ideas.withAll', { x: titled(neighbour.name), n: neighbour.claims })}</h2>
					<div class="columns">{#each neighbour.examples as c (c.id)}{@render said(c)}{/each}</div>
					<p><a href="/ideas/{neighbour.id}">{t('ideas.go')}</a></p>
				{:else}
					<h2>{t('ideas.kindOf', { x: titled(idea.broader!) })}</h2>
					<p><a href="/dictionary">{t('ideas.inDictionary')}</a></p>
				{/if}
			</div>
		{/if}
		{#if completing && session.handle}
			<div class="complete">
				{#if idea.can_define}
					<form onsubmit={(e) => { e.preventDefault(); change(() => api.defineIdea(id, definition)); }}>
						<label for="definition">{t('ideas.definition')}</label>
						<textarea id="definition" bind:value={definition} rows="2" maxlength="300" aria-describedby="definition-hint"></textarea>
						<p id="definition-hint" class="muted">{t('ideas.definitionHint')}</p>
						<button>{t('ideas.save')}</button>
					</form>
				{/if}
				<form onsubmit={addName}>
					<label for="name">{t('ideas.addName')}</label>
					<div class="row"><input id="name" bind:value={name} minlength="2" maxlength="80" required aria-describedby="name-hint" /><button>{t('ideas.add')}</button></div>
					<p id="name-hint" class="muted">{t('ideas.addNameHint')}</p>
					<div class="row">{#each idea.other_names.filter((n) => n.removable) as n (n.id)}<button type="button" onclick={() => change(() => api.removeIdeaName(id, n.id!))}>{t('ideas.remove', { x: n.name })}</button>{/each}</div>
				</form>
				{#if idea.can_close}
					<div>
						<button class:danger={closing} onclick={close}>{t(closing ? 'ideas.closeSure' : 'ideas.close')}</button>
						{#if closing}<p class="muted">{t('ideas.closeHint')}</p>{/if}
					</div>
				{/if}
				{#if refused}<p class="error" role="alert">{refused}</p>{/if}
			</div>
		{/if}
	</section>

	{#if idea.issues.length}
		<section class="issues">
			<h2>{t('ideas.disputed')}</h2>
			{#each allIssues ? idea.issues : idea.issues.slice(0, ISSUES) as q, i (q.text)}
				{@const sides = [q.stances.filter((s) => s.holds), q.stances.filter((s) => !s.holds)]}
				<div class="issue">
					<button aria-expanded={unfolded === i} onclick={() => (unfolded = unfolded === i ? -1 : i)}>
						<span class="text">{unbroken(q.text)}</span>
						<span class="chips">{#each q.debates as d (d)}{@const s = from.get(d)}{#if s}<span style:background={s.colour}>{s.label}</span>{/if}{/each}</span>
						<span class="tally"><span>{t('ideas.for', { n: sides[0].length })}</span><span>{t('ideas.against', { n: sides[1].length })}</span></span>
					</button>
					{#if unfolded === i}
						<div class="sides">
							{#each sides as side, k (k)}
								<div>
									<h3>{t(k ? 'ideas.disagree' : 'ideas.agree')}</h3>
									{#each side as s (s.debate_id + s.camp)}<div class="said"><p class:muted={!s.reason}>{s.reason ? unbroken(s.reason) : t('ideas.noReason')}</p><IdeaSource from={from.get(s.debate_id)} camp={s.camp} /></div>{/each}
								</div>
							{/each}
						</div>
					{/if}
				</div>
			{/each}
			{#if !allIssues && idea.issues.length > ISSUES}<button class="more" onclick={() => (allIssues = true)}>{t('ideas.more', { n: idea.issues.length - ISSUES })}</button>{/if}
		</section>
	{/if}

	{#if cited}
		<section class="cases">
			<h2>{t('ideas.cases')}</h2>
			<div class="places">{#each idea.cases as c (c.place)}<button class:on={c === cited} aria-pressed={c === cited} onclick={() => (place = c.place)}>{c.place}</button>{/each}</div>
			<p class="state">
				{#if checked.length}<strong>{checked.map(({ v, n }) => t(`facts.count.${v}`, { n })).join(', ')}</strong>{:else}<strong class="none">{t('ideas.unchecked')}</strong>{/if}
				<span>{t('ideas.rests', { n: cited.claims.length })}, {t('ideas.inDebates', { n: count(cited.claims) })}</span>
			</p>
			<div class="columns wide">{#each cited.claims as c (c.id)}{@render said(c)}{/each}</div>
		</section>
	{/if}

	<div class="pair">
		{#if idea.agreed.length}
			<section>
				<h2>{t('ideas.granted')}</h2>
				{#each allAgreed ? idea.agreed : idea.agreed.slice(0, AGREED) as a (a.claim.id)}
					<div class="item">
						<p><strong>{unbroken(a.claim.text)}</strong></p>
						{#if grantedBy(a.by)}<p class="muted">{t('ideas.grantedBy', { x: grantedBy(a.by) })}</p>{/if}
						{#each a.debates as d (d)}<IdeaSource from={from.get(d)} claim={d === a.claim.debate_id ? a.claim.id : undefined} camp={d === a.claim.debate_id ? who(a.claim) : undefined} check={d === a.claim.debate_id ? a.claim.check : undefined} />{/each}
					</div>
				{/each}
				{#if !allAgreed && idea.agreed.length > AGREED}<button class="more" onclick={() => (allAgreed = true)}>{t('ideas.more', { n: idea.agreed.length - AGREED })}</button>{/if}
			</section>
		{/if}
		<section>
			<h2>{t('ideas.where')}</h2>
			{#each idea.debates as d (d.id)}
				<div class="item">
					<p><strong>{unbroken(d.question)}</strong></p>
					<IdeaSource from={from.get(d.id)} />
					<p class="muted">{day(d.created_at)}, {t(`ideas.state.${d.state}`)}{#if d.larger}. {t('ideas.part', { x: unbroken(d.larger) })}{/if}</p>
					<p class="bar"><span aria-hidden="true"><span style:width="{Math.round((100 * d.claims) / talkative)}%"></span></span>{t('ideas.claims', { n: d.claims })}</p>
				</div>
			{/each}
		</section>
	</div>
{/if}

<style>
	p { margin: 0; text-wrap: pretty; overflow-wrap: anywhere; }
	.back { margin-bottom: 8px; }
	.back a { display: inline-flex; min-height: 44px; align-items: center; }
	section { margin-bottom: 20px; padding: clamp(18px, 2.6vw, 32px); border-radius: 14px; background: var(--surface); }
	h2 { margin-bottom: 18px; font-size: 1.5rem; }
	.said { display: grid; gap: 8px; align-content: start; }
	button { min-height: 44px; font-size: 1rem; }

	.top { display: flex; flex-wrap: wrap; gap: 24px 40px; }
	.what { flex: 1 1 340px; min-width: 0; display: grid; gap: 16px; align-content: center; }
	h1 { margin: 0; font-size: clamp(2rem, 4vw, 3rem); line-height: 1.08; letter-spacing: -.03em; overflow-wrap: anywhere; }
	.definition { max-width: 30rem; font-size: 1.19rem; line-height: 1.45; }
	.quiet { padding: 0; border: none; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.star { flex: 1.35 1 320px; position: relative; min-width: 0; height: 370px; }
	.star svg { position: absolute; inset: 0; width: 100%; height: 100%; }
	line { stroke: var(--field); opacity: .6; }
	line.on { stroke: var(--ink); opacity: 1; }
	.centre {
		position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); width: max-content; max-width: 34%; padding: 12px 16px;
		border-radius: 26px; background: var(--claim-1); color: var(--claim-ink); font-size: 1.06rem; line-height: 1.2; text-align: center;
	}
	.node {
		position: absolute; transform: translate(-50%, -50%); width: max-content; max-width: 30%; padding: 6px 12px; border: 1px solid var(--field);
		border-radius: 22px; background: var(--surface); font-size: .95rem; line-height: 1.2; text-align: center;
	}
	.node:not(:disabled):active { transform: translate(-50%, -50%) scale(.97); }
	.node:hover { border-color: var(--ink); }
	.node span { display: block; font-size: .875rem; }
	.node.on, .places button.on { background: var(--ink); color: var(--paper); border-color: var(--ink); }
	.with, .complete { flex: 1 1 100%; min-width: 0; display: grid; gap: 14px; padding-top: 20px; border-top: 1px solid var(--rule); }
	.with h2 { margin: 0; font-size: 1.125rem; }
	.columns { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr)); gap: 18px 32px; }
	.columns.wide { grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 20px 40px; }
	.complete { gap: 24px; }
	.complete form { display: grid; gap: 8px; justify-items: start; max-width: 38rem; }
	.complete textarea { min-height: 0; }
	.complete label { margin: 0; font-weight: 600; font-size: 1rem; }
	.complete .row input { flex: 1 1 14rem; min-height: 44px; }

	.issues > h2 { margin-bottom: 14px; }
	.issue { border-top: 1px solid var(--rule); }
	.issue > button { display: flex; flex-wrap: wrap; gap: 8px 20px; align-items: center; width: 100%; min-height: 56px; padding: 14px 0; border: 0; background: none; text-align: left; }
	.issue > button:hover .text { text-decoration: underline; text-underline-offset: 3px; }
	.text { flex: 1 1 300px; font-size: 1.06rem; font-weight: 600; line-height: 1.35; }
	.chips { display: flex; flex-wrap: wrap; gap: 6px; max-width: 100%; }
	.chips span { max-width: 13rem; padding: 1px 9px; border-radius: 11px; color: var(--claim-ink); font-size: .875rem; line-height: 1.45; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.tally { flex: 0 0 172px; display: flex; gap: 10px; justify-content: space-between; font-size: .95rem; }
	.sides { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr)); gap: 16px; padding: 4px 0 22px; }
	.sides > div { display: grid; gap: 16px; align-content: start; padding: 18px 20px; border-radius: 10px; background: color-mix(in srgb, var(--paper) 65%, var(--surface)); }
	.sides h3 { margin: 0; font-size: 1rem; }
	.more { margin-top: 14px; }

	.places { display: flex; flex-wrap: wrap; gap: 8px; }
	.places button { padding: 0 16px; border-radius: 999px; }
	.places button.on { font-weight: 600; }
	.state { display: flex; flex-wrap: wrap; gap: 8px 14px; align-items: center; margin: 18px 0; }
	.state .none { padding: 4px 12px; border: 1.5px dashed var(--warn); border-radius: 16px; color: var(--warn); font-weight: 600; font-size: .95rem; }

	.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 20px; align-items: start; }
	.pair section { margin: 0; }
	.item { display: grid; gap: 6px; padding: 16px 0; border-top: 1px solid var(--rule); }
	.item strong { font-weight: 550; }
	.bar { display: flex; align-items: center; gap: 10px; font-size: .95rem; white-space: nowrap; }
	.bar > span { flex: 0 1 220px; height: 10px; border-radius: 5px; background: var(--rule); }
	.bar > span span { display: block; height: 10px; border-radius: 5px; background: var(--ink-2); }

	@media (max-width: 600px) { .node { padding: 6px 7px; font-size: .84rem; } .node span { font-size: .8rem; } .centre { padding: 10px; font-size: .95rem; } }
</style>
