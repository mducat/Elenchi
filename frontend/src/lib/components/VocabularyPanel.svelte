<script lang="ts">
	// The dictionary of meanings used to recognise the same claim in other words. The common
	// one is shared by all debates; participants add words for this debate only.
	import { api, errorMessage } from '$lib/api';
	import { t, quoted } from '$lib/i18n.svelte';
	import type { VocabularyRelation, VocabularyTerm } from '$lib/types';
	import { writer } from '$lib/writing.svelte';
	import Skeleton from './Skeleton.svelte';

	let { debateId }: { debateId: string } = $props();
	const RELATIONS: VocabularyRelation[] = ['SAME_AS', 'BROADER', 'PART_OF', 'NEW'];

	let terms = $state<VocabularyTerm[]>([]);
	let loaded = $state(false);
	let label = $state('');
	let relation = $state<VocabularyRelation>('SAME_AS');
	let target = $state('');
	let place = $state(false);
	let error = $state('');

	async function load() {
		try {
			terms = await api.vocabulary(debateId);
			loaded = true;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void debateId;
		loaded = false;
		load();
	});

	const name = (term: VocabularyTerm) => term.labels[0]?.text ?? term.key;
	const byName = (a: VocabularyTerm, b: VocabularyTerm) => name(a).localeCompare(name(b));
	const nameOf = (key: string) => {
		const found = terms.find((x) => x.key === key);
		return found ? name(found) : key;
	};
	const things = $derived(terms.filter((x) => x.kind === 'CONCEPT').sort(byName));
	// Only things can be a kind or a part of something.
	const actions = $derived(relation === 'SAME_AS' ? terms.filter((x) => x.kind === 'ACTION').sort(byName) : []);
	$effect(() => {
		if (target && ![...things, ...actions].some((x) => x.key === target)) target = '';
	});

	const added = $derived(terms.flatMap((term) => term.labels.filter((l) => !l.shared).map((l) => ({ term, l }))));
	const common = $derived(terms.filter((x) => x.labels.some((l) => l.shared)).sort(byName));

	function meaning(term: VocabularyTerm, text: string): string {
		if (name(term) !== text) return `${t('voc.SAME_AS')} ${quoted(name(term))}`;
		if (term.broader.length) return `${t('voc.BROADER')} ${quoted(term.broader.map(nameOf).join(', '))}`;
		if (term.part_of.length) return `${t('voc.PART_OF')} ${quoted(term.part_of.map(nameOf).join(', '))}`;
		return t('voc.NEW');
	}

	async function add(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await api.addVocabulary(debateId, {
				label: label.trim(), relation,
				target: relation === 'NEW' ? undefined : target,
				place: relation === 'SAME_AS' ? undefined : place
			});
			label = '';
			place = false;
			await load();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	async function remove(id: string) {
		error = '';
		try {
			await api.removeVocabulary(debateId, id);
			await load();
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<section class="card stack" aria-labelledby="voc-h">
	<h2 id="voc-h">{t('voc.title')}</h2>
	<p class="small muted">{t('voc.intro')}</p>
	<p class="small"><a href={`/dictionary?debate=${debateId}`}>{t('voc.openGraph')}</a></p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if writer.handle}
		<form onsubmit={add}>
			<input aria-label={t('voc.word')} placeholder={t('voc.word')} maxlength="80" required bind:value={label} />
			<select aria-label={t('voc.relation')} bind:value={relation}>
				{#each RELATIONS as r}<option value={r}>{t(`voc.${r}`)}</option>{/each}
			</select>
			{#if relation !== 'NEW'}
				<select aria-label={t('voc.target')} required bind:value={target}>
					<option value="" disabled>{t('voc.choose')}</option>
					<optgroup label={t('voc.things')}>
						{#each things as x (x.key)}<option value={x.key}>{name(x)}</option>{/each}
					</optgroup>
					{#if actions.length}
						<optgroup label={t('voc.actions')}>
							{#each actions as x (x.key)}<option value={x.key}>{name(x)}</option>{/each}
						</optgroup>
					{/if}
				</select>
			{/if}
			{#if relation !== 'SAME_AS'}
				<label class="small"><input type="checkbox" bind:checked={place} /> {t('voc.place')}</label>
			{/if}
			<button class="primary" type="submit">{t('voc.add')}</button>
		</form>
	{/if}

	<h3>{t('voc.added')}</h3>
	{#if !loaded}
		{#if !error}<Skeleton variant="lines" count={3} />{/if}
	{:else if added.length}
		<ul class="added">
			{#each added as { term, l } (l.id)}
				<li>
					<span><strong>{l.text}</strong> {meaning(term, l.text)}{#if l.added_by}{' '}<span class="small muted">{t('voc.by', { u: l.added_by })}</span>{/if}</span>
					{#if l.added_by === writer.handle}
						<button class="remove" aria-label={t('voc.remove', { w: l.text })} title={t('voc.remove', { w: l.text })} onclick={() => remove(l.id)}>×</button>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="small muted">{t('voc.none')}</p>
	{/if}

	{#if loaded}
		<details>
			<summary>{t('voc.common', { n: common.length })}</summary>
			<ul class="small common">
				{#each common as x (x.key)}
					<li>{x.labels.filter((l) => l.shared).map((l) => l.text).join(', ')}{#if x.definition}{' '}<span class="muted">({x.definition})</span>{/if}</li>
				{/each}
			</ul>
		</details>
	{/if}
</section>

<style>
	section { margin-top: 1.5rem; }
	form { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
	form > input { flex: 1 1 12rem; width: auto; }
	form select { flex: 0 1 auto; width: auto; max-width: 100%; }
	label input { width: auto; }
	ul { margin: 0; padding: 0; list-style: none; }
	.added li { display: flex; justify-content: space-between; align-items: center; gap: .5rem; padding: .3rem 0; border-bottom: 1px solid var(--rule); }
	.remove { padding: .1rem .55rem; }
	.common { margin-top: .5rem; columns: 18rem; }
	.common li { break-inside: avoid; padding: .15rem 0; }
</style>
