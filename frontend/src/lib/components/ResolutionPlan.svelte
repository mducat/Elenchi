<script lang="ts">
	// What somebody needs to act on a recommendation: where things stand, what is aimed for, who does what, at what cost.
	import { t } from '$lib/i18n.svelte';
	import type { ResolutionPlan, SourcedFact } from '$lib/types';
	import Cited from './Cited.svelte';

	let { plan, sources = [] }: { plan: ResolutionPlan; sources?: SourcedFact[] } = $props();
</script>

{#if plan.start}<div><h3>{t('resolve.plan.start')}</h3><p><Cited text={plan.start} {sources} /></p></div>{/if}
{#if plan.goals.length}
	<div>
		<h3>{t('resolve.plan.goals')}</h3>
		<ul>{#each plan.goals as g, i (i)}<li><Cited text={g.goal} {sources} /><br /><span class="muted">{t('resolve.plan.today')} <Cited text={g.start} {sources} /></span></li>{/each}</ul>
	</div>
{/if}
{#if plan.steps.length}
	<div>
		<h3>{t('resolve.plan.steps')}</h3>
		<ol>{#each plan.steps as s, i (i)}<li><strong><Cited text={s.when} {sources} /></strong>, <Cited text={s.who} {sources} />{' : '}<Cited text={s.what} {sources} /></li>{/each}</ol>
	</div>
{/if}
{#if plan.cost}
	<div>
		<h3>{t('resolve.plan.cost')}</h3>
		<p><Cited text={plan.cost.estimate} {sources} /></p>
		<p class="muted">{t('resolve.plan.basis')} <Cited text={plan.cost.basis} {sources} /></p>
	</div>
{/if}
{#if plan.reach}<div><h3>{t('resolve.plan.reach')}</h3><p><Cited text={plan.reach} {sources} /></p></div>{/if}
{#if plan.amounts?.length}
	<div>
		<h3>{t('resolve.plan.amounts')}</h3>
		<ul>{#each plan.amounts as a, i (i)}<li><Cited text={a.amount} {sources} /><br /><span class="muted"><Cited text={a.why} {sources} /></span></li>{/each}</ul>
	</div>
{/if}
{#if plan.priorities.length}
	<div><h3>{t('resolve.plan.priorities')}</h3><ol>{#each plan.priorities as p, i (i)}<li><Cited text={p} {sources} /></li>{/each}</ol></div>
{/if}

<style>
	h3, p, ul, ol { margin: 0; }
	h3 { font-size: 1.05rem; }
	h3 + * { margin-top: 6px; }
	p + p { margin-top: 6px; }
	p, li { max-width: 46rem; line-height: 1.5; overflow-wrap: anywhere; }
	ul, ol { display: grid; gap: 10px; padding-left: 1.4rem; }
</style>
