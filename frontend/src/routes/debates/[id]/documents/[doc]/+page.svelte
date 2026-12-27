<script lang="ts">
	// A document of a private debate, as it is read: its paragraphs, or the cells of its sheets. What claims quote is
	// marked in it, and a passage or some cells can be quoted for another one.
	import { tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { aboutOf, columnName, linkTo, readBlock, within } from '$lib/documents';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, DocumentCitation, DocumentPart } from '$lib/types';
	import { closedBy } from '$lib/writing.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const BEFORE = 10; // what is shown above the place that a link leads to
	const PART = 200; // passages that the server gives at once, and twice its rows
	const MOST = 100; // places that a search gives

	const id = $derived(page.params.id as string);
	const doc = $derived(page.params.doc as string);
	const at = $derived(Number(page.url.searchParams.get('at')) || 0);
	const cells = $derived(readBlock(page.url.searchParams.get('cells') ?? ''));
	let debate = $state<Debate | null>(null);
	let part = $state<DocumentPart | null>(null);
	let claims = $state<{ id: string; text: string }[]>([]);
	let sheet = $state(1);
	let find = $state('');
	let found = $state(false); // only what was searched for is shown
	let error = $state('');

	let quoting = $state(0); // the passage that is being quoted, or -1 for cells
	let words = $state('');
	let block = $state('');
	let claim = $state('');
	let failed = $state('');
	let busy = $state(false);

	const table = $derived(!!part?.document.sheets.length);
	const open = $derived(!!session.handle && !!debate && !closedBy(debate));
	const chosen = $derived(quoting === -1 ? readBlock(block) : cells);
	const first = $derived((table ? part?.rows[0]?.number : part?.passages[0]?.position) ?? 1);
	const quoted = $derived(part?.citations.filter((c) => c.sheet === sheet) ?? []);
	const shown = $derived(table ? (part?.rows.length ?? 0) : (part?.passages.length ?? 0));

	const read = (more: { from?: number; find?: string } = {}) => api.readDocument(id, doc, { ...(table || page.url.searchParams.has('sheet') ? { sheet } : {}), ...more });
	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const start = () => act(async () => {
		found = false;
		find = '';
		part = await read({ from: Math.max(1, (cells?.row ?? at) - BEFORE) });
		await tick();
		document.querySelector('.here')?.scrollIntoView({ block: 'center' });
	});
	$effect(() => {
		void session.handle;
		const url = page.url;
		untrack(() => {
			part = null;
			quoting = 0;
			sheet = Number(url.searchParams.get('sheet')) || 1;
			claim = url.searchParams.get('claim') ?? '';
			start();
		});
		api.getDebate(id).then((d) => (debate = d), () => {});
		api.graph(id).then((g) => (claims = g.nodes.filter((n) => n.type === 'STATEMENT' && n.status !== 'RETRACTED').map((n) => ({ id: n.id, text: n.label }))), () => {});
	});

	const search = (e: SubmitEvent) => {
		e.preventDefault();
		act(async () => {
			part = await read({ find: find.trim() });
			found = true;
			quoting = 0;
		});
	};
	const more = () => act(async () => {
		const next = await read({ from: part!.next });
		part = { ...next, passages: [...part!.passages, ...next.passages], rows: [...part!.rows, ...next.rows] };
	});
	const previous = () => act(async () => {
		const was = first;
		const before = await read({ from: Math.max(1, was - (table ? PART / 2 : PART)) });
		part = {
			...part!, passages: [...before.passages.filter((p) => p.position < was), ...part!.passages],
			rows: [...before.rows.filter((r) => r.number < was), ...part!.rows]
		};
	});
	function turn(n: number) {
		sheet = n;
		quoting = 0;
		block = '';
		act(async () => {
			part = await read();
			found = false;
			find = '';
		});
	}

	async function quote(position: number, text = '') {
		// The words selected in the passage, if any.
		const selection = getSelection();
		const inside = document.getElementById(`p-${position}`);
		const some = selection && !selection.isCollapsed && inside?.contains(selection.anchorNode) && inside.contains(selection.focusNode) ? selection.toString().trim() : '';
		quoting = position;
		words = some || text;
		failed = '';
		await tick();
		document.getElementById('quoted')?.focus();
	}
	/** The first cell pressed, then the one at the opposite corner. */
	function press(e: MouseEvent) {
		const cell = (e.target as HTMLElement).closest<HTMLElement>('td[data-cell]')?.dataset.cell;
		if (quoting === -1 && cell) block = !block || block.includes(':') || !readBlock(block) ? cell : `${block}:${cell}`;
	}
	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		failed = '';
		try {
			await api.citeDocument(id, doc, quoting === -1 ? { statement_id: claim, sheet, cells: block } : { statement_id: claim, position: quoting, quote: words });
			quoting = 0;
			block = '';
			await refresh();
		} catch (err) {
			failed = errorMessage(err);
		}
		busy = false;
	}
	const refresh = async () => {
		const { document, citations } = await read();
		part = { ...part!, document, citations };
	};
	const unquote = (c: DocumentCitation) => act(async () => {
		await api.removeDocumentCitation(id, c.id);
		await refresh();
	});
	const saveFile = () => act(async () => {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(await api.documentFile(id, doc));
		a.download = part!.document.name;
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
	});

	/** The text of a passage, in pieces: what is quoted in it is marked. */
	function pieces(text: string, position: number): { text: string; marked: boolean }[] {
		const marked = new Array<boolean>(text.length).fill(false);
		for (const c of part!.citations) {
			if (c.position !== position || !c.quote) continue;
			// A quote has single spaces where the document may have a line break.
			const m = new RegExp(c.quote.split(' ').map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+')).exec(text);
			if (m) marked.fill(true, m.index, m.index + m[0].length);
		}
		const out: { text: string; marked: boolean }[] = [];
		for (let i = 0, from = 0; i < text.length; i++) {
			if (i + 1 < text.length && marked[i + 1] === marked[i]) continue;
			out.push({ text: text.slice(from, i + 1), marked: marked[i] });
			from = i + 1;
		}
		return out;
	}
</script>

<svelte:head><title>{part ? `${part.document.name} · ` : ''}Elenchi</title></svelte:head>

{#snippet form()}
	<form onsubmit={save}>
		{#if claims.length}
			{#if quoting === -1}
				<label>{t('docs.cells')}<input id="quoted" bind:value={block} maxlength="30" required autocomplete="off" aria-describedby="cells-hint" /></label>
				<p id="cells-hint" class="muted">{t('docs.cellsHint')}</p>
			{:else}<label>{t('docs.words')}<textarea id="quoted" bind:value={words} rows="4" maxlength="5000" required></textarea></label>{/if}
			<label>{t('docs.claim')}
				<select bind:value={claim} required>
					<option value="" disabled>{t('common.choose')}</option>
					{#each claims as c (c.id)}<option value={c.id}>{c.text.length > 140 ? `${c.text.slice(0, 139)}…` : c.text}</option>{/each}
				</select>
			</label>
			{#if failed}<p class="error" role="alert">{failed}</p>{/if}
			<div class="row"><button class="primary" type="submit" disabled={busy}>{t('docs.save')}</button><button type="button" onclick={() => (quoting = 0)}>{t('docs.cancel')}</button></div>
		{:else}
			<p>{t('docs.noClaim')}</p>
			<div class="row"><button type="button" onclick={() => (quoting = 0)}>{t('docs.cancel')}</button></div>
		{/if}
	</form>
{/snippet}

{#snippet quotes(list: DocumentCitation[])}
	{#if list.length}
		<ul class="quotes">
			{#each list as c (c.id)}
				<li>
					{#if c.cells}<a href={linkTo(c)}>{c.cells}</a>{' · '}{/if}{t('docs.quotedFor')} <a href="/statements/{c.statement_id}">{c.claim}</a>
					{#if c.removable && open}<button onclick={() => unquote(c)}>{t('docs.unquote')}</button>{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

<a class="crumb" href="/debates/{id}?tab=documents">{t('docs.back')}</a>
{#if part}
	{@const d = part.document}
	<header>
		<div>
			<h1>{d.name}</h1>
			<p class="muted">{aboutOf(d)}</p>
			{#if d.url}<p><a href={d.url} target="_blank" rel="noopener noreferrer nofollow">{t('docs.original')}</a> <span class="muted">{t('docs.asCopied')}</span></p>{/if}
		</div>
		<button onclick={saveFile}>{t('docs.download')}</button>
	</header>
	<form class="find" role="search" onsubmit={search}>
		<label>{t('docs.find')}<input type="search" bind:value={find} minlength="2" maxlength="100" required /></label>
		<button type="submit">{t('docs.findBtn')}</button>
		{#if found}<button type="button" onclick={start}>{t('docs.all')}</button>{/if}
	</form>
	<p role="status" class:visually-hidden={!found}>{found ? (shown >= MOST ? t('docs.foundMost', { n: shown }) : shown ? t('docs.found', { n: shown }) : t('docs.findNone')) : ''}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if d.sheets.length > 1}
		<div class="sheets" role="group" aria-label={t('docs.sheets', { n: d.sheets.length })}>
			{#each d.sheets as s, i (i)}<button aria-pressed={sheet === i + 1} onclick={() => turn(i + 1)}>{s.name}</button>{/each}
		</div>
	{/if}

	<section class="card" aria-label={d.name}>
		{#if table && open}
			{#if quoting === -1}{@render form()}
			{:else}<button onclick={() => quote(-1)}>{t('docs.citeCells')}</button>{/if}
		{/if}
		{#if table}{@render quotes(quoted)}{/if}
		{#if !found && first > 1}<button class="more" onclick={previous}>{t('docs.previous')}</button>{/if}
		{#if table}
			{#if part.rows.length}
				<!-- Pressing cells is a shortcut: the field above takes the same, from the keyboard. -->
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
				<div class="cells">
					<table class:choosing={quoting === -1} onclick={press} aria-label={t('docs.table', { x: d.sheets[sheet - 1]?.name ?? '' })}>
						<thead><tr><th></th>{#each { length: d.sheets[sheet - 1]?.columns ?? 0 } as _, i (i)}<th scope="col">{columnName(i + 1)}</th>{/each}</tr></thead>
						<tbody>
							{#each part.rows as r (r.number)}
								<tr class:here={cells?.row === r.number}>
									<th scope="row">{r.number}</th>
									{#each { length: d.sheets[sheet - 1]?.columns ?? 0 } as _, i (i)}
										<td data-cell="{columnName(i + 1)}{r.number}" class:quoted={quoted.some((c) => within(readBlock(c.cells ?? ''), i + 1, r.number))} class:chosen={within(chosen, i + 1, r.number)}>{r.cells[i] ?? ''}</td>
									{/each}
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		{:else}
			{#each part.passages as p, i (p.position)}
				{#if p.page && p.page !== part.passages[i - 1]?.page}<p class="page muted">{t('docs.page', { n: p.page })}</p>{/if}
				<div class="passage" class:here={p.position === at}>
					<span class="number muted">{t('docs.paragraph', { n: p.number })}</span>
					<div>
						<!-- Without a line break between the pieces: each would show as a space. -->
						<p id="p-{p.position}" class:title={p.title}>{#each pieces(p.text, p.position) as x}{#if x.marked}<mark>{x.text}</mark>{:else}{x.text}{/if}{/each}</p>
						{@render quotes(part.citations.filter((c) => c.position === p.position))}
						{#if quoting === p.position}{@render form()}{/if}
					</div>
					{#if open && quoting !== p.position}<button aria-label={t('docs.citeName', { n: p.number })} onclick={() => quote(p.position, p.text)}>{t('docs.cite')}</button>{/if}
				</div>
			{/each}
		{/if}
		{#if part.next}<button class="more" onclick={more}>{t('docs.more')}</button>{/if}
	</section>
{:else if error}<p class="error" role="alert">{error}</p>
{:else}<Skeleton variant="header" /><Skeleton variant="lines" count={6} />{/if}

<style>
	.crumb { display: inline-block; margin-bottom: 14px; color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	h1, p, ul { margin: 0; }
	h1 { font-size: clamp(1.4rem, 3vw, 1.9rem); overflow-wrap: anywhere; }
	header { display: flex; flex-wrap: wrap; gap: 12px 28px; align-items: center; justify-content: space-between; }
	header > div { flex: 1 1 320px; min-width: 0; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	button:not(.primary) { border-color: var(--field); background: transparent; }
	label { font-size: 1rem; }
	.find { display: flex; flex-wrap: wrap; gap: 10px; align-items: flex-end; margin: 18px 0 12px; }
	.find label { flex: 0 1 24rem; margin: 0; }
	.find input { min-height: 44px; }
	.sheets { display: flex; flex-wrap: wrap; gap: 8px; margin: 12px 0; }
	.sheets button { border-radius: 999px; }
	.sheets button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }

	section { display: grid; gap: 10px; justify-items: start; margin-top: 12px; padding: clamp(16px, 2.4vw, 28px); border: none; border-radius: 14px; }
	.page { padding-top: 14px; font-weight: 600; }
	.passage { display: grid; grid-template-columns: 3rem minmax(0, 46rem) auto; gap: 4px 14px; align-items: start; width: 100%; padding: 4px 0; border-radius: 6px; }
	.passage > div { display: grid; gap: 8px; }
	.passage p { line-height: 1.6; white-space: pre-line; overflow-wrap: anywhere; }
	.passage .title { font-weight: 700; }
	.passage > button { justify-self: end; min-height: 32px; padding: 0 12px; font-size: .92rem; }
	.number { padding-top: 4px; font-size: .85rem; white-space: nowrap; }
	.here { scroll-margin: 96px; }
	.passage.here { outline: 2px solid var(--ink); outline-offset: 6px; }
	mark { background: var(--claim-2); color: var(--claim-ink); }

	.quotes { display: grid; gap: 6px; padding: 0; list-style: none; color: var(--ink-3); overflow-wrap: anywhere; }
	.quotes button { min-height: 28px; margin-left: 6px; padding: 0; border: none; font-weight: 400; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	section form { display: grid; gap: 12px; width: 100%; max-width: 46rem; padding: 14px 16px; border-radius: 10px; background: var(--paper); }
	section form input, section form select { min-height: 44px; }
	textarea { min-height: 0; }

	.cells { width: 100%; max-height: 75vh; overflow: auto; }
	table { width: auto; }
	th, td { border: 1px solid var(--rule); }
	td { max-width: 22rem; overflow-wrap: break-word; }
	thead th { position: sticky; top: 0; background: var(--surface); text-align: center; }
	.choosing td { cursor: cell; }
	td.quoted { background: var(--claim-2); color: var(--claim-ink); }
	td.chosen { box-shadow: inset 0 0 0 2px var(--ink); }

	@media (max-width: 640px) {
		.passage { grid-template-columns: minmax(0, 1fr) auto; }
		.passage > div { grid-column: 1 / -1; grid-row: 2; }
	}
</style>
