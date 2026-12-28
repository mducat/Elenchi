<script lang="ts">
	// What others did since the reader last came: who answered them, which camps moved, and what is settled.
	import type { Snippet } from 'svelte';
	import { ago, t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { DebatePoints, PointSaying } from '$lib/types';

	let { news, left, by, gestures, colour, onopen, onread }: {
		news: NonNullable<DebatePoints['news']>; left: number; by: (c: PointSaying) => string;
		gestures: Snippet<[PointSaying, string | undefined]>; colour: (camp?: string) => string;
		onopen: (point: string) => void; onread: () => void;
	} = $props();
	const MOST = 3;
	const told = $derived(news.replies.length + news.moved.length + news.settled.length + news.views.length);
</script>

<div class="news">
	<h2>{t('points.since')}</h2>
	<p class="dim">{t('points.sinceWhen', { x: ago(news.since) })} {t('points.written', { n: news.others })}</p>
	{#each news.replies.slice(0, MOST) as r (r.saying.id + r.to.id)}
		<article class="card">
			<strong>{t(r.objects ? 'points.answered' : 'points.backed')}</strong>
			<p class="dim">{t('points.youSaid', { x: spaced(r.to.text) })}</p>
			<p><small><i class="dot" style={colour(r.saying.camp)}></i>{by(r.saying)}</small>{spaced(r.saying.text)}</p>
			{@render gestures(r.saying, r.point)}
		</article>
	{/each}
	{#each news.moved.slice(0, MOST) as m (m.camp + m.point)}
		<article class="card">
			<strong>{t('points.moved')}</strong>
			<p><small><i class="dot" style={colour(m.camp)}></i>{m.camp}</small>{spaced(m.text)}</p>
			{#if m.before}<p class="dim">{t('points.before')} {spaced(m.before)}</p>{/if}
			<p>{t('points.after')} {spaced(m.after)}</p>
			<button class="link" onclick={() => onopen(m.point)}>{t('points.see')}</button>
		</article>
	{/each}
	{#each news.views.slice(0, MOST) as v (v.point + v.text)}
		<article class="card">
			<strong>{t('points.newView')}</strong>
			<p>{#if v.author}<small>{v.author}</small>{/if}{spaced(v.text)}</p>
			<button class="link" onclick={() => onopen(v.point)}>{t('points.see')}</button>
		</article>
	{/each}
	{#each news.settled.slice(0, MOST) as s (s.id)}
		<article class="card"><strong><span class="tick" aria-hidden="true">✓</span> {t('points.nowSettled')}</strong><p>{spaced(s.text)}</p></article>
	{/each}
	{#if !told}<p>{t('points.onlyMessages')}</p>{/if}
	<button class="primary" onclick={onread}>{left ? t('points.resume', { n: left }) : t('points.resumeNone')}</button>
</div>

<style>
	.news, .card { display: grid; gap: 12px; }
	h2, p { margin: 0; }
	h2 { font-size: 1.5rem; }
	.card { margin: 0; overflow-wrap: anywhere; }
	.dim { color: var(--ink-3); }
	small { display: block; font-size: .92rem; }
	.dot { display: inline-block; width: 10px; height: 10px; margin-right: 6px; border-radius: 50%; background: var(--camp, var(--field)); }
	.tick { color: var(--ok); }
	button { justify-self: start; min-height: 44px; padding: 8px 18px; border-radius: 10px; font-size: 1rem; }
	.link { padding: 0; border: none; background: none; text-decoration: underline; text-underline-offset: 3px; }
</style>
