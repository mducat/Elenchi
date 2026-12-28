<script lang="ts">
	// The side that the reader shows next to their name on their posts in a debate. They choose it here and
	// nowhere else; who will read it is said before.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { sideText } from '$lib/sides';
	import type { ClaimRef, Feed, MySide, SideChoice } from '$lib/types';
	import { writer } from '$lib/writing.svelte';

	let { debateId, answers, feed, group, onchange }: {
		debateId: string; answers: ClaimRef[];
		/** Read again with the posts. */
		feed: Feed;
		/** The group that a private debate belongs to. */
		group?: string;
		onchange: () => unknown;
	} = $props();

	let mine = $state<MySide | null>(null);
	let choosing = $state(false);
	let chosen = $state('');
	let error = $state('');
	let turn = 0;
	const id = $props.id();

	$effect(() => {
		void feed;
		const now = ++turn;
		api.mySide(debateId).then((x) => now === turn && (mine = x), () => {});
	});

	const side = $derived(mine?.side);
	const key = (c: SideChoice) => `${c.stance} ${c.statement_id ?? ''}`;
	/** Being against is only offered where there is no other answer to be for. */
	const choices = $derived<{ choice: SideChoice; label: string }[]>([
		...answers.map((a) => ({ choice: { stance: 'FOR' as const, statement_id: a.id }, label: answers.length > 1 ? a.text : t('side.FOR', { x: a.text }) })),
		...answers.filter((a) => answers.length === 1 || (side?.stance === 'AGAINST' && side.answer?.id === a.id)).map((a) => ({ choice: { stance: 'AGAINST' as const, statement_id: a.id }, label: t('side.AGAINST', { x: a.text }) })),
		{ choice: { stance: 'UNDECIDED', statement_id: undefined }, label: t('side.unsure') }
	]);

	function choose() {
		chosen = side ? key({ stance: side.stance, statement_id: side.answer?.id }) : '';
		error = '';
		choosing = true;
	}
	async function act(work: () => Promise<MySide | void>) {
		error = '';
		try {
			const done = await work();
			turn++;
			mine = done ?? {};
			choosing = false;
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const show = (c: SideChoice) => act(() => api.setMySide(debateId, c));
	function submit(e: SubmitEvent) {
		e.preventDefault();
		const c = choices.find((x) => key(x.choice) === chosen);
		if (c) return show(c.choice);
	}
	const focus = (el: HTMLElement) => el.focus();
</script>

{#if mine && (side || mine.gone || (writer.handle && answers.length))}
	<section class="side" aria-label={t('side.title')}>
		{#if choosing && writer.handle}
			<form onsubmit={submit}>
				<fieldset>
					<legend tabindex="-1" use:focus>{t('side.which')}</legend>
					{#each choices as c (key(c.choice))}
						<label><input type="radio" name={id} value={key(c.choice)} bind:group={chosen} required /><span>{c.label}</span></label>
					{/each}
				</fieldset>
				<p>{group ? t('side.whoGroup', { x: group }) : t('side.whoAll')}</p>
				<p class="muted">{t('side.effect')}</p>
				{#if error}<p class="error" role="alert">{error}</p>{/if}
				<div class="row">
					<button class="primary" type="submit" disabled={!chosen}>{t('side.show')}</button>
					<button type="button" onclick={() => (choosing = false)}>{t('quick.cancel')}</button>
				</div>
			</form>
		{:else}
			<div class="line">
				<p>
					{#if side}{t('side.mine')} <strong>{side.stance === 'UNDECIDED' ? t('side.unsure') : sideText(side)}</strong>
					{:else}{t(mine.gone ? 'side.gone' : 'side.none')}{/if}
				</p>
				{#if writer.handle && answers.length}<button class="quiet" onclick={choose}>{t(side ? 'side.change' : 'side.choose')}</button>{/if}
				{#if side || mine.gone}<button class="quiet" onclick={() => act(() => api.hideMySide(debateId))}>{t('side.remove')}</button>{/if}
			</div>
			{#if side?.answer && mine.reworded && writer.handle}
				<p>{t('side.reworded', { x: mine.reworded })} <button class="quiet" onclick={() => show({ stance: side.stance, statement_id: side.answer!.id })}>{t('side.keep')}</button></p>
			{/if}
			{#if error}<p class="error" role="alert">{error}</p>{/if}
		{/if}
	</section>
{/if}

<style>
	.side { padding: 14px 22px; border: 1px solid var(--rule); border-radius: 14px; overflow-wrap: anywhere; }
	p { margin: 0; line-height: 1.45; }
	.line { display: flex; flex-wrap: wrap; gap: 4px 20px; align-items: baseline; }
	.line p { flex: 1 1 16rem; min-width: 0; }
	.line + p { margin-top: 6px; }
	.quiet { min-height: 32px; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; font-weight: 600; }
	.quiet:hover { text-decoration: underline; text-underline-offset: 3px; }
	form { display: grid; gap: 10px; padding: 6px 0; }
	fieldset { margin: 0; padding: 0; border: none; min-width: 0; }
	legend { padding: 0; margin-bottom: 4px; font-size: 1.15rem; font-weight: 700; }
	legend:focus { outline: none; }
	label { display: flex; gap: 12px; align-items: flex-start; margin: 0; padding: 10px 0; font-size: 1.06rem; line-height: 1.4; color: var(--ink); cursor: pointer; }
	label span { min-width: 0; }
	input { flex: none; width: 20px; height: 20px; margin: 1px 0 0; }
	.row { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
	.row button { min-height: 44px; padding: 0 20px; font-size: 1rem; }
	.row button:not(.primary) { border-color: var(--field); background: transparent; }
	@media (max-width: 560px) { .side { padding: 12px 16px; } }
</style>
