<script lang="ts">
	// The possible answers to a question, one per line. Those proposed fill the list in until it
	// is changed by hand.
	import { tick } from 'svelte';
	import { api } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { guessLanguage } from '$lib/languages';

	let { answers = $bindable(), question, suggested = [] }: {
		answers: string[];
		/** A question being written: the answers it names are proposed. */
		question?: string;
		/** Otherwise, what to propose. */
		suggested?: string[];
	} = $props();

	const MAX = 12; // per debate
	let named = $state<string[]>([]);
	let changed = $state(false);
	$effect(() => {
		if (question === undefined || changed) return;
		const q = question.trim();
		const language = guessLanguage(q) ?? i18n.locale;
		let current = true;
		const timer = setTimeout(async () => {
			const read = q.length < 3 ? [] : await api.readAnswers(q, language).then((r) => r.answers, () => []);
			if (current) named = read;
		}, q ? 600 : 0);
		return () => {
			current = false;
			clearTimeout(timer);
		};
	});

	$effect(() => {
		const proposed = question === undefined ? suggested : named;
		if (!changed) answers = [...proposed];
	});

	let list = $state<HTMLElement | null>(null);
	const focus = async (i: number) => {
		await tick();
		list?.querySelectorAll('input')[i]?.focus();
	};
	function add() {
		changed = true;
		answers.push('');
		focus(answers.length - 1);
	}
	function drop(i: number) {
		changed = true;
		answers.splice(i, 1);
		focus(Math.min(i, answers.length - 1));
	}
	/** Enter goes on to the next answer rather than sending the form. */
	function enter(e: KeyboardEvent, i: number) {
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault();
		if (i < answers.length - 1) focus(i + 1);
		else if (answers[i].trim() && answers.length < MAX) add();
	}
</script>

{#if question !== undefined && answers.length && !changed}<p class="small muted" role="status">{t('answers.fromQuestion')}</p>{/if}
<div class="list" bind:this={list}>
	{#each answers as _, i}
		<div class="line">
			<input aria-label={t('answers.nth', { n: i + 1 })} bind:value={answers[i]} minlength="3" maxlength="500"
				oninput={() => (changed = true)} onkeydown={(e) => enter(e, i)} />
			<button type="button" aria-label={t('answers.drop', { n: i + 1 })} title={t('answers.drop', { n: i + 1 })} onclick={() => drop(i)}>
				<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
			</button>
		</div>
	{/each}
</div>
{#if answers.length < MAX}<button type="button" class="more" onclick={add}>{t('answers.more')}</button>{/if}

<style>
	p { margin: 0 0 8px; }
	.list { display: grid; gap: 8px; }
	.list:not(:empty) + .more { margin-top: 10px; }
	.line { display: flex; gap: 8px; }
	input { flex: 1; min-width: 0; min-height: 44px; }
	.line button { flex: none; display: grid; place-items: center; width: 44px; padding: 0; border-color: var(--field); background: transparent; }
	svg { width: 1.1rem; height: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; }
	.more { min-height: 44px; padding: 0 18px; font-size: .95rem; border-color: var(--field); background: transparent; }
</style>
