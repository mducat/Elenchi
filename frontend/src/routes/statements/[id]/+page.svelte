<script lang="ts">
	// A statement's page. The statement itself is the hero; what supports or challenges
	// it, and its sources, form the main column; provenance details sit to the side.
	// Forms (attach a source, reword, withdraw) stay closed until asked for.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { onScreen, readOnlyWhen, writer } from '$lib/writing.svelte';
	import type { ClaimElsewhere, Graph, SourceFound, StatementDetail } from '$lib/types';
	import { loadAcceptances } from '$lib/acceptances.svelte';
	import { reference, sourceHref } from '$lib/sources';
	import AcceptButton from '$lib/components/AcceptButton.svelte';
	import DocumentCitations from '$lib/components/DocumentCitations.svelte';
	import DoiLookup from '$lib/components/DoiLookup.svelte';
	import Elsewhere from '$lib/components/Elsewhere.svelte';
	import ReviseClaim from '$lib/components/ReviseClaim.svelte';
	import StatementConnections from '$lib/components/StatementConnections.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import TrustIndicator from '$lib/components/TrustIndicator.svelte';
	import ReportButton from '$lib/components/ReportButton.svelte';
	import WithdrawPanel from '$lib/components/WithdrawPanel.svelte';
	import { ago, i18n, t, tOr, statusLabel } from '$lib/i18n.svelte';

	const SOURCE_TYPES = ['PRIMARY_DATA', 'SCIENTIFIC_PUBLICATION', 'STATISTICAL_AGENCY', 'INSTITUTIONAL_DOCUMENT', 'MEDIA', 'EXPERT_OPINION', 'TESTIMONY', 'PERSONAL_POST', 'AGGREGATOR', 'FACT_CHECK'];
	const sourceType = (c: string) => tOr(`sourceType.${c}`, c.replaceAll('_', ' ').toLowerCase());
	const ATTACKS = new Set(['REBUT', 'UNDERCUT', 'UNDERMINE']);

	const id = $derived(page.params.id as string);
	let d = $state<StatementDetail | null>(null);
	let error = $state('');
	let info = $state('');
	let open = $state<'source' | 'reword' | 'withdraw' | null>(null); // the form asked for
	const toggle = (form: typeof open) => (open = open === form ? null : form);

	// Attach source form
	let sType = $state('STATISTICAL_AGENCY');
	let sTitle = $state('');
	let sUri = $state('');
	let sFound = $state<SourceFound | null>(null); // what its DOI says it is
	let sLevel = $state<number | undefined>(undefined);
	let sRole = $state('SUPPORTS');
	let sLocator = $state('');
	let sGroup = $state('');

	// One graph per debate the statement belongs to; graphs reference the current version.
	let graphs = $state<{ id: string; title: string; graph: Graph }[]>([]);
	let graphsLoaded = $state(false);
	let links = $state<ClaimElsewhere[]>([]); // the claims of other debates that somebody said are the same
	const headId = $derived(d ? (d.versions.at(-1)?.id ?? d.statement.id) : '');

	async function load() {
		try {
			d = await api.statement(id);
			graphs = await Promise.all((d.debates ?? []).map(async (deb) => ({ ...deb, graph: await api.graph(deb.id) })));
			graphsLoaded = true;
			const found = (await Promise.all(d.debates.map((x) => api.links(x.id).catch(() => [])))).flat();
			const first = d.statement.canonical_id;
			const here = new Set(d.debates.map((x) => x.id));
			links = found.filter((l, i) => l.canonical_id === first && !here.has(l.debate.id)
				&& found.findIndex((x) => x.canonical_id === first && x.statement_id === l.statement_id && x.debate.id === l.debate.id) === i);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		void i18n.locale; // question prompts in the graph are localized by the server
		open = null;
		// A different statement: show placeholders rather than the previous one.
		d = null;
		graphsLoaded = false;
		links = [];
		load();
	});

	$effect(() => {
		if (session.handle) loadAcceptances().catch(() => {}); // the button then shows it as not accepted
	});

	async function attach(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		info = '';
		try {
			await api.attachSource(id, {
				source: { ...sFound?.source, source_type: sType, title: sTitle, uri: sUri.trim() || undefined, hierarchy_level: sLevel },
				role: sRole, locator: sLocator ? { text: sLocator } : undefined, independence_group: sGroup || undefined
			});
			sTitle = '';
			sUri = '';
			sLocator = '';
			sGroup = '';
			info = t('stmt.attached');
			open = null;
			load();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	// A claim is corrected by who made it (a reviewer can reword it too). Each time, it gets a new version.
	const mine = $derived(!!writer.user && writer.user.id === d?.author);
	const canReword = $derived(mine || ['REVIEWER', 'MODERATOR', 'ADMIN'].includes(writer.user?.role ?? ''));
	const latest = async () => goto(`/statements/${(await api.statement(id)).versions.at(-1)!.id}`);
	async function withdraw() {
		await api.withdraw('statements', id);
		await latest();
	}
	async function putBack() {
		error = '';
		try {
			await api.putBack('statements', id);
			await latest();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	// Live objections against this statement or the reasoning that leads to it.
	const objections = $derived.by(() => {
		let n = 0;
		for (const { graph } of graphs) {
			const reasoning = new Set(graph.edges.filter((e) => e.type === 'HAS_CONCLUSION' && e.target === headId).map((e) => e.source));
			n += graph.edges.filter((e) => ATTACKS.has(e.type) && e.status !== 'REJECTED' && e.status !== 'RETRACTED'
				&& (e.target === headId || reasoning.has(e.target))).length;
		}
		return n;
	});
	const firstDebate = $derived(graphs[0] ?? d?.debates?.[0]);
	const openDebate = $derived(d?.debates.find((x) => !x.concluded_at && !x.archived && !x.models_only));
	readOnlyWhen(() => !d?.debates.length || openDebate ? '' : d.debates.some((x) => !x.concluded_at && !x.archived) ? 'models' : d.debates.some((x) => x.archived) ? 'archived' : 'concluded');
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if info}<p role="status" class="small notice">{info}</p>{/if}

{#if d}
	{@const s = d.statement}
	{@const withdrawn = s.status === 'RETRACTED'}
	<nav class="crumb small" aria-label={t('stmt.crumb')}>
		{#if firstDebate}<a href={`/debates/${firstDebate.id}?tab=arguments&point=${headId}`}>← {firstDebate.title}</a>
		{:else}<a href="/">← {t('stmt.crumb')}</a>{/if}
	</nav>

	{#if s.superseded}
		<p class="superseded small" role="note">
			{t('stmt.newerVersion')} <a href={`/statements/${headId}`}>{t('stmt.seeLatest')}</a>
		</p>
	{:else if withdrawn}
		<p class="superseded small" role="note">
			{t('stmt.withdrawn', { when: ago(s.created_at) })}
			{#if mine}<button onclick={putBack}>{t('withdraw.undo')}</button>{/if}
		</p>
	{/if}

	{#if onScreen.closed === 'models'}
		<p class="superseded small" role="note">{t('participants.closed')}</p>
	{:else if onScreen.closed}
		<p class="superseded small" role="note">
			{t('err.debate_concluded')}
			{#each d.debates as x (x.id)}{' '}<a href={`/debates/${x.id}/synthesis`}>{t('synthesis.of', { x: x.title })}</a>{/each}
		</p>
	{/if}

	<header class={`hero kind-${s.kind}`}>
		<p class="kind">{tOr(`kindName.${s.kind}`, s.kind)}</p>
		<h1 class="text" lang={s.language}>{s.text}</h1>
		<div class="facts">
			<span class="chip status">{statusLabel(s.status)}</span>
			{#if d.sources.length}
				<span class="chip">{t('stmt.sourcesN', { n: d.sources.length })}</span>
			{:else if s.kind === 'FACT'}
				<span class="chip warn">{t('stmt.unsourced')}</span>
			{/if}
			{#if objections}<span class="chip attack">{t('count.objections', { n: objections })}</span>{/if}
			{#if d.llm !== undefined}<span class="chip">{t('llm.chip', { model: d.llm || t('llm.someModel') })}</span>{/if}
			<span class="meta">{t('stmt.versionN', { v: s.version })} · {s.language}</span>
			<ReportButton targetType="statement" targetId={s.id} />
		</div>
		{#if session.handle && !withdrawn && !s.superseded}<div class="accept"><AcceptButton kind="statements" id={s.id} first={s.canonical_id} /></div>{/if}
		{#if session.handle}
			<div class="actions">
				{#if writer.handle && !withdrawn}
					{#if openDebate && !s.superseded}<a class="btn" href={`/debates/${openDebate.id}?tab=arguments&point=${headId}&reply=1`}>{t('reply.button')}</a>{/if}
					<button class:on={open === 'source'} aria-expanded={open === 'source'} onclick={() => toggle('source')}>{t('stmt.attachToggle')}</button>
					{#if canReword && !s.superseded}
						<button class:on={open === 'reword'} aria-expanded={open === 'reword'} onclick={() => toggle('reword')}>{t('revise.button')}</button>
					{/if}
					{#if mine && !s.superseded}
						<button class:on={open === 'withdraw'} aria-expanded={open === 'withdraw'} onclick={() => toggle('withdraw')}>{t('withdraw.button')}</button>
					{/if}
				{/if}
				{#if firstDebate}<a class="btn" href={`/debates/${firstDebate.id}/graph`}>{t('debate.graphView')}</a>{/if}
			</div>
		{/if}
	</header>

	{#if open === 'reword'}
		<div class="form"><ReviseClaim id={s.id} text={s.text} onrevised={(next) => goto(`/statements/${next}`)} onclose={() => (open = null)} /></div>
	{:else if open === 'withdraw'}
		<div class="form"><WithdrawPanel choices={[{ label: t('withdraw.claim'), effect: t('withdraw.claimEffect'), act: withdraw }]} onclose={() => (open = null)} /></div>
	{:else if open === 'source'}
		<form class="form panel stack" onsubmit={attach}>
			<h2 class="label">{t('stmt.attach')}</h2>
			<input aria-label={t('stmt.uri')} placeholder={t('source.uriPh')} bind:value={sUri} />
			<DoiLookup uri={sUri} bind:title={sTitle} bind:found={sFound} onfound={(f) => (sType = f.source.source_type)} />
			<input aria-label={t('common.title')} placeholder={t('common.title')} bind:value={sTitle} required maxlength="500" />
			<div class="row">
				<select aria-label={t('stmt.sourceType')} bind:value={sType} style="width:auto">
					{#each SOURCE_TYPES as st}<option value={st}>{sourceType(st)}</option>{/each}
				</select>
				<select aria-label={t('stmt.role')} bind:value={sRole} style="width:auto">
					{#each ['SUPPORTS', 'CONTESTS', 'CONTEXT'] as r}<option value={r}>{tOr(`role.${r}`, r)}</option>{/each}
				</select>
				<select aria-label={t('stmt.hierarchy')} bind:value={sLevel} style="width:auto">
					<option value={undefined}>{t('stmt.levelNone')}</option>{#each [1, 2, 3, 4, 5] as n}<option value={n}>{t('stmt.levelN', { n })}</option>{/each}
				</select>
			</div>
			<input aria-label={t('stmt.locator')} placeholder={t('stmt.locatorPh')} bind:value={sLocator} />
			<input aria-label={t('stmt.groupLabel')} placeholder={t('stmt.groupPh')} bind:value={sGroup} />
			<div class="row end">
				<button type="button" onclick={() => (open = null)}>{t('quick.cancel')}</button>
				<button class="primary" type="submit">{t('stmt.attachBtn')}</button>
			</div>
		</form>
	{/if}

	<div class="layout">
		<div class="main">
			<section aria-labelledby="conn-h">
				<h2 id="conn-h" class="label">{t('conn.title')}</h2>
				{#if !graphsLoaded}
					<Skeleton variant="cards" count={2} />
				{:else}
				{#each graphs as g (g.id)}
					{#if graphs.length > 1}<p class="small muted debate">{t('conn.inDebate', { title: g.title })}</p>{/if}
					<StatementConnections graph={g.graph} statementId={headId} debateId={g.id} />
				{:else}
					<p class="muted small">{t('conn.none')}</p>
				{/each}
				{/if}
			</section>

			{#if links.length}<section><Elsewhere {links} onchange={load} /></section>{/if}

			{#key s.canonical_id}<DocumentCitations claim={s.id} debates={d.debates} />{/key}

			<section aria-labelledby="src-h">
				<h2 id="src-h" class="label">{t('stmt.sources', { n: d.sources.length })}</h2>
				{#if d.trust && d.sources.length}<div class="trust-wrap"><TrustIndicator trust={d.trust} /></div>{/if}
				{#each d.sources as l}
					<div class="source">
						<span class={`role r-${l.role}`}>{tOr(`role.${l.role}`, l.role)}</span>
						<div>
							<strong>{l.source.title}</strong> {reference(l.source)}
							{#if l.source.correction_status === 'RETRACTED'}<strong class="retracted">{t('source.retracted')}</strong>{/if}
							{#if l.source.uri}<a href={sourceHref(l.source.uri)} rel="noopener noreferrer nofollow" target="_blank">{t('stmt.link')}</a>{/if}
							<p class="small muted">
								{sourceType(l.source.source_type)}{l.source.hierarchy_level ? ` · ${t('stmt.level', { n: l.source.hierarchy_level })}` : ''}{l.independence_group ? ` · ${t('stmt.group', { g: l.independence_group })}` : ''}{l.only_group ? ` · ${t('stmt.onlyGroup', { g: l.only_group })}` : ''}
								{#if Object.keys(l.locator).length} · {t('stmt.at')} {l.locator.text ?? JSON.stringify(l.locator)}{/if}
							</p>
						</div>
					</div>
				{:else}
					<p class="muted small">{t('stmt.noSource')}</p>
				{/each}
			</section>
		</div>

		<aside class="side" aria-label={t('stmt.details')}>
			<section>
				<h2 class="label">{t('stmt.where')}</h2>
				{#each d.occurrences as o}<blockquote>“{o.quote}”</blockquote>{:else}<p class="muted small">{t('stmt.direct')}</p>{/each}
			</section>
			<section>
				<h2 class="label">{t('stmt.history')}</h2>
				<ol class="versions">
					{#each d.versions as v}
						<li class:current={v.id === s.id}>
							<a href={`/statements/${v.id}`}>v{v.version}</a> {v.text}
							<span class="muted">{ago(v.created_at)}{#if v.revision_reason}{' · '}{v.revision_reason}{/if}</span>
						</li>
					{/each}
				</ol>
			</section>
			<section>
				<h2 class="label">{t('stmt.similar')}</h2>
				{#each d.similar as m}
					<p class="similar"><a href={`/statements/${m.id}`}>{m.text}</a> <span class="muted">{m.score.toFixed(2)}</span></p>
				{:else}<p class="muted small">{t('stmt.noneFound')}</p>{/each}
				{#if d.similar.length}<p class="muted tiny">{t('stmt.similarNote')}</p>{/if}
			</section>
		</aside>
	</div>
{:else if !error}
	<Skeleton variant="lines" count={1} />
	<div class="sk-hero"><Skeleton variant="header" /></div>
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.retracted { color: var(--attack); }
	.trust-wrap { margin: 0 0 .9rem; max-width: 40rem; }
	.sk-hero { max-width: 48rem; margin: 1rem 0 2rem; }
	.crumb { margin: 0 0 1.5rem; }
	.crumb a { color: var(--ink-3); text-decoration: none; }
	.crumb a:hover { color: var(--accent); text-decoration: underline; }
	.superseded { background: color-mix(in srgb, var(--warn) 10%, transparent); border-left: 3px solid var(--warn); padding: .5rem .8rem; border-radius: 0 6px 6px 0; }

	/* The statement is the page. */
	.hero { --k: var(--fact); border-left: 5px solid var(--k); padding: .2rem 0 .2rem 1.4rem; margin: 0 0 2rem; max-width: 50rem; }
	.hero.kind-NORM { --k: var(--norm); }
	.hero.kind-DEF { --k: var(--def); }
	.hero.kind-QUAL { --k: var(--qual); }
	.hero.kind-MODAL { --k: var(--modal); }
	.kind { margin: 0 0 .4rem; font-size: .78rem; font-weight: 700; letter-spacing: .09em; text-transform: uppercase; color: var(--k); }
	.text { font-weight: 500; font-size: clamp(1.6rem, 3.6vw, 2.35rem); line-height: 1.3; margin: 0 0 1rem; color: var(--ink); text-wrap: pretty; }
	.facts { display: flex; flex-wrap: wrap; align-items: center; gap: .45rem; }
	.chip { font-size: .78rem; padding: .1rem .6rem; border-radius: 999px; border: 1px solid var(--rule); color: var(--ink-2); background: var(--surface); }
	.chip.warn { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 45%, transparent); }
	.chip.attack { color: var(--attack); border-color: color-mix(in srgb, var(--attack) 45%, transparent); }
	.meta { font-size: .8rem; color: var(--ink-3); margin-left: .2rem; }
	.accept { margin-top: 1.1rem; }
	.actions { display: flex; flex-wrap: wrap; gap: .5rem; margin-top: 1.1rem; }
	.actions button.on { border-color: var(--accent); color: var(--accent); }

	.superseded button { margin-left: .4rem; }
	.form { margin: -1rem 0 2rem; max-width: 50rem; }
	.panel { background: var(--surface); border: 1px solid var(--rule); border-radius: 10px; padding: 1rem 1.1rem; }
	.row.end { justify-content: flex-end; }

	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 17rem; gap: 3rem; align-items: start; }
	@media (max-width: 860px) { .layout { grid-template-columns: 1fr; gap: 2rem; } }
	.main section + section { margin-top: 2.2rem; }
	.label { font-family: var(--sans); font-size: .78rem; font-weight: 700; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); margin: 0 0 .7rem; }
	.debate { margin: .6rem 0 0; font-weight: 600; }

	.source { display: grid; grid-template-columns: auto 1fr; gap: .7rem; align-items: baseline; padding: .6rem 0; border-top: 1px solid var(--rule); }
	.source:first-of-type { border-top: none; padding-top: 0; }
	.source p { margin: .1rem 0 0; }
	.role { font-size: .72rem; font-weight: 600; padding: .05rem .5rem; border-radius: 999px; background: color-mix(in srgb, var(--ok) 12%, transparent); color: var(--ok); white-space: nowrap; }
	.role.r-CONTESTS { background: color-mix(in srgb, var(--attack) 10%, transparent); color: var(--attack); }
	.role.r-CONTEXT { background: var(--rule); color: var(--ink-2); }

	/* Provenance: present, but quieter. */
	.side { font-size: .875rem; color: var(--ink-2); border-left: 1px solid var(--rule); padding-left: 1.5rem; }
	@media (max-width: 860px) { .side { border-left: none; padding-left: 0; border-top: 1px solid var(--rule); padding-top: 1.5rem; } }
	.side section + section { margin-top: 1.6rem; }
	.side .label { font-size: .72rem; }
	blockquote { margin: 0 0 .5rem; padding-left: .7rem; border-left: 3px solid var(--rule); font-size: .95rem; }
	.versions { margin: 0; padding-left: 0; list-style: none; display: grid; gap: .35rem; }
	.versions li.current { font-weight: 600; }
	.versions .muted { display: block; font-weight: 400; }
	.similar { margin: 0 0 .45rem; line-height: 1.4; }
	.similar a { color: var(--ink); text-decoration-color: var(--rule); }
	.tiny { font-size: .78rem; margin: .5rem 0 0; }
</style>
