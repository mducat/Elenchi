<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import type { DebateSummary, SummarySegment } from '$lib/types';
	import { i18n, t, tOr } from '$lib/i18n.svelte';
	import Skeleton from './Skeleton.svelte';

	let { debateId, version = 0, onquestions, onarguments }: {
		debateId: string;
		/** Bump to refetch after changes. */
		version?: number;
		onquestions?: () => void;
		onarguments?: () => void;
	} = $props();

	let summary = $state<DebateSummary | null>(null);
	let error = $state('');

	$effect(() => {
		void version;
		void i18n.locale; // the server writes the summary in the requested language
		api.summary(debateId).then((s) => (summary = s)).catch((e) => (error = errorMessage(e)));
	});

	// Text labels make the marker meaningful without colour (§12.6).
	const MARK: Record<string, string> = {
		stands: '✓', fails: '✗', undecided: '~', agreed: '=', disputed: '⚡', pending: '…', missing: '?', neutral: '·'
	};
	const markLabel = (tone: string) => tOr(`mark.${tone}`, '');
	const ICON: Record<string, string> = { claims: '◆', agreed: '=', disputed: '⚡', missing: '?' };
</script>

{#snippet sentence(segs: SummarySegment[])}
	{#each segs as s}
		{#if s.ref?.type === 'STATEMENT'}<a class="quote" href={`/statements/${s.ref.id}`}>{s.text}</a>
		{:else if s.ref?.type === 'CRITICAL_QUESTION'}<button class="quote q" onclick={() => onquestions?.()}>{s.text}</button>
		{:else}{s.text}{/if}
	{/each}
{/snippet}

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if summary}
	<section class="summary" aria-labelledby="sum-h">
		<h2 id="sum-h" class="visually-hidden">{t('summary.title')}</h2>
		<p class="headline">{@render sentence(summary.headline)}</p>

		{#each summary.sections as sec (sec.key)}
			<div class={`sec ${sec.key}`}>
				<h3><span class="icon" aria-hidden="true">{ICON[sec.key]}</span>{sec.title}</h3>
				<ul>
					{#each sec.items as it}
						<li class={`tone-${it.tone}`}>
							<span class="mark" aria-hidden="true">{MARK[it.tone]}</span>
							{#if markLabel(it.tone)}<span class="visually-hidden">({markLabel(it.tone)})</span>{/if}
							<span>{@render sentence(it.segments)}</span>
						</li>
					{/each}
				</ul>
				{#if sec.more}
					<button class="more" onclick={() => (sec.key === 'missing' ? onquestions?.() : onarguments?.())}>{t('summary.more', { n: sec.more })}</button>
				{/if}
			</div>
		{/each}

		<p class="caveat" title={`${t('summary.snapshot')} ${summary.snapshot_hash.slice(0, 12)} · ${summary.semantics} · ${summary.engine_version}`}>{summary.caveat}</p>
	</section>
{:else if !error}
	<div class="summary"><Skeleton variant="lines" count={6} /></div>
{/if}

<style>
	.summary { max-width: 52rem; }
	.headline { font-family: var(--serif); font-size: 1.25rem; line-height: 1.5; margin: .25rem 0 1.25rem; }
	.sec { margin-bottom: 1.4rem; }
	.sec h3 { font-family: var(--sans); font-size: .8rem; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); display: flex; gap: .45rem; align-items: center; margin-bottom: .5rem; }
	.icon { font-size: .9rem; }
	ul { list-style: none; padding: 0; margin: 0; display: grid; gap: .55rem; }
	li { display: grid; grid-template-columns: 1.4rem 1fr; align-items: baseline; line-height: 1.55; }
	.mark { font-weight: 700; text-align: center; color: var(--ink-3); }
	.tone-stands .mark, .tone-agreed .mark { color: var(--ok); }
	.tone-fails .mark, .tone-disputed .mark { color: var(--attack); }
	.tone-pending .mark, .tone-missing .mark, .tone-undecided .mark { color: var(--warn); }
	.quote { color: var(--ink); font-family: var(--serif); text-decoration: underline; text-decoration-color: var(--rule); text-underline-offset: 3px; }
	.quote:hover { text-decoration-color: var(--accent); }
	button.quote { background: none; border: none; padding: 0; font-size: inherit; cursor: pointer; text-align: left; }
	.more { margin: .4rem 0 0 1.4rem; font-size: .85rem; border: none; background: none; padding: 0; color: var(--accent); cursor: pointer; }
	.caveat { font-size: .8rem; color: var(--ink-3); border-top: 1px solid var(--rule); padding-top: .7rem; }
</style>
