<script lang="ts">
	// One value, line or stock of a calculation: what it comes to, how it is worked out, where it comes from and what was
	// said of it. Its formula leads to what it uses, down to the sources. The same form criticises it, or changes it in the
	// version that the reader writes.
	import { CalcError, names, nodes, parse, words, Run, apply, type Applied, type CalcNode } from '$lib/calc';
	import { amount, calcError, isShare, isYear, kindOf, number, phrases } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcChange, CalcCritique, CalcModel, NewCalcCritique } from '$lib/types';
	import { untrack, type Snippet } from 'svelte';
	import CalcEffect from './CalcEffect.svelte';

	let { model, shared, run, weights, path, version, year = $bindable(), tried = $bindable(), mode, own, critiques, said, ongo, onsend }: {
		model: Applied; /** What all versions start from. */ shared: CalcModel; /** With what the reader tries. */ run: Run; weights: Map<string, [number, number]>;
		/** From the outcome to what is shown. */ path: string[]; /** The id of the version shown. */ version: string; year: number; tried: Record<string, number>;
		/** What the form is for; none when the reader cannot write. */ mode: 'critique' | 'draft' | ''; /** A version is shown, and not what all share. */ own: boolean;
		critiques: CalcCritique[]; said: Snippet<[CalcCritique]>; ongo: (path: string[]) => void;
		/** Gives '' once it is kept, or what went wrong. */ onsend: (c: Omit<NewCalcCritique, 'version_id'>, onShared: boolean) => Promise<string>;
	} = $props();

	const all = $derived(new Map(nodes(model).map((n) => [n.id, n])));
	const id = $derived(path[path.length - 1]);
	const node = $derived(all.get(id)!);
	const outcome = $derived(model.outcome);
	const [first, last] = $derived(model.years);
	const plain = $derived(Run.of(model));
	const isStock = $derived('change' in node);
	/** A stock is worked out from the year before. */
	const from = $derived(isStock ? Math.max(year - 1, first) : year);
	const formula = $derived(run.formulas.get(id));
	const before = $derived(shared && nodes(shared).find((n) => n.id === id));
	const used = $derived(nodes(model).filter((n) => n.id !== id && run.inputs(n.id).includes(id)));

	/** Where a value can be moved: its range and a little more. */
	const reach = $derived.by(() => {
		if (!('value' in node)) return null;
		if (isYear(node.unit)) return { min: first, max: last, step: 1 };
		const [low, high] = [node.low ?? Math.min(node.value * .5, node.value * 1.5), node.high ?? Math.max(node.value * .5, node.value * 1.5)];
		const span = high - low || Math.abs(node.value) || 1;
		let [min, max] = [low - span * .3, high + span * .3];
		if (low >= 0) min = Math.max(0, min);
		if (/^(part|share)$/i.test(node.unit) && high <= 1) max = Math.min(1, max);
		return { min, max, step: 10 ** Math.floor(Math.log10(max - min) - 2) };
	});

	let how = $state<'shift' | 'rewrite' | 'other'>('shift');
	let shift = $state(0);
	let written = $state('');
	let text = $state('');
	let url = $state('');
	let forAll = $state(false);
	let error = $state('');
	let opened = $state(false);
	let kept = $state(false);
	const source = $derived('formula' in node ? node.formula : 'change' in node ? node.change : '');
	$effect(() => {
		void [id, version, source]; // and not when somebody else writes meanwhile
		[how, shift, written, text, url, error] = ['shift', 0, source, '', '', ''];
		forAll = untrack(() => own && !node.changed);
	});
	$effect(() => { void id; kept = false; });

	/** What the form would change. None: nothing yet, or something that has no figure. */
	const change = $derived.by((): CalcChange | null => {
		if ('value' in node) return tried[id] === undefined || tried[id] === node.value ? null : { op: 'set', part: 'value', id, value: tried[id] };
		if (how === 'other') return null;
		const next = how === 'rewrite' ? written.trim() : shift ? `(${source}) * ${1 + shift / 100}` : source;
		return next === source ? null : 'formula' in node ? { op: 'set', part: 'line', id, formula: next } : { op: 'set', part: 'stock', id, change: next };
	});
	const does = $derived.by((): { was: number; would: number } | { wrong: string } | null => {
		if (!change) return null;
		try {
			const base = forAll ? shared : model;
			return { was: Run.of(base).result, would: Run.of(apply(base, [change])).result };
		} catch (e) {
			return { wrong: calcError(e) };
		}
	});
	/** A name that the shared calculation does not know cannot correct it. */
	const names_ = $derived((forAll ? nodes(shared) : nodes(model)).map((n) => ({ id: n.id, name: n.name })));

	async function send(e: SubmitEvent) {
		e.preventDefault();
		if (mode === 'draft' && !change) { error = t('calc.nothingChanged'); return; }
		const kind = 'value' in node ? 'VALUE' : 'CALCULATION';
		error = await onsend({ kind, target: id, text: text.trim(), ...(change && { changes: [change] }), ...(url.trim() && { url: url.trim() }) }, forAll);
		if (!error) {
			delete tried[id];
			[opened, text, url, how, shift, written, kept] = [false, '', '', 'shift', 0, source, true];
		}
	}
	const go = (next: string) => {
		const at = path.indexOf(next);
		ongo(at < 0 ? [...path, next] : path.slice(0, at + 1));
	};
	const name = (n: { name: string } | undefined, x: string) => n?.name ?? x;
	const range = (w: [number, number]) => ({ a: amount(w[0], outcome.unit), b: amount(w[1], outcome.unit) });
	const valueAt = (n: CalcNode, y: number) => amount(run.get(n.id, y), n.unit);
</script>

{#snippet tag(n: CalcNode)}<span class="tag {kindOf(n)}">{t(`calc.kind.${kindOf(n)}`)}</span>{#if n.changed}{' '}<span class="tag changed">{t(n.changed === 'add' ? 'calc.added' : 'calc.changed')}</span>{/if}{/snippet}

{#if path.length > 1}
	<nav aria-label={t('calc.path')}>{#each path.slice(0, -1) as p, i (p)}<button class="link" onclick={() => ongo(path.slice(0, i + 1))}>{name(all.get(p), p)}</button><span aria-hidden="true">›</span>{/each}</nav>
{/if}
{@render tag(node)}
<h2 tabindex="-1">{node.name}</h2>
<p class="value">{valueAt(node, year)}</p>

{#if 'value' in node && reach}
	<label class="wide">{t('calc.tryValue')}
		<input type="range" min={reach.min} max={reach.max} step={reach.step} value={tried[id] ?? node.value} aria-valuetext={valueAt(node, year)} oninput={(e) => (tried[id] = +e.currentTarget.value)} />
	</label>
	{#if tried[id] !== undefined}<p class="effect" role="status"><CalcEffect was={plain.result} would={run.result} {outcome} /></p>{/if}
	{#if node.low !== undefined && node.high !== undefined && node.kind !== 'decision'}
		<p>{t('calc.range', { a: amount(node.low, node.unit), b: amount(node.high, node.unit) })}{#if weights.get(id)}{' '}{t('calc.rangeWeight', { ...range(weights.get(id)!), y: outcome.year })}{/if}</p>
	{/if}
	{#if node.quote || node.url}<p>{#if node.quote}{t('calc.says', { x: node.quote })}{' '}{/if}{#if node.url}<a href={node.url} target="_blank" rel="noopener noreferrer nofollow">{t('calc.openPage')}</a>{/if}</p>{/if}
	{#if node.kind === 'assumed' && !node.url}<p class="soft">{t('calc.noSource')}</p>{/if}
	{#if node.sought && !node.url}<p class="soft">{t('calc.sought')}</p>{/if}
{:else if formula}
	<label class="wide">{t('calc.inThe', { y: year })}<input type="range" min={first} max={last} step="1" bind:value={year} /></label>
	<div class="formula">
		{#if isStock && 'start' in node}<span>{t('calc.yearBefore')}</span> + {:else}={' '}{/if}
		{#each words(formula, phrases(from, first), last - first) as w, i (i)}{#if 'id' in w}<button onclick={() => go(w.id)}>{name(all.get(w.id), w.id)}</button>{:else}{w.text}{/if}{/each}
		{#if 'start' in node}<br /><span>{t('calc.startsWith', { y: first })}</span>{' '}{#each words(parse(node.start), phrases(first, first), last - first) as w, i (i)}{#if 'id' in w}<button onclick={() => go(w.id)}>{name(all.get(w.id), w.id)}</button>{:else}{w.text}{/if}{/each}{/if}
	</div>
	<ul class="inputs">
		{#each names(formula) as x (x)}
			{@const n = all.get(x)}
			{#if n}
				<li><button onclick={() => go(x)}>
					<span>{n.name} {@render tag(n)}</span><b>{valueAt(n, from)}</b>
					{#if weights.get(x)}<small>{t('calc.weight', range(weights.get(x)!))}</small>{/if}
				</button></li>
			{/if}
		{/each}
	</ul>
	{#if isStock && year > first}<p class="soft">{t('calc.valuesOf', { a: from, b: year })}</p>{/if}
	<details><summary>{t('calc.asWritten')}</summary><p class="mono">{'start' in node ? `${t('calc.startsWith', { y: first })} ${node.start}\n+ ` : ''}{source}</p></details>
{/if}
{#if node.note}<p class="soft">{node.note}</p>{/if}

{#if node.changed}
	{#if node.why}<p><strong>{t(node.changed === 'add' ? 'calc.whyAdded' : 'calc.whyChanged')}</strong> {node.why}</p>{/if}
	{#if before}
		<details><summary>{t('calc.seeShared')}</summary><p class:mono={!('value' in before)}>{'value' in before ? amount(before.value, before.unit) : 'formula' in before ? before.formula : before.change}</p></details>
	{/if}
{/if}
{#if used.length}<p class="soft uses">{t('calc.usedBy')}{' '}{#each used as n, i (n.id)}{i ? ', ' : ''}<button class="link" onclick={() => ongo(run.path(n.id))}>{n.name}</button>{/each}</p>{/if}

{#each critiques as c (c.id)}{@render said(c)}{/each}
{#if kept}<p role="status" class="notice">{t(mode === 'draft' ? 'calc.keptDraft' : 'calc.keptCritique')}</p>{/if}

{#if mode}
	<details class="form" bind:open={opened}>
		<summary>{t(mode === 'draft' ? 'calc.changeThis' : 'calc.criticizeThis')}</summary>
		<form onsubmit={send}>
			{#if 'value' in node}
				<p>{t('calc.instead')} <strong>{valueAt(node, year)}</strong><br /><span class="soft">{t('calc.useSlider')}</span></p>
			{:else}
				<label>{t('calc.whatWrong')}
					<select bind:value={how}>
						<option value="shift">{t('calc.how.shift')}</option><option value="rewrite">{t('calc.how.rewrite')}</option>
						{#if mode === 'critique'}<option value="other">{t('calc.how.other')}</option>{/if}
					</select>
				</label>
				{#if how === 'shift'}
					<label>{t('calc.shiftBy', { x: `${shift > 0 ? '+' : ''}${shift}` })}<input type="range" min="-50" max="50" step="5" bind:value={shift} /></label>
				{:else if how === 'rewrite'}
					<label>{t('calc.formula')}<textarea class="mono" rows="4" maxlength="1000" spellcheck="false" bind:value={written}></textarea></label>
					<details><summary>{t('calc.language')}</summary>
						<p class="soft">{t('calc.languageHelp')}</p>
						<ul class="soft names">{#each names_ as n (n.id)}<li><code>{n.id}</code> {n.name}</li>{/each}</ul>
					</details>
				{/if}
			{/if}
			{#if mode === 'critique' && own && !node.changed}<label class="inline"><input type="checkbox" bind:checked={forAll} /> {t('calc.forAll')}</label>{/if}
			{#if does}<p class="effect" role="status">{#if 'wrong' in does}<span class="error">{does.wrong}</span>{:else}<CalcEffect {...does} {outcome} />{/if}</p>{/if}
			<label>{t('calc.why')}<textarea rows="3" minlength="3" maxlength={mode === 'draft' ? 1500 : 3000} required bind:value={text}></textarea></label>
			{#if mode === 'critique'}<label>{t('calc.page')}<input type="url" maxlength="2000" placeholder="https://" bind:value={url} /></label>{/if}
			{#if error}<p class="error" role="alert">{error}</p>{/if}
			<button class="primary" disabled={!!does && 'wrong' in does}>{t(mode === 'draft' ? 'calc.keepChange' : 'calc.sendCritique')}</button>
		</form>
	</details>
{/if}

<style>
	nav { display: flex; flex-wrap: wrap; align-items: center; gap: 0 8px; margin-bottom: 6px; }
	h2 { margin: 8px 0 0; font-size: 1.35rem; outline: none; overflow-wrap: anywhere; }
	p { max-width: 46rem; margin: 0 0 12px; overflow-wrap: anywhere; }
	.value { margin: 6px 0; font-size: 2.1rem; font-weight: 700; letter-spacing: -.03em; line-height: 1.15; font-variant-numeric: tabular-nums; }
	.soft { font-size: .92rem; color: var(--ink-3); }
	.effect { font-weight: 600; }
	.wide { margin: 8px 0; font-size: .95rem; }
	input[type='range'] { display: block; height: 44px; padding: 0; border: none; background: none; accent-color: var(--ink); }
	.tag { display: inline-block; padding: 1px 8px; border-radius: 6px; font-size: .82rem; font-weight: 600; white-space: nowrap; color: var(--claim-ink); background: #dfe3e8; }
	.tag.decision { background: #d9c9f5; }
	.tag.sourced { background: var(--claim-0); }
	.tag.estimated { background: var(--claim-1); }
	.tag.assumed { background: var(--claim-2); }
	.tag.changed { background: var(--claim-3); }
	.formula { margin: 12px 0; padding: 14px; border-radius: 10px; background: var(--paper); line-height: 2.2; overflow-wrap: anywhere; }
	.formula button { min-height: 32px; margin: 2px 0; padding: 3px 9px; border-color: var(--field); font-size: .95rem; font-weight: 500; line-height: 1.35; text-align: left; }
	.formula button:hover { border-color: var(--ink); }
	ul { list-style: none; margin: 0 0 14px; padding: 0; }
	.inputs button { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; width: 100%; min-height: 48px; padding: 10px 4px; border: none; border-top: 1px solid var(--rule); border-radius: 0; background: none; font-size: 1rem; text-align: left; }
	.inputs button:hover span { text-decoration: underline; text-underline-offset: 3px; }
	.inputs b { white-space: nowrap; font-variant-numeric: tabular-nums; }
	.inputs small { grid-column: 1 / -1; font-size: .9rem; color: var(--ink-3); }
	.link { min-height: 32px; padding: 0; border: none; background: none; font-size: .92rem; text-align: left; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	summary { min-height: 44px; display: list-item; padding: 10px 0; cursor: pointer; font-size: .95rem; }
	.form > summary { font-size: 1rem; font-weight: 700; }
	details p.mono { white-space: pre-line; }
	.names { max-height: 220px; overflow-y: auto; }
	.names li { padding: 3px 0; overflow-wrap: anywhere; }
	form { display: grid; gap: 14px; }
	form p { margin: 0; }
	form button { min-height: 44px; justify-self: start; }
	select { min-height: 44px; }
</style>
