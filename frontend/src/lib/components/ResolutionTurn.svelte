<script lang="ts">
	// The turn of a person who speaks for a side while agents look for a way out of their debate. The agents wait.
	import { untrack } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { Proposed } from '$lib/resolution';
	import type { Resolution, ResolutionContent, ResolutionJudgement, ResolutionPivot } from '$lib/types';
	import ProposedWayOut from './ProposedWayOut.svelte';

	let { debateId, resolution: r, proposals, onchange }: { debateId: string; resolution: Resolution; proposals: Proposed[]; onchange: () => Promise<void> } = $props();

	const next = $derived(r.next!);
	const name = (x: string) => (x === 'FOR' || x === 'AGAINST' ? t(`seat.${x}`) : x);
	const kept = untrack(() => `elenchi.turn.${r.id}.${r.next!.number}`);
	const blank = { pivots: [{ point: '', kind: 'FACT', change: '' }] as ResolutionPivot[], title: '', text: '', measures: '', conditions: '', losses: {} as Record<string, string>, fails: '', verdicts: {} as Record<number, { verdict: ResolutionJudgement['verdict'] | ''; text: string }> };
	function stored() {
		try {
			return JSON.parse(localStorage.getItem(kept) ?? '{}');
		} catch {
			return {}; // storage unavailable
		}
	}
	const start = untrack(() => ({ ...blank, ...stored() }) as typeof blank);
	for (const s of untrack(() => r.sides)) start.losses[s] ??= '';
	for (const p of untrack(() => proposals)) start.verdicts[p.number] ??= { verdict: '', text: '' };
	let draft = $state(start);
	$effect(() => {
		const now = JSON.stringify(draft);
		try {
			localStorage.setItem(kept, now);
		} catch {
			/* storage unavailable */
		}
	});

	let error = $state('');
	let busy = $state(false);
	async function act(work: () => Promise<unknown>) {
		error = '';
		busy = true;
		try {
			await work();
			try {
				localStorage.removeItem(kept);
			} catch {
				/* storage unavailable */
			}
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
		busy = false;
	}
	const lines = (x: string, most: number) => x.split('\n').map((l) => l.replace(/^\s*[-•]\s*/, '').trim()).filter(Boolean).slice(0, most);
	function content(): ResolutionContent {
		if (next.kind === 'PIVOT') return { pivots: draft.pivots.map((p) => ({ ...p, point: p.point.trim(), change: p.change.trim() })) };
		if (next.kind === 'TRIAL') return { judgements: proposals.map(({ number }) => { const v = draft.verdicts[number]; return { proposal: number, verdict: v.verdict as ResolutionJudgement['verdict'], text: v.verdict === 'ACCEPT' ? undefined : v.text.trim() }; }) };
		return { proposal: { title: draft.title.trim(), text: draft.text.trim(), measures: lines(draft.measures, 6), conditions: lines(draft.conditions, 4), losses: r.sides.map((side) => ({ side, text: draft.losses[side].trim() })), fails_if: draft.fails.trim() } };
	}
	const end = (c: ResolutionContent) => act(() => api.endResolutionTurn(debateId, r.id, { number: next.number, content: c }));
</script>

<section class="card" aria-labelledby="way-turn-h">
	<header>
		<h2 id="way-turn-h">{t('resolve.you')}</h2>
		<p>{t(`resolve.you.${next.kind as 'PIVOT' | 'PROPOSAL' | 'TRIAL'}`, { x: name(next.side!) })}</p>
		<p class="muted">{t('turn.wait')}</p>
	</header>
	<form onsubmit={(e) => { e.preventDefault(); end(content()); }}>
		{#if next.kind === 'PIVOT'}
			<ul>
				{#each draft.pivots as p, i (i)}
					<li>
						<label>{t('resolve.point')}<textarea rows="2" minlength="3" maxlength="300" required bind:value={p.point}></textarea></label>
						<label>{t('resolve.kind')}<select bind:value={p.kind}><option value="FACT">{t('resolve.kind.FACT')}</option><option value="VALUE">{t('resolve.kind.VALUE')}</option></select></label>
						<label>{t('resolve.change')}<textarea rows="2" minlength="3" maxlength="500" required bind:value={p.change}></textarea></label>
					</li>
				{/each}
			</ul>
			{#if draft.pivots.length < 3}<button type="button" onclick={() => draft.pivots.push({ point: '', kind: 'FACT', change: '' })}>{t('resolve.addPivot')}</button>{/if}
		{:else if next.kind === 'PROPOSAL'}
			<label>{t('resolve.f.title')}<input minlength="3" maxlength="120" required bind:value={draft.title} /></label>
			<label>{t('resolve.f.text')}<textarea rows="3" minlength="3" maxlength="600" required bind:value={draft.text}></textarea></label>
			<label>{t('resolve.f.measures')}<span class="muted">{t('resolve.f.measuresHint')}</span><textarea rows="4" minlength="3" required bind:value={draft.measures}></textarea></label>
			<label>{t('resolve.f.conditions')}<span class="muted">{t('resolve.f.conditionsHint')}</span><textarea rows="2" bind:value={draft.conditions}></textarea></label>
			{#each r.sides as s (s)}<label>{t('resolve.f.loss', { x: name(s) })}<textarea rows="2" minlength="3" maxlength="300" required bind:value={draft.losses[s]}></textarea></label>{/each}
			<label>{t('resolve.f.fails')}<textarea rows="2" minlength="3" maxlength="400" required bind:value={draft.fails}></textarea></label>
		{:else}
			<ul>
				{#each proposals as p (p.number)}
					{@const v = draft.verdicts[p.number]}
					<li>
						<ProposedWayOut of={p} trial={false} />
						<label>{t('resolve.verdict')}
							<select required bind:value={v.verdict}><option value=""></option>{#each ['ACCEPT', 'CONDITION', 'REFUSE'] as const as x (x)}<option value={x}>{t(`resolve.v.${x}`)}</option>{/each}</select>
						</label>
						{#if v.verdict === 'CONDITION' || v.verdict === 'REFUSE'}<label>{t(`resolve.v.why.${v.verdict}`)}<textarea rows="2" minlength="3" maxlength="500" required bind:value={v.text}></textarea></label>{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<div class="row">
			<button class="primary" type="submit" disabled={busy}>{t('turn.publish')}</button>
			<button type="button" disabled={busy} onclick={() => end({})}>{t('turn.pass')}</button>
			<button type="button" disabled={busy} onclick={() => act(() => api.leaveResolution(debateId, r.id))}>{t('turn.leave')}</button>
		</div>
	</form>
</section>

<style>
	section, header, form { display: grid; gap: 16px; }
	section { margin: 0 0 20px; }
	header { gap: 6px; }
	h2, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; }
	p { max-width: 46rem; overflow-wrap: anywhere; }
	form { justify-items: start; max-width: 46rem; }
	ul { display: grid; gap: 28px; width: 100%; padding: 0; list-style: none; }
	li { display: grid; gap: 14px; }
	label { display: grid; gap: 4px; width: 100%; }
	label .muted { font-weight: 400; }
	textarea { min-height: 0; }
	select { min-height: 44px; justify-self: start; max-width: 100%; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
</style>
