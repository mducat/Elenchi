<script lang="ts">
	// A participant's public record (§4.1, §10.4): how their work was received, task by
	// task and domain by domain. Never one score, never a measure of truth.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { t, ago, i18n } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import type { ReputationDomain, ReputationMeasure, ReputationTask, UserProfile } from '$lib/types';

	const handle = $derived((page.params as Record<string, string>).handle);
	let profile = $state<UserProfile | null>(null);
	let error = $state('');

	$effect(() => {
		const h = handle;
		let live = true;
		profile = null;
		error = '';
		api.userProfile(h).then((p) => live && (profile = p)).catch((e) => live && (error = errorMessage(e)));
		return () => (live = false);
	});

	const TASKS: ReputationTask[] = ['ARGUMENTS', 'OBJECTIONS', 'ANSWERS', 'SOURCES', 'REVIEWS'];
	const DOMAINS: ReputationDomain[] = ['EMPIRICAL', 'NORMATIVE', 'CONCEPTUAL', 'OTHER'];
	const rows = $derived.by(() => {
		const by = new Map<string, ReputationMeasure>();
		for (const m of profile?.reputation ?? []) by.set(`${m.task}/${m.domain}`, m);
		return TASKS.map((task) => ({ task, cells: DOMAINS.map((d) => by.get(`${task}/${d}`)) })).filter((r) => r.cells.some(Boolean));
	});
	const usedDomains = $derived(DOMAINS.filter((d) => profile?.reputation.some((m) => m.domain === d)));
	const hue = (s: string) => [...s].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7);
	const joined = (iso: string) => new Date(iso).toLocaleDateString(i18n.locale, { year: 'numeric', month: 'long' });
</script>

{#if error}
	<p class="error" role="alert">{error}</p>
{:else if !profile}
	<Skeleton variant="header" />
	<Skeleton variant="lines" count={5} />
{:else}
	<header class="who">
		<span class="avatar" aria-hidden="true" style:--hue={hue(profile.handle)}>{profile.handle.slice(0, 1).toUpperCase()}</span>
		<div>
			<h1>{profile.handle}{#if profile.handle === session.handle}<span class="you">{t('profile.you')}</span>{/if}</h1>
			<p class="muted small">
				{t('profile.joined', { date: joined(profile.joined_at) })} ·
				{t('profile.contributions', { n: profile.contributions })} · {t('profile.debates', { n: profile.debates })}
			</p>
		</div>
	</header>

	<section aria-labelledby="rep-h" class="stack">
		<h2 id="rep-h">{t('profile.received')}</h2>
		<p class="small muted">{t('profile.receivedIntro')}</p>
		{#if rows.length}
			<div class="table-wrap">
				<table>
					<thead>
						<tr>
							<th scope="col">{t('profile.task')}</th>
							{#each usedDomains as d}<th scope="col">{t(`profile.domain.${d}`)}</th>{/each}
						</tr>
					</thead>
					<tbody>
						{#each rows as r (r.task)}
							<tr>
								<th scope="row">
									{t(`profile.task.${r.task}`)}
									<span class="hint">{t(`profile.taskHint.${r.task}`)}</span>
								</th>
								{#each usedDomains as d}
									{@const m = r.cells[DOMAINS.indexOf(d)]}
									<td>
										{#if m}
											<span class="main">{t(r.task === 'REVIEWS' ? 'profile.reviews' : 'profile.cell', { a: m.accepted, p: m.proposed })}</span>
											{#if r.task !== 'REVIEWS'}
												<span class="bar" aria-hidden="true">
													<i class="ok" style:flex-grow={m.accepted}></i><i class="pend" style:flex-grow={m.pending}></i><i class="ko" style:flex-grow={m.rejected}></i>
												</span>
												<span class="sub">
													{#if m.rejected}{t(r.task === 'SOURCES' ? 'profile.retracted' : 'profile.rejected', { n: m.rejected })}{/if}
													{#if m.rejected && m.pending} · {/if}
													{#if m.pending}{t('profile.pending', { n: m.pending })}{/if}
												</span>
											{/if}
										{:else}<span class="muted">—</span>{/if}
									</td>
								{/each}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="muted">{t('profile.nothingYet')}</p>
		{/if}
		<p class="small muted note">{t('profile.note')}</p>
	</section>

	<section aria-labelledby="recent-h" class="stack">
		<h2 id="recent-h">{t('profile.recent')}</h2>
		{#each profile.recent as c (c.id)}
			<article class="post">
				<p class="text">{c.text}</p>
				<p class="small muted"><a href={`/debates/${c.debate.id}?tab=discussion`}>{c.debate.title}</a> · {ago(c.created_at)}</p>
			</article>
		{:else}
			<p class="muted">{t('profile.noRecent')}</p>
		{/each}
	</section>
{/if}

<style>
	.who { display: flex; align-items: center; gap: 1rem; margin-bottom: 1.5rem; }
	.who h1 { margin: 0; display: flex; align-items: baseline; gap: .6rem; flex-wrap: wrap; }
	.who p { margin: .2rem 0 0; }
	.avatar { width: 3.4rem; height: 3.4rem; border-radius: 50%; display: grid; place-items: center; font-weight: 700; font-size: 1.4rem; flex: none;
		background: hsl(var(--hue) 55% 88%); color: hsl(var(--hue) 45% 28%); }
	.you { font-family: var(--sans); font-size: .75rem; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; color: var(--ink-3); }
	section { margin-bottom: 2rem; }
	.table-wrap { overflow-x: auto; }
	table { width: 100%; border-collapse: collapse; font-size: .9rem; }
	th, td { text-align: left; padding: .55rem .6rem; border-bottom: 1px solid var(--rule); vertical-align: top; }
	thead th { font-size: .75rem; letter-spacing: .05em; text-transform: uppercase; color: var(--ink-3); }
	tbody th { font-weight: 600; min-width: 9rem; }
	.hint { display: block; font-weight: 400; font-size: .78rem; color: var(--ink-3); }
	.main { display: block; font-weight: 600; }
	.bar { display: flex; height: 6px; width: 7rem; max-width: 100%; border-radius: 999px; overflow: hidden; background: var(--rule); margin: .3rem 0; }
	.bar i { display: block; flex-basis: 0; }
	.ok { background: var(--ok); }
	.pend { background: color-mix(in srgb, var(--ink-3) 35%, transparent); }
	.ko { background: var(--attack); }
	.sub { font-size: .78rem; color: var(--ink-3); }
	.note { max-width: 46rem; }
	.post { padding: .7rem 0; border-bottom: 1px solid var(--rule); }
	.post .text { margin: 0 0 .25rem; white-space: pre-wrap; overflow-wrap: anywhere; }
	.post p:last-child { margin: 0; }
</style>
