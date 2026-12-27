<script lang="ts">
	// One point that sets the camps apart, opened: for each camp, where it stands and why, what it stood for before,
	// and its arguments on this very point, with what was objected to them and what it granted.
	import { argumentsOn, joined, silence, stand } from '$lib/camps';
	import { t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { Exchange, Thesis } from '$lib/types';

	let { exchange: x, issue, theses, at, colour }: { exchange: Exchange; issue: Exchange['issues'][number]; theses: Thesis[]; at: number; colour: (camp: string) => string } = $props();

	const TOP = 3; // arguments of a camp, until the reader asks for the rest
	let whole = $state<Record<string, boolean>>({});
	/** Whether the texts of this exchange say what they bear on: those of the first ones do not. */
	const linked = $derived(x.issues.some((i) => i.claims.length));
	const camps = $derived(joined(x).map(({ name }) => ({
		name, now: stand(issue, name, at), before: issue.stances.filter((s) => s.camp === name && s.turn <= at).slice(0, -1).reverse(), says: argumentsOn(x, issue, name, theses, at),
	})));
	const debate = $derived(`/debates/${x.debate_id}`);
</script>

<div class="issue">
	{#if !linked}<p class="note">{t('issue.unlinked')} <a href="{debate}?tab=arguments&read=threads">{t('issue.threads')}</a></p>{/if}
	<div class="camps">
		{#each camps as c (c.name)}
			<section style={colour(c.name)} aria-label={c.name}>
				<h3><span class="tag">{c.name}</span> <span class="where">{t(!c.now ? silence(x, issue) : c.now.holds ? 'camps.holds' : 'camps.contests')}</span></h3>
				{#if c.now?.reason}<p>{spaced(c.now.reason)}</p>{/if}
				{#if c.before.length}
					<ul class="before" aria-label={t('issue.before')}>
						{#each c.before as s (s.turn)}<li><span class="dim">{t(s.holds ? 'issue.held' : 'issue.contested', { n: s.turn })}</span>{#if s.reason}<span>{spaced(s.reason)}</span>{/if}</li>{/each}
					</ul>
				{/if}
				{#if linked}
					<h4>{t('issue.arguments')}</h4>
					{#if c.says.length}
						<ul class="says">
							{#each whole[c.name] || c.says.length === TOP + 1 ? c.says : c.says.slice(0, TOP) as a (a.thesis.id + (a.step ?? ''))}
								<li>
									<p>{spaced(a.text)}</p>
									{#if a.against}<p class="dim">{t(a.step ? 'issue.answers' : 'issue.against', { x: a.against.camp })} {spaced(a.against.text)}</p>{/if}
									{#if a.objections.length}
										{@const granted = a.objections.filter((o) => o.granted).length}
										<details>
											<summary>{t('issue.objections', { n: a.objections.length })}{#if granted}, {t('issue.granted', { n: granted })}{/if}</summary>
											<ul>
												{#each a.objections as o, i (i)}
													<li>
														<p><strong class="tag" style={colour(o.camp)}>{o.camp}</strong> {spaced(o.text)}</p>
														{#if o.granted}<p><strong>{t('threads.grants')}</strong> {spaced(o.granted)}</p>{:else}<p class="dim">{t(o.answered ? 'issue.answered' : 'threads.unanswered')}</p>{/if}
													</li>
												{/each}
											</ul>
										</details>
									{/if}
									<a href="{debate}?tab=arguments&thesis={a.thesis.id}{a.step ? `#step-${a.step + 1}` : ''}">{t('issue.read')}</a>
								</li>
							{/each}
						</ul>
						{#if !whole[c.name] && c.says.length > TOP + 1}<button onclick={() => (whole[c.name] = true)}>{t('issue.rest', { n: c.says.length - TOP })}</button>{/if}
					{:else}<p class="dim">{t('issue.none')}</p>{/if}
				{/if}
			</section>
		{/each}
	</div>
</div>

<style>
	.issue, section, ul, li { display: grid; gap: 8px; align-content: start; min-width: 0; }
	.issue { gap: 18px; padding: 6px 0 14px; line-height: 1.5; overflow-wrap: anywhere; }
	p, h3, h4, ul { margin: 0; }
	ul { padding: 0; list-style: none; }
	.camps { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr)); gap: 24px 32px; }
	h3 { font-size: 1.05rem; }
	h4 { margin-top: 8px; font-size: 1rem; }
	.where { white-space: nowrap; }
	.tag { display: inline-block; max-width: 100%; padding: 2px 10px; border-radius: 12px; background: var(--camp); color: var(--claim-ink); line-height: 1.35; }
	.dim { color: var(--ink-3); }
	.note { max-width: 46rem; }
	.before { font-size: .95rem; }
	.before li { gap: 0; }
	.says { gap: 16px; }
	.says > li > p:first-child { font-weight: 500; }
	details ul { gap: 14px; padding: 8px 0 4px 14px; }
	button { justify-self: start; min-height: 44px; }
	summary { min-height: 32px; cursor: pointer; }
</style>
