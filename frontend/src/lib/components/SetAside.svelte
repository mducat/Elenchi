<script lang="ts">
	// What is no longer among the arguments of the debate, and why: refused by a review, withdrawn
	// by its author, retracted by moderation. Its author can ask for another opinion or put it back.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import type { SetAside } from '$lib/argumentTree';
	import { ago, t } from '$lib/i18n.svelte';
	import { contestable } from '$lib/reviews';
	import { session } from '$lib/session.svelte';
	import ReviewHistory from './ReviewHistory.svelte';
	import SayWhy from './SayWhy.svelte';

	let { items, onchange }: {
		items: SetAside[];
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	const KINDS = { claim: 'statements', argument: 'inferences', objection: 'conflicts' } as const;
	const what = (d: SetAside) =>
		d.kind === 'claim' ? t('aside.claim')
		: d.kind === 'argument' ? t(d.why === 'refused' ? 'aside.argument.refused' : 'aside.argument.withdrawn', { x: d.on!.text })
		: t(`aside.objection.${d.why}`, { x: d.on!.text });
	const mine = (d: SetAside) => !!session.user && session.user.id === d.by;

	let answering = $state(''); // the refusal its author answers
	let error = $state<{ on: string; text: string } | null>(null);
	async function putBack(d: SetAside) {
		error = null;
		try {
			await api.putBack(KINDS[d.kind], d.id);
			await onchange();
		} catch (e) {
			error = { on: d.id, text: errorMessage(e) };
		}
	}
	async function appeal(d: SetAside, text: string) {
		await api.contestReview(d.kind === 'argument' ? 'inferences' : 'conflicts', d.id, text);
		answering = '';
		await onchange();
	}

	// A notification leads to one of them.
	const asked = new URL(location.href).searchParams.get('aside') ?? '';
	let box = $state<HTMLElement | null>(null);
	onMount(() => box?.querySelector('.asked')?.scrollIntoView({ block: 'center' }));
</script>

{#if items.length}
	<details bind:this={box} open={items.some((d) => d.id === asked)}>
		<summary>{t('aside.title', { n: items.length })}</summary>
		<ul>
			{#each items as d (d.id)}
				<li class:asked={d.id === asked}>
					<p class="what">{what(d)}{#if d.at}{' · '}{ago(d.at)}{/if}</p>
					<p class="points">{#each d.points as p, i (p.id)}{#if i}{' + '}{/if}<a href={`/statements/${p.id}`}>{p.text}</a>{/each}</p>
					{#if d.reason}<p>{t('steps.why', { x: d.reason })}</p>{/if}
					<ReviewHistory reviews={d.reviews} />
					{#if mine(d)}
						{#if d.why === 'withdrawn'}
							<button onclick={() => putBack(d)}>{t('withdraw.undo')}</button>
						{:else if d.why === 'refused' && answering === d.id}
							<SayWhy label={t('appeal.what')} hint={t('appeal.hint')} submit={t('appeal.ask')} onsay={(text) => appeal(d, text)} onclose={() => (answering = '')} />
						{:else if d.why === 'refused' && contestable(d.reviews)}
							<button onclick={() => (answering = d.id)}>{t('appeal.ask')}</button>
						{:else if d.why === 'refused'}
							<p class="muted">{t('appeal.settled')}</p>
						{/if}
						{#if error?.on === d.id}<p class="error" role="alert">{error.text}</p>{/if}
					{/if}
				</li>
			{/each}
		</ul>
	</details>
{/if}

<style>
	details { margin-top: 16px; padding: 16px 22px; border-radius: 14px; background: var(--surface); }
	summary { cursor: pointer; font-weight: 600; }
	ul { list-style: none; margin: 16px -12px 0; padding: 0; }
	li { display: grid; gap: 8px; padding: 16px 12px; border-top: 1px solid var(--rule); scroll-margin: 120px 0; }
	li:last-child { padding-bottom: 4px; }
	.asked { animation: flash 2.4s ease; }
	@keyframes flash { 0%, 40% { background: color-mix(in srgb, var(--accent) 18%, var(--surface)); } }
	p { margin: 0; line-height: 1.45; overflow-wrap: anywhere; }
	.what { color: var(--ink-3); }
	.points { font-size: 1.06rem; font-weight: 500; }
	a { color: var(--ink); text-underline-offset: 3px; }
	button { justify-self: start; min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
</style>
