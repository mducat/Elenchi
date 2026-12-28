<script lang="ts">
	// The calculation that a debate argues about: what each camp makes of it, side by side, then the way to any result,
	// from its formula down to the values and their sources. Visitors try values, criticise any point, and can write a
	// version of their own. What they try is worked out here and is not saved (lib/calc.ts).
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { apart, apply, footing, late, nodes, outdated, Run, span, useless, type Applied } from '$lib/calc';
	import { amount, apartUnit, calcError, ends, kindOf, listed } from '$lib/calcView';
	import { followDebate } from '$lib/live.svelte';
	import { i18n, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { CalcChange, CalcCritique, CalcModel, Debate, DebateCalculation, NewCalcCritique } from '$lib/types';
	import CalcChart from '$lib/components/CalcChart.svelte';
	import CalcCritiqueCard from '$lib/components/CalcCritiqueCard.svelte';
	import CalcEffect from '$lib/components/CalcEffect.svelte';
	import CalcInspector from '$lib/components/CalcInspector.svelte';
	import CalcStart from '$lib/components/CalcStart.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const DRAFT = 'draft';
	const COLOURS = ['#b0480b|#ffb05c', '#14704f|#6fdcb0', '#2461b8|#8fc4ff', '#8a2f8f|#e3a1e8', '#7a6200|#dcc65a', '#9b1c1c|#f08a8a', '#0b6b7a|#7bd3e0'].map((c) => `light-dark(${c.replace('|', ', ')})`);

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let found = $state.raw<DebateCalculation | null>(null);
	let error = $state('');
	let before = $state(false); // as it all was before the critiques
	let picked = $state<string>(''); // a version, the reader's own one, or '' for what all share
	let path = $state<string[]>([]);
	let year = $state(0);
	let tried = $state<Record<string, number>>({});
	let draft = $state<{ name: string; answer: string; changes: CalcChange[] } | null>(null);
	let inspector = $state<HTMLElement>();
	let load = 0;

	$effect(() => {
		void [session.handle, i18n.locale];
		const [mine, debateId] = [++load, id];
		error = '';
		[debate, found, picked, path, tried, draft, before] = [null, null, page.url.searchParams.get('version') ?? '', [], {}, null, false];
		Promise.all([api.getDebate(debateId), api.calculation(debateId)]).then(
			(both) => { if (mine === load) [debate, found] = both; },
			(e) => { if (mine === load) error = errorMessage(e); });
		return followDebate(debateId, () => api.calculation(debateId).then((c) => { if (mine === load) found = c; }, () => {}));
	});

	interface Shown { id: string; name: string; model: Applied | null; run: Run | null; wrong: string; colour: string }
	const work = (key: string, name: string, base: CalcModel, changes: CalcChange[], colour: string): Shown => {
		try {
			const model = apply(base, changes);
			const run = Run.of(model);
			void run.series;
			return { id: key, name, model, run, wrong: '', colour };
		} catch (e) {
			return { id: key, name, model: null, run: null, wrong: calcError(e), colour };
		}
	};
	const base = $derived(before ? found?.first : found?.shared);
	const shown = $derived.by((): Shown[] => {
		if (!base || !found) return [];
		return [
			work('', t('calc.sharedName'), base, [], 'var(--ink-3)'),
			...found.versions.map((v, i) => work(v.id, v.name, base, before ? v.first_changes : v.changes, COLOURS[i % COLOURS.length])),
			...(draft ? [work(DRAFT, draft.name || t('calc.draftName'), base, $state.snapshot(draft.changes) as CalcChange[], 'var(--ink)')] : [])
		];
	});
	const at = $derived(Math.max(0, shown.findIndex((x) => x.id === picked && x.run)));
	const now = $derived(shown[at]);
	const version = $derived(found?.versions.find((v) => v.id === now?.id));
	const model = $derived(now?.model);
	const run = $derived(now?.run ? (Object.keys(tried).length ? now.run.with(tried) : now.run) : null);
	/** The same with what the reader tries, unless that breaks it. */
	const working = $derived.by(() => {
		try {
			void run?.series;
			return run;
		} catch {
			return now?.run ?? null;
		}
	});
	const broken = $derived(working !== run);
	const weights = $derived(now?.run?.weights() ?? new Map<string, [number, number]>());
	const all = $derived(new Map(model ? nodes(model).map((n) => [n.id, n]) : []));
	const outcome = $derived(model?.outcome);
	const where = $derived(path.length && path.every((p) => all.has(p)) ? path : outcome ? [outcome.id] : []);
	const answered = $derived(found?.critiques.some((c) => c.reply?.changes.length) ?? false);
	$effect(() => { if (outcome && !year) year = outcome.year; });

	/** Those of what is shown. What was said of the shared calculation holds for every version of it. */
	const received = $derived(found?.critiques.filter((c) => (c.version_id ?? '') === (now?.id ?? '')) ?? []);
	const about = (target: string) => found?.critiques.filter((c) => c.target === target && (!c.version_id || c.version_id === now?.id)) ?? [];

	const curves = $derived(shown.map((x, i) => ({ name: x.name, colour: x.colour, dashed: !i, points: (i === at ? working : x.run)?.series ?? null })));
	/** What to know before comparing the results. Nothing that the reader tries counts here. */
	const rests = $derived(shown[0]?.run ? footing(shown[0].run, found!.versions.flatMap((v) => {
		if (!before && outdated(v).length) return []; // it cannot be compared
		const run = shown.find((x) => x.id === v.id)?.run;
		return run ? [{ name: v.name, run, changed: new Set((before ? v.first_changes : v.changes).map((c) => c.id)) }] : [];
	})) : null);
	/** What the results do not count: corrections that were agreed to and not made, then critiques that nobody answered. */
	const lost = $derived(before ? [] : (found?.critiques.filter((c) => c.reply?.not_applied) ?? []));
	const waiting = $derived(before ? 0 : (found?.critiques.filter((c) => !c.reply).length ?? 0));
	/** By version: the measures that it took on only after the critiques. */
	const added = $derived(new Map(before || !base ? [] : found!.versions.flatMap((v) => {
		if (!shown.find((x) => x.id === v.id)?.run) return [];
		const l = late(base, v.first_changes, v.changes);
		return l.ids.length ? [[v.id, l] as const] : [];
	})));
	/** By version: what was corrected for everybody and that it still has in its own way. */
	const old = $derived(new Map(before ? [] : (found?.versions.filter((v) => v.behind.length).map((v) => [v.id, v] as const) ?? [])));
	const spans = $derived(new Map(shown.flatMap((x) => {
		const between = x.run && span(x.run);
		return between ? [[x.id, between] as const] : [];
	})));
	const gapOf = (x: Shown) => (x.run && shown[0]?.run ? apart(x.run, shown[0].run) : null);
	const nameIn = (x: Shown, target: string) => (x.model && nodes(x.model).find((n) => n.id === target)?.name) ?? target;
	const resultOf = (x: Shown, i: number) => (i === at ? working : x.run)?.result;

	function pick(key: string) {
		[picked, tried] = [key, {}];
		path = [];
	}
	function go(next: string[]) {
		path = next;
		requestAnimationFrame(() => {
			if (!inspector) return;
			if (inspector.getBoundingClientRect().top < 0 || innerWidth <= 900) inspector.scrollIntoView({ block: 'start' });
			inspector.querySelector('h2')?.focus({ preventScroll: true });
		});
	}
	const jump = (target: string) => working && go(working.path(target));

	async function send(c: Omit<NewCalcCritique, 'version_id'>, onShared: boolean): Promise<string> {
		if (now.id === DRAFT && draft) {
			const change = { ...c.changes![0], why: c.text };
			try {
				Run.of(apply(base!, [...($state.snapshot(draft.changes) as CalcChange[]), change])).series;
			} catch (e) {
				return calcError(e);
			}
			draft.changes.push(change);
			return '';
		}
		try {
			found = await api.criticizeCalc(id, { ...c, ...(!onShared && now.id && { version_id: now.id }) });
			return '';
		} catch (e) {
			return errorMessage(e);
		}
	}
	function start() {
		draft = { name: '', answer: '', changes: $state.snapshot(version?.changes ?? []) as CalcChange[] };
		before = false;
		[picked, tried] = [DRAFT, {}];
	}
	async function act(what: () => Promise<DebateCalculation>, then?: (c: DebateCalculation) => void) {
		error = '';
		try {
			found = await what();
			then?.(found);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const publish = (e: SubmitEvent) => {
		e.preventDefault();
		return act(() => api.addCalcVersion(id, $state.snapshot(draft!) as { name: string; answer: string; changes: CalcChange[] }), (c) => { draft = null; pick(c.versions[c.versions.length - 1].id); });
	};
	const removeVersion = () => act(async () => { await api.removeCalcVersion(id, version!.id); return api.calculation(id); }, () => pick(''));
	const removeAll = () => act(async () => { await api.removeCalculation(id); return api.calculation(id); }, () => pick(''));
	const by = (x: { author?: string; model?: string }) => x.model ?? x.author ?? t('calc.somebody');
	const nameOf = (c: CalcCritique) => (c.target ? (all.get(c.target)?.name ?? (found?.shared && nodes(found.shared).find((n) => n.id === c.target)?.name) ?? found?.versions.find((v) => v.id === c.version_id)?.changes.findLast((x) => x.id === c.target && x.name)?.name ?? c.target) : undefined);
	const formulaOf = (n: ReturnType<typeof nodes>[number]) => ('formula' in n ? n.formula : 'start' in n ? `${n.start} ; + ${n.change}` : '');
</script>

<svelte:head><title>{t('calc.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#snippet said(c: CalcCritique)}<CalcCritiqueCard debateId={id} critique={c} outcome={outcome!} onchange={(x) => (found = x)} />{/snippet}

{#if debate && found}
	<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
	<h1>{t('calc.title')}</h1>
	{#if found.shared && model && working && outcome}
		<p class="intro">{t('calc.intro')}</p>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<section class="card">
			<div class="head">
				<h2>{outcome.name}</h2>
				{#if answered && !draft}
					<div class="row" role="group" aria-label={t('calc.when')}>
						<button aria-pressed={before} onclick={() => { before = true; tried = {}; }}>{t('calc.before')}</button>
						<button aria-pressed={!before} onclick={() => { before = false; tried = {}; }}>{t('calc.after')}</button>
					</div>
				{/if}
			</div>
			{#if rests}
				<div class="rests">
					{#if lost.length}
						<p><b>{t(lost.length === 1 ? 'calc.lostOne' : 'calc.lost', { n: lost.length })}</b> {t('calc.lostWhy')}</p>
						<ul class="dots">{#each lost as c (c.id)}<li>{found.versions.find((v) => v.id === c.version_id)?.name ?? t('calc.sharedName')}{nameOf(c) ? `, ${nameOf(c)}` : ''}{#if c.was !== undefined && c.would !== undefined}{t('support.colon')} <CalcEffect was={c.was} would={c.would} {outcome} />{/if}</li>{/each}</ul>
					{/if}
					{#each shown.filter((x) => old.has(x.id) && outdated(old.get(x.id)!).length) as x (x.id)}<p><b>{t('calc.outdated', { o: x.name })}</b> {t('calc.outdatedWhy', { x: outdated(old.get(x.id)!).map((k) => nameIn(x, k)).join(' ; ') })}</p>{/each}
					{#if waiting}<p><b>{t(waiting === 1 ? 'calc.unansweredOne' : 'calc.unanswered', { n: waiting })}</b> {t('calc.lostWhy')}</p>{/if}
					<p>{t(rests.sourced === 1 ? 'calc.oneSourced' : 'calc.sourced', { n: rests.sourced, of: rests.of })}</p>
					{#if rests.heavy.length}
						<p><b>{t(rests.heavy.length === 1 ? 'calc.heavyOne' : 'calc.heavy', { n: rests.heavy.length })}</b> {t('calc.heavyWhy')}</p>
						<ul class="dots">{#each rests.heavy as h (h.value.id)}<li>{#if all.has(h.value.id)}<button class="link" onclick={() => jump(h.value.id)}>{h.value.name}</button>{:else}{h.value.name}{/if}{t('support.colon')} {t('calc.weight', ends([h.low, h.high], outcome.unit))}. {t(h.value.sought ? 'calc.sought' : 'calc.notSought')}</li>{/each}</ul>
					{/if}
					{#if rests.turn}{@const r = rests.turn}<p><b>{t('calc.unsettled')}</b> {t(r.of ? 'calc.unsettledOwn' : 'calc.unsettledWhy', { o: r.of ?? '', x: r.value.name, a: amount(r.at, r.value.unit), b: amount(r.value.value, r.value.unit), c: r.name })}</p>
					{:else if rests.compared && ![...old.values()].some((v) => outdated(v).length)}<p>{t('calc.settled')}</p>{/if}
				</div>
			{/if}
			<div class="compare">
				<CalcChart {curves} selected={at} {model} />
				<div class="versions" role="group" aria-label={t('calc.versions')}>
					<p class="soft">{t('calc.resultIn', { y: outcome.year })}{apartUnit(outcome.unit) && `, ${outcome.unit}`}</p>
					{#each shown as x, i (x.id)}
						<button aria-pressed={i === at} disabled={!x.run} onclick={() => pick(x.id)}>
							<i style:background={x.colour}></i><b>{x.name}</b><span class="n">{x.run ? listed(resultOf(x, i)!, outcome.unit) : '?'}</span>
							{#if spans.has(x.id) && !(i === at && Object.keys(tried).length)}<small>{t('calc.between', ends(spans.get(x.id)!, outcome.unit))}</small>{/if}
							{#if x.wrong}<small class="error">{x.wrong}</small>{/if}
							{#if old.has(x.id) && outdated(old.get(x.id)!).length}<small class="error">{t('calc.notComparable')}</small>
							{:else if i && x.run && shown[0].run}
								{#if useless(x.run, shown[0].run)}<small>{t('calc.useless')}</small>{/if}
								{#if gapOf(x)}{@const g = gapOf(x)!}<small>{t('calc.apart', { y: g.year, a: amount(g.mine, outcome.unit), b: amount(g.shared, outcome.unit) })}</small>{/if}
							{/if}
							{#if added.has(x.id)}{@const l = added.get(x.id)!}<small>{t('calc.late', { x: l.ids.map((k) => x.model!.values.find((v) => v.id === k)!.name).join(', ') })}{#if l.without}{' '}{t('calc.lateWithout', { a: amount(l.without.result, outcome.unit) })}{/if}</small>{/if}
						</button>
					{/each}
					{#if spans.size}<p class="soft">{t('calc.betweenWhy')}</p>{/if}
				</div>
			</div>
			{#if broken}<p class="error" role="alert">{t('calc.triedBreaks')}</p>{/if}
			{#if Object.keys(tried).length}<p class="trying">{t('calc.trying')} <button onclick={() => (tried = {})}>{t('calc.stopTrying')}</button></p>{/if}
		</section>

		<div class="two">
			<section class="card" bind:this={inspector} aria-label={t('calc.inspect')}>
				<CalcInspector {model} shared={base!} run={working} {weights} path={where} version={now.id} bind:year bind:tried own={!!version} {said}
					critiques={now.id === DRAFT ? [] : about(where[where.length - 1])} mode={now.id === DRAFT ? 'draft' : found.can_criticize && !before ? 'critique' : ''} ongo={go} onsend={send} />
				{#if !session.handle}<p class="soft">{t('calc.signIn')}</p>{/if}
			</section>
			<section class="card" aria-label={now.name}>
				<h2>{now.name}</h2>
				{#if now.id === DRAFT && draft}
					<p>{t('calc.draftHint')}</p>
					{#if draft.changes.length}
						<ul class="changes">
							{#each draft.changes as c, i (i)}
								<li><button class="link" onclick={() => jump(c.id)}>{all.get(c.id)?.name ?? c.id}</button>{#if c.why}<br /><span class="soft">{c.why}</span>{/if}</li>
							{/each}
						</ul>
						<button onclick={() => { draft!.changes.pop(); tried = {}; }}>{t('calc.undoLast')}</button>
					{/if}
					<form onsubmit={publish}>
						<label>{t('calc.versionName')}<input required maxlength="80" bind:value={draft.name} /></label>
						<label>{t('calc.versionAnswer')}<textarea required minlength="3" maxlength="2000" rows="4" bind:value={draft.answer}></textarea></label>
						<div class="row"><button class="primary" disabled={!draft.changes.length}>{t('calc.publish')}</button><button type="button" onclick={() => { draft = null; pick(''); }}>{t('calc.dropDraft')}</button></div>
					</form>
				{:else}
					<p class="answer">{version ? (before && version.first_answer) || version.answer : t('calc.sharedHint')}</p>
					{#if version?.first_answer && !before}<details><summary>{t('calc.firstAnswer')}</summary><p class="answer">{version.first_answer}</p></details>{/if}
					<p class="soft">{t('calc.writtenBy', { x: by(version ?? found) })}</p>
					{#if found.can_add && !before}<button onclick={start}>{t(version ? 'calc.startFromThis' : 'calc.start')}</button>{/if}
				{/if}

				{#each version && !before ? version.behind.filter((b) => b.why) : [] as b (b.id)}
					<p><b>{t('calc.keepsOwn', { x: nameIn(now, b.id) })}</b> {b.why} <button class="link" onclick={() => jump(b.id)}>{t('calc.seeValue')}</button></p>
				{/each}

				{#if weights.size}
					<h3>{t('calc.heaviest')}</h3>
					<ul class="weights">
						{#each [...weights].slice(0, 6) as [x, w] (x)}
							{@const n = all.get(x)!}
							<li><button onclick={() => jump(x)}><span>{n.name}</span><small>{t(`calc.kind.${kindOf(n)}`)}. {t('calc.weight', { a: amount(w[0], outcome.unit), b: amount(w[1], outcome.unit) })}</small></button></li>
						{/each}
					</ul>
				{/if}
				{#if version?.reading && !before}<details><summary>{t('calc.reading')}</summary><p class="answer">{version.reading}</p></details>{/if}
				{#if outcome.why && !version && !draft}<details><summary>{t('calc.whyOutcome')}</summary><p>{outcome.why}</p></details>{/if}
				{#if (version?.left_out ?? model.left_out).length}<details><summary>{t('calc.leftOut')}</summary><ul class="dots">{#each version?.left_out ?? model.left_out as x, i (i)}<li>{x}</li>{/each}</ul></details>{/if}

				{#if now.id !== DRAFT}
					<h3>{t('calc.received', { n: received.length })}</h3>
					{#if received.some((c) => c.was !== undefined)}<p class="soft">{t('calc.measured')}</p>{/if}
					{#each received as c (c.id)}
						<CalcCritiqueCard debateId={id} critique={c} {outcome} listed target={nameOf(c)} onopen={c.target && all.has(c.target) ? () => jump(c.target!) : undefined} onchange={(x) => (found = x)} />
					{/each}
				{/if}
				{#if version?.can_delete}<button class="link quiet" onclick={removeVersion}>{t('calc.removeVersion')}</button>
				{:else if !version && !draft && found.can_delete}<button class="link quiet" onclick={removeAll}>{t('calc.removeAll')}</button>{/if}
			</section>
		</div>

		<details class="card">
			<summary>{t('calc.allLines')}</summary>
			<div class="scroll">
				<table>
					<thead><tr><th>{t('calc.col.name')}</th><th>{t('calc.col.value', { y: year })}</th><th>{t('calc.col.formula')}</th></tr></thead>
					<tbody>
						{#each nodes(model) as n (n.id)}
							<tr><td><button class="link" onclick={() => jump(n.id)}>{n.name}</button><br /><code>{n.id}</code></td><td class="num">{amount(working.get(n.id, year), n.unit)}</td><td>{#if 'value' in n}{t(`calc.kind.${n.kind}`)}{:else}<code>{formulaOf(n)}</code>{/if}</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		</details>
	{:else if found.shared}
		<p class="error" role="alert">{shown[0]?.wrong}</p>
	{:else}
		<CalcStart debateId={id} can={found.can_write} onwritten={(c) => (found = c)} />
	{/if}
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
	.card { margin: 0 0 16px; padding: clamp(14px, 2vw, 22px); border: none; border-radius: 14px; min-width: 0; }
	.soft { font-size: .92rem; color: var(--ink-3); }
	p { overflow-wrap: anywhere; }
	h3 { margin: 22px 0 6px; }
	.head { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 10px 20px; margin-bottom: 12px; }
	.head h2 { flex: 1 1 18rem; margin: 0; }
	.head button { min-height: 44px; border-color: var(--field); }
	.head button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }
	.rests { max-width: 62rem; margin-bottom: 14px; padding: 12px 16px; border-radius: 10px; background: var(--paper); }
	.rests p { margin: 0; }
	.rests ul { margin: 4px 0 10px; }
	.rests p + p { margin-top: 6px; }
	.compare { display: grid; grid-template-columns: minmax(0, 1fr) 340px; gap: 18px; }
	.versions { display: grid; gap: 4px; align-content: start; }
	.versions .soft { margin: 0 10px; }
	.versions button { display: grid; grid-template-columns: 14px minmax(0, 1fr); gap: 2px 10px; align-items: center; min-height: 48px; padding: 8px 10px; border: none; border-radius: 10px; background: none; font-size: 1rem; text-align: left; }
	.versions button:hover { background: var(--paper); }
	.versions button[aria-pressed='true'] { background: var(--paper); box-shadow: inset 0 0 0 2px var(--ink); }
	.versions i { width: 14px; height: 14px; border-radius: 4px; }
	.versions b { line-height: 1.25; overflow-wrap: anywhere; }
	.versions .n { grid-column: 2; font-size: 1.1rem; font-weight: 700; font-variant-numeric: tabular-nums; }
	.versions small { grid-column: 2 / -1; }
	.trying { margin: 12px 0 0; }
	.two { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr); gap: 16px; align-items: start; }
	.answer { white-space: pre-line; }
	ul { list-style: none; margin: 0 0 12px; padding: 0; }
	.dots { list-style: disc; padding-left: 20px; }
	.changes li { padding: 8px 0; border-top: 1px solid var(--rule); overflow-wrap: anywhere; }
	.weights button { display: grid; gap: 2px; width: 100%; min-height: 48px; padding: 10px 4px; border: none; border-top: 1px solid var(--rule); border-radius: 0; background: none; font-size: 1rem; text-align: left; }
	.weights button:hover span { text-decoration: underline; text-underline-offset: 3px; }
	.weights small { font-size: .9rem; color: var(--ink-3); }
	form { display: grid; gap: 12px; margin-top: 16px; }
	.link { padding: 0; border: none; background: none; font-size: 1rem; text-align: left; text-decoration: underline; text-underline-offset: 3px; }
	.quiet { min-height: 44px; font-size: .92rem; color: var(--ink-3); }
	summary { padding: 10px 0; cursor: pointer; font-weight: 600; }
	details.card { padding-block: 8px; }
	.scroll { overflow-x: auto; }
	td { overflow-wrap: anywhere; }
	td .link { font-size: .95rem; }
	.num { white-space: nowrap; font-weight: 600; font-variant-numeric: tabular-nums; }
	code { font-family: var(--mono); font-size: .82rem; color: var(--ink-3); }
	@media (max-width: 900px) {
		.compare, .two { grid-template-columns: minmax(0, 1fr); }
		table { min-width: 560px; }
	}
</style>
