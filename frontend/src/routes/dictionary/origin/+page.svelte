<script lang="ts">
	// Where a notion comes from: its definition, that of each of its words, and so on down to
	// the basic notions, which are understood without a definition.
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { VocabularyDefinition } from '$lib/types';
	import type { LinkStyle } from '$lib/vocabulary';
	import DictionaryScreen from '$lib/components/DictionaryScreen.svelte';
	import VocabularyGraph, { type VocabularyShape } from '$lib/components/VocabularyGraph.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const ALL = 99;
	const STYLES = new Map<string, LinkStyle>([['RESTS_ON', { color: '--ink-3', line: 'solid' }]]);

	const key = $derived(page.url.searchParams.get('of') ?? '');
	let entries = $state.raw<VocabularyDefinition[] | null>(null);
	let error = $state('');
	let depth = $state(2);
	let picked = $state<string | null>(null);

	$effect(() => {
		const k = key;
		let live = true;
		entries = null;
		picked = null;
		error = '';
		api.vocabularyOrigin(k)
			.then((r) => live && (entries = r))
			.catch((e) => live && (error = errorMessage(e)));
		return () => (live = false);
	});

	const byKey = $derived(new Map((entries ?? []).map((e) => [e.key, e])));
	const root = $derived(entries?.[0]);
	const read = $derived((picked && byKey.get(picked)) || root);
	const drawn = $derived((entries ?? []).filter((e) => e.distance <= depth));
	const drawnKeys = $derived(new Set(drawn.map((e) => e.key)));
	const basics = $derived((entries ?? []).filter((e) => e.basic).length);

	const shapeOf = (e: VocabularyDefinition): VocabularyShape => (e.kind === 'ACTION' ? 'action' : e.kind === 'WORD' ? 'word' : 'concept');
	const nodes = $derived(drawn.map((e) => ({ id: e.key, label: e.name, shape: shapeOf(e), basic: e.basic })));
	// The words of the last row are not followed, nor those of a basic notion.
	const edges = $derived(
		drawn.filter((e) => e.distance < depth && !e.basic)
			.flatMap((e) => [...new Set(e.words.map((w) => w.target))].map((target) => ({ source: e.key, target, type: 'RESTS_ON', directed: true })))
	);

	/** A definition cut into plain text and words that lead somewhere (offsets are code points). */
	function parts(e: VocabularyDefinition): { text: string; target?: string }[] {
		const chars = Array.from(e.definition);
		const out: { text: string; target?: string }[] = [];
		let at = 0;
		for (const w of e.words) {
			out.push({ text: chars.slice(at, w.start).join('') }, { text: chars.slice(w.start, w.end).join(''), target: w.target });
			at = w.end;
		}
		return [...out, { text: chars.slice(at).join('') }];
	}

	const open = (k: string) => goto(`/dictionary/origin?of=${encodeURIComponent(k)}`, { noScroll: true });
	/** A word shown in the graph is read there; one that is not becomes the new start. */
	const follow = (k: string) => (drawnKeys.has(k) ? (picked = k) : open(k));
</script>

<svelte:head><title>{root ? t('origin.title', { w: root.name }) : t('origin.open')} · Elenchi</title></svelte:head>

<DictionaryScreen>
	{#snippet side()}
		<a class="small" href={root && root.kind !== 'WORD' ? `/dictionary?focus=${encodeURIComponent(root.key)}` : '/dictionary'}>← {t('dict.title')}</a>
		<h1>{root ? t('origin.title', { w: root.name }) : t('origin.open')}</h1>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if root && read}
			{#if entries!.length > 1}
				<p class="small muted">{t('origin.summary', { n: entries!.length - 1, b: basics })}</p>
				<label class="inline small">{t('dict.distance')}
					<select bind:value={depth}>
						{#each [1, 2, 3, 4] as n}<option value={n}>{t('origin.steps', { n })}</option>{/each}
						<option value={ALL}>{t('origin.all')}</option>
					</select>
				</label>
			{/if}
			<section class="term" aria-live="polite">
				<h2>{read.name}</h2>
				{#if read.definition}
					<p>{#each parts(read) as p}{#if p.target}<button class="link" onclick={() => follow(p.target!)}>{p.text}</button>{:else}{p.text}{/if}{/each}</p>
				{/if}
				{#if read.basic}<p class="small basic">{t('origin.basic')}</p>
				{:else if read.steps}<p class="small muted">{t('origin.away', { n: read.steps })}</p>{/if}
				{#if read !== root && !read.basic}<button onclick={() => open(read!.key)}>{t('origin.start')}</button>{/if}
			</section>
			<ul class="legend small">
				<li><span class="box"></span>{t('dict.concept')}</li>
				<li><span class="box action"></span>{t('dict.action')}</li>
				<li><span class="box word"></span>{t('origin.word')}</li>
				<li><span class="box base"></span>{t('origin.basicShort')}</li>
			</ul>
			<p class="small muted">{t('origin.note')}</p>
		{:else if !error}
			<Skeleton variant="lines" count={2} />
			<div class="term"><Skeleton variant="lines" count={4} /></div>
		{/if}
	{/snippet}

	{#snippet canvas()}
		{#if entries}
			<VocabularyGraph {nodes} {edges} styles={STYLES} centre={root!.key} selected={read!.key} layered
				onselect={(id) => (picked = id)} onopen={open} />
		{:else if !error}<Skeleton variant="nodes" />{/if}
	{/snippet}
</DictionaryScreen>

<style>
	label.inline { display: flex; }
	select { width: auto; }
	.basic { color: var(--ok); font-weight: 600; }
	.legend { display: grid; gap: .35rem; margin-bottom: 0; padding: 0; list-style: none; }
	.legend li { display: flex; align-items: center; gap: .5rem; }
	.box { flex: none; width: 28px; height: 16px; border: 2px solid var(--ink-3); border-radius: 4px; }
	.box.action { border-radius: 50%; }
	.box.word { border-width: 1px; }
	.box.base { border: 4px double var(--ok); }
</style>
