<script lang="ts">
	// What the words of a debate mean. A concept has as many definitions as people disagree on: each is a
	// claim, with what it implies and what is said against it. Below, in which sense the claims take the word.
	import { tick } from 'svelte';
	import { loadAcceptances } from '$lib/acceptances.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Concept, ConceptClash, ConceptMeaning, DebateConcepts } from '$lib/types';
	import { writer } from '$lib/writing.svelte';
	import AcceptButton from './AcceptButton.svelte';
	import AddLine from './AddLine.svelte';
	import PointDot from './PointDot.svelte';

	let { debateId, concepts: all, onchange, onreword }: {
		debateId: string; concepts: DebateConcepts; onchange: () => unknown;
		/** Makes the question clearer, for whoever can. */
		onreword?: () => void;
	} = $props();

	let error = $state('');
	let adding = $state(false);
	let name = $state('');
	let meaning = $state('');
	let field = $state<HTMLInputElement | null>(null);
	let sentence = $state<HTMLTextAreaElement | null>(null);
	$effect(() => {
		if (session.handle) loadAcceptances().catch(() => {});
	});

	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
			await onchange();
			return true;
		} catch (e) {
			error = errorMessage(e);
			return false;
		}
	}
	async function start(suggested?: { name: string; definition?: string }) {
		adding = true;
		name = suggested?.name ?? '';
		meaning = suggested?.definition ? t('concepts.as', { x: suggested.name[0].toUpperCase() + suggested.name.slice(1), d: suggested.definition }) : '';
		await tick();
		(suggested ? sentence : field)?.focus();
	}
	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (await act(() => api.addConcept(debateId, { name, meaning: meaning.trim() || undefined }))) adding = false;
	}
	const say = (c: Concept, m: ConceptMeaning, as: 'IMPLICATION' | 'AGAINST', text: string) =>
		api.linkToMeaning(debateId, c.id, m.statement_id, { as, text }).then(onchange);

	// ---- The claims that use the word: those whose sense is not known come first.
	const FEW = 6;
	let whole = $state<Record<string, boolean>>({});
	const uses = (c: Concept) => [...c.uses].sort((a, b) => +!!a.meaning_id - +!!b.meaning_id);
	const likely = (c: Concept) => all.likely_clashes.filter((k) => k.concept_id === c.id);
	const textOf = (c: Concept, id?: string) => c.meanings.find((m) => m.statement_id === id)?.text ?? '';
	const clashes = (c: Concept) => all.clashes.filter((k) => k.concept_id === c.id);
	const NOTE = { HOLDS: '', LIMITS: 'mark.limits', UNDECIDED: 'mark.undecided', PENDING: 'map.awaitingReview', DEFEATED: 'mark.fails' } as const;
</script>

{#snippet sides(c: Concept, k: ConceptClash)}
	<ul>
		{#each [[k.from, k.from_meaning], [k.to, k.to_meaning]] as const as [claim, sense] (claim.id)}
			<li><a href={`/statements/${claim.id}`}>{claim.text}</a> <span class="muted">{t('concepts.inSense', { x: textOf(c, sense) })}</span></li>
		{/each}
	</ul>
{/snippet}

<section class="concepts" aria-labelledby="concepts-h">
	<div class="intro">
		<h2 id="concepts-h">{t('concepts.title')}</h2>
		<p>{t('concepts.intro')}</p>
	</div>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#each all.concepts as c (c.id)}
		<article class="card" aria-labelledby={`k-${c.id}`}>
			<div class="top">
				<h3 id={`k-${c.id}`}><PointDot type="concept" read /><span>{c.name}</span></h3>
				{#if writer.handle && c.removable}<button class="quiet" title={t('concepts.removeHint')} aria-label={t('concepts.removeNamed', { x: c.name })} onclick={() => act(() => api.removeConcept(debateId, c.id))}>{t('concepts.remove')}</button>{/if}
			</div>
			{#each clashes(c) as k (k.id + k.from.id)}
				<div class="notice clash">
					<p><strong>{t(k.kind === 'OBJECTION' ? 'concepts.clash.OBJECTION' : 'concepts.clash.ARGUMENT', { x: c.name })}</strong></p>
					{@render sides(c, k)}
				</div>
			{/each}
			{#if likely(c).length}
				<div class="notice clash">
					<p><strong>{t('concepts.likely', { x: c.name, n: likely(c).length })}</strong></p>
					<p>{t('concepts.likelyHint')}</p>
					<details>
						<summary>{t('concepts.likelyAll', { n: likely(c).length })}</summary>
						<ol>
							{#each likely(c) as k (k.id + k.from.id)}
								<li>{@render sides(c, k)}</li>
							{/each}
						</ol>
					</details>
				</div>
			{/if}
			{#if onreword && (clashes(c).length || likely(c).length)}<button class="quiet" onclick={onreword}>{t('reword.fromConcept')}</button>{/if}
			{#if !c.meanings.length}<p class="muted">{t('concepts.undefined')}</p>{/if}
			<ol class="meanings">
				{#each c.meanings as m (m.canonical_id)}
					<li>
						<p class="meaning"><PointDot type="definition" read /><a href={`/statements/${m.statement_id}`}>{m.text}</a></p>
						<p class="muted small">
							{#if m.model}{t('concepts.byModel', { x: m.model })}{:else if m.author}{t('concepts.by', { x: m.author })}{/if}
							{#if writer.handle && m.removable}<button class="quiet" title={t('concepts.removeMeaningHint')} onclick={() => act(() => api.removeMeaning(debateId, c.id, m.statement_id))}>{t('concepts.removeMeaning')}</button>{/if}
						</p>
						{#if writer.handle}<AcceptButton kind="statements" id={m.statement_id} first={m.canonical_id} />{/if}
						<div class="sides">
							<div>
								<h4>{t('concepts.implies')}</h4>
								<ul>
									{#each m.implications as i (i.id)}
										<li><a href={`/statements/${i.claim.id}`}>{i.claim.text}</a>{#if !i.reviewed}{' '}<small>{t('map.awaitingReview')}</small>{/if}</li>
									{/each}
								</ul>
								{#if writer.handle}<AddLine label={t('concepts.addImplication')} field={t('concepts.implicationText')} maxlength={1000} onadd={(text) => say(c, m, 'IMPLICATION', text)} />{/if}
							</div>
							<div>
								<h4>{t('concepts.against')}</h4>
								<ul>
									{#each m.objections as o (o.id)}
										<li>{#each o.claims as x (x.id)}<a href={`/statements/${x.id}`}>{x.text}</a>{/each}{#if NOTE[o.state]}{' '}<small>{t(NOTE[o.state] as 'mark.fails')}</small>{/if}</li>
									{/each}
								</ul>
								{#if writer.handle}<AddLine label={t('concepts.addObjection')} field={t('concepts.objectionText')} maxlength={1000} onadd={(text) => say(c, m, 'AGAINST', text)} />{/if}
							</div>
						</div>
					</li>
				{/each}
			</ol>
			{#if writer.handle}
				<AddLine label={t(c.meanings.length ? 'concepts.another' : 'concepts.define')} field={t('concepts.example')} maxlength={500}
					onadd={async (text) => { await api.addMeaning(debateId, c.id, { text }); await onchange(); }} />
			{/if}

			{#if c.uses.length && c.meanings.length > 1}
				<details>
					<summary>{t('concepts.uses', { n: c.uses.length })}</summary>
					<p class="muted">{t('concepts.usesHint')}</p>
					<ul class="uses">
						{#each whole[c.id] ? uses(c) : uses(c).slice(0, FEW) as u (u.claim.id)}
							<li>
								<a href={`/statements/${u.claim.id}`} id={`u-${c.id}-${u.claim.id}`}>{u.claim.text}</a>
								{#if writer.handle && u.settable}
									<div><select aria-labelledby={`u-${c.id}-${u.claim.id}`} value={u.meaning_id ?? ''}
										onchange={(e) => act(() => api.setConceptUse(debateId, c.id, u.claim.id, e.currentTarget.value || undefined))}>
										<option value="">{t('concepts.unknown')}</option>
										{#each c.meanings as m (m.statement_id)}<option value={m.statement_id}>{m.text}</option>{/each}
									</select>{#if u.follows}<small>{t('concepts.follows')}</small>{/if}</div>
								{:else}<span class="muted">{u.meaning_id ? t('concepts.inSense', { x: textOf(c, u.meaning_id) }) : t('concepts.unknown')}{#if u.follows}<small>{t('concepts.follows')}</small>{/if}</span>{/if}
							</li>
						{/each}
					</ul>
					{#if !whole[c.id] && c.uses.length > FEW}<button class="open" onclick={() => (whole[c.id] = true)}>{t('concepts.allUses', { n: c.uses.length })}</button>{/if}
				</details>
			{/if}
		</article>
	{/each}

	{#if writer.handle}
		{#if adding}
			<form class="card stack" onsubmit={add} aria-label={t('concepts.add')}>
				<div><label for="concept-name">{t('concepts.name')}</label><input id="concept-name" bind:this={field} bind:value={name} required minlength="2" maxlength="60" /></div>
				<div>
					<label for="concept-meaning">{t('concepts.meaning')}</label>
					<textarea id="concept-meaning" rows="2" bind:this={sentence} bind:value={meaning} maxlength="500" placeholder={t('concepts.example')}></textarea>
				</div>
				<div class="row">
					<button class="primary" type="submit" disabled={name.trim().length < 2 || (!!meaning.trim() && meaning.trim().length < 3)}>{t('common.add')}</button>
					<button type="button" onclick={() => (adding = false)}>{t('home.cancel')}</button>
				</div>
			</form>
		{:else}
			<div class="card start">
				{#if all.suggested.length}
					<p id="suggested-h">{t('concepts.suggested')}</p>
					<ul aria-labelledby="suggested-h">
						{#each all.suggested as s (s.name)}<li><button onclick={() => start(s)}>{s.name}</button></li>{/each}
					</ul>
				{/if}
				<button onclick={() => start()}>{t('concepts.add')}</button>
			</div>
		{/if}
	{:else if !all.concepts.length}
		<p class="muted">{t('concepts.none')}</p>
	{/if}
</section>

<style>
	.concepts { display: grid; gap: 20px; }
	.concepts > :global(*) { min-width: 0; }
	.intro h2 { margin: 0 0 6px; }
	.intro p { max-width: 46rem; margin: 0; color: var(--ink-3); }
	.card { margin: 0; }
	ul, ol { list-style: none; margin: 0; padding: 0; }
	.top { display: flex; flex-wrap: wrap; gap: 8px 20px; align-items: baseline; justify-content: space-between; }
	h3 { display: flex; align-items: center; gap: 12px; margin: 0; font-size: 1.6rem; overflow-wrap: anywhere; }
	h3 span::first-letter { text-transform: uppercase; }
	h4 { margin: 0 0 6px; font-size: 1rem; }
	.clash { margin: 14px 0 0; }
	.clash p { margin: 0 0 6px; }
	.clash li + li { margin-top: 6px; }
	.clash details { margin-top: 4px; }
	.clash ol > li { padding: 10px 0; border-top: 1px solid var(--rule); }
	.clash ol > li + li { margin: 0; }
	.clash .muted { display: block; }
	.meanings > li { display: grid; gap: 10px; padding: 20px 0; border-bottom: 1px solid var(--rule); }
	.meanings p { margin: 0; }
	.meaning { display: flex; gap: 12px; font-size: 1.2rem; line-height: 1.35; font-weight: 650; }
	.meaning :global(.dot) { margin-top: 3px; }
	li a { color: inherit; text-decoration: none; overflow-wrap: anywhere; }
	li a:hover { text-decoration: underline; text-underline-offset: 3px; }
	.sides { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 16px 32px; margin-top: 6px; }
	.sides li { padding: 6px 0; line-height: 1.4; }
	small { color: var(--ink-3); }
	.sides :global(.add) { min-height: 36px; padding: 0; border: none; font-weight: 400; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.meanings + :global(*) { margin-top: 16px; }
	.quiet { padding: 4px 0; border: none; background: none; color: var(--ink-3); text-decoration: underline; text-underline-offset: 3px; }
	.small .quiet { margin-left: 10px; font-size: inherit; }
	details { margin-top: 20px; }
	summary { min-height: 40px; padding: 6px 0; font-weight: 600; cursor: pointer; }
	.uses li { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 6px 24px; align-items: center; padding: 12px 0; border-top: 1px solid var(--rule); }
	.uses small { display: block; margin-top: 4px; }
	select { min-height: 44px; }
	.start { display: grid; gap: 12px; justify-items: start; }
	.start p { margin: 0; }
	.start ul { display: flex; flex-wrap: wrap; gap: 8px; }
	.start li button { border-radius: 999px; }
	.start button, .open { min-height: 44px; padding: 0 18px; border-color: var(--field); background: transparent; font-size: 1rem; font-weight: 600; }
	form textarea { min-height: 4.2rem; }
	form button { min-height: 44px; padding: 0 18px; font-size: 1rem; }
</style>
