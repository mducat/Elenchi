<script lang="ts">
	// The synthesis of a concluded debate as it is saved in a file: for people who do not have the
	// application, so without the names of those who took part, nor links back to it.
	import { day, t } from '$lib/i18n.svelte';
	import type { Synthesis } from '$lib/types';
	import QuestionTitle from './QuestionTitle.svelte';
	import SynthesisArticle from './SynthesisArticle.svelte';

	let { question, synthesis: s }: { question: string; synthesis: Synthesis } = $props();
</script>

<main>
	{#if s.conclusion}<p class="kicker">{t('synthesis.dated', { date: day(s.conclusion.concluded_at) })}</p>{/if}
	<QuestionTitle {question} />
	<p class="counts">
		{t('synthesis.from', { arguments: t('count.arguments', { n: s.counts.arguments }), objections: t('count.objections', { n: s.counts.objections }), people: t('synthesis.people', { n: s.people.length }) })}
	</p>
	<SynthesisArticle synthesis={s} still />
	<footer>{t('synthesis.method')}</footer>
</main>

<style>
	main { max-width: 50rem; margin: clamp(0px, 4vw, 40px) auto; padding: clamp(20px, 5vw, 56px); border-radius: 14px; background: var(--surface); }
	.kicker { margin: 0 0 6px; font-weight: 600; color: var(--ink-3); }
	.counts { margin: 12px 0 0; color: var(--ink-3); }
	footer { margin-top: 44px; padding-top: 18px; border-top: 1px solid var(--rule); color: var(--ink-3); }
</style>
