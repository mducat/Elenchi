<script lang="ts">
	// The documents that a group linked to its private debate: add one, open it to read and quote it, delete it.
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { lengthOf, sizeOf } from '$lib/documents';
	import { day, t } from '$lib/i18n.svelte';
	import type { DebateDocument } from '$lib/types';
	import SentDocuments from './SentDocuments.svelte';

	let { debateId, documents, open, claim, onchange }: {
		debateId: string; documents: DebateDocument[];
		/** Documents can be added. */
		open: boolean;
		/** What the reader came to quote a document for. */
		claim: string;
		onchange: () => unknown;
	} = $props();

	const FATE = ['where', 'who', 'models', 'delete'] as const;
	let input = $state<HTMLInputElement | null>(null);
	let reading = $state('');
	let said = $state('');
	let error = $state('');
	let leaving = $state(''); // the one that is about to be deleted

	async function add() {
		const file = input?.files?.[0];
		if (!file) return;
		error = said = '';
		reading = file.name;
		try {
			const d = await api.addDocument(debateId, file);
			said = t('docs.added', { x: d.name });
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
		reading = '';
		if (input) input.value = ''; // the same file can be tried again
	}
	async function remove(id: string) {
		error = said = '';
		try {
			await api.deleteDocument(debateId, id);
			leaving = '';
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function allow(d: DebateDocument, box: HTMLInputElement) {
		error = said = '';
		try {
			await api.letAgentsRead(debateId, d.id, box.checked);
			said = t(box.checked ? 'docs.nowRead' : 'docs.nowHidden', { x: d.name });
			await onchange();
		} catch (e) {
			box.checked = d.for_agents;
			error = errorMessage(e);
		}
	}
	async function ask(id: string) {
		leaving = id;
		await tick();
		document.getElementById(`keep-${id}`)?.focus();
	}
</script>

<section class="card" aria-labelledby="docs-h">
	<div class="top">
		<div>
			<h2 id="docs-h">{t('docs.title')}</h2>
			<p class="muted">{t('docs.hint')}</p>
		</div>
		{#if open}
			<div class="add">
				<input bind:this={input} type="file" accept=".pdf,.docx,.xlsx,.csv,.txt,.md" hidden onchange={add} aria-label={t('docs.add')} />
				<button class="primary" disabled={!!reading} aria-describedby="docs-kinds" onclick={() => input?.click()}>{t('docs.add')}</button>
			</div>
		{/if}
	</div>
	{#if open}<p id="docs-kinds" class="muted">{t('docs.kinds')}</p>{/if}
	<p role="status" class:visually-hidden={!reading && !said}>{reading ? t('docs.reading', { x: reading }) : said}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if documents.length}
		<ul>
			{#each documents as d (d.id)}
				<li>
					<div class="line">
						<div>
							<h3><a href="/debates/{debateId}/documents/{d.id}{claim ? `?claim=${claim}` : ''}">{d.name}</a></h3>
							<p class="muted">{[lengthOf(d), sizeOf(d.size), t('docs.by', { x: d.added_by, date: day(d.created_at) }), ...(d.citations ? [t('docs.cited', { n: d.citations })] : [])].filter(Boolean).join(' · ')}</p>
						</div>
						{#if d.removable && leaving !== d.id}<button aria-label={t('docs.deleteName', { x: d.name })} onclick={() => ask(d.id)}>{t('docs.delete')}</button>{/if}
					</div>
					{#if d.removable}<label class="agents"><input type="checkbox" role="switch" checked={d.for_agents} onchange={(e) => allow(d, e.currentTarget)} aria-label={t('docs.forAgentsName', { x: d.name })} />{t('docs.forAgents')}</label>
					{:else}<p class="muted agents">{t(d.for_agents ? 'docs.forAgents' : 'docs.hidden')}</p>{/if}
					{#if leaving === d.id}
						<div class="sure">
							<p>{t('docs.deleteSure', { x: d.name })}{#if d.for_agents}{' '}{t('docs.deleteSent')}{/if}</p>
							<div class="row"><button class="danger" onclick={() => remove(d.id)}>{t('docs.deleteYes')}</button><button id="keep-{d.id}" onclick={() => (leaving = '')}>{t('docs.deleteNo')}</button></div>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}<p>{t('docs.none')}</p>{/if}

	<SentDocuments {debateId} version={documents} />
	<details open={!documents.length}>
		<summary>{t('docs.fate')}</summary>
		<dl>{#each FATE as f (f)}<div><dt>{t(`docs.fate.${f}`)}</dt><dd>{t(`docs.fate.${f}.x`)}</dd></div>{/each}</dl>
	</details>
</section>

<style>
	section { display: grid; gap: 14px; }
	h2, h3, p, ul, dl, dd { margin: 0; }
	h2 { font-size: 1.3rem; }
	h3 { font-size: 1.1rem; letter-spacing: 0; overflow-wrap: anywhere; }
	h3 a { color: var(--ink); text-underline-offset: 3px; }
	.top { display: flex; flex-wrap: wrap; gap: 12px 28px; align-items: center; justify-content: space-between; }
	.top > div:first-child { flex: 1 1 320px; }
	ul { padding: 0; list-style: none; }
	li { padding: 14px 0; border-top: 1px solid var(--rule); }
	.line { display: flex; flex-wrap: wrap; gap: 8px 20px; align-items: center; justify-content: space-between; }
	.line > div { flex: 1 1 260px; min-width: 0; }
	.agents { display: inline-flex; gap: 10px; align-items: center; min-height: 28px; margin-top: 6px; }
	.agents input { flex: none; width: 20px; height: 20px; margin: 0; }
	.sure { display: grid; gap: 12px; margin-top: 12px; padding: 14px 16px; border-radius: 10px; background: var(--paper); overflow-wrap: anywhere; }
	.sure p { max-width: 46rem; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	button:not(.primary, .danger) { border-color: var(--field); background: transparent; }
	summary { min-height: 28px; cursor: pointer; font-weight: 600; }
	dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 16px 32px; margin-top: 12px; }
	dt { font-weight: 600; }
	dd { color: var(--ink-3); }
</style>
