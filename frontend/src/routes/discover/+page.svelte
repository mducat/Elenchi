<script lang="ts">
	// Activity that adds information (§12.5): new independent sources, answers to critical
	// questions, objections to central links, clarified claims. Never ranked by popularity
	// or by a combined score; each card says why it is here.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { t, tOr, ago, quoted } from '$lib/i18n.svelte';
	import LanguageFilter from '$lib/components/LanguageFilter.svelte';
	import { listedLanguage } from '$lib/languages';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import type { DiscoveryItem, DiscoveryKind } from '$lib/types';

	const KINDS: DiscoveryKind[] = ['INDEPENDENT_SOURCE', 'QUESTION_ANSWERED', 'CENTRAL_OBJECTION', 'CLARIFICATION'];
	const qKind = page.url.searchParams.get('kind') as DiscoveryKind | null;
	let kind = $state<DiscoveryKind | ''>(qKind && KINDS.includes(qKind) ? qKind : '');
	let order = $state<'value' | 'recent'>(page.url.searchParams.get('order') === 'recent' ? 'recent' : 'value');
	let items = $state<DiscoveryItem[] | null>(null);
	let elsewhere = $state(false);
	let error = $state('');

	$effect(() => {
		const k = kind, o = order, l = listedLanguage(page.url);
		let live = true;
		items = null;
		error = '';
		api.discover(o, k || undefined, 60, l).then((r) => live && (items = r)).catch((e) => live && (error = errorMessage(e)));
		const url = new URL(location.href);
		k ? url.searchParams.set('kind', k) : url.searchParams.delete('kind');
		o === 'recent' ? url.searchParams.set('order', o) : url.searchParams.delete('order');
		history.replaceState(history.state, '', url);
		return () => (live = false);
	});
</script>

<h1>{t('discover.title')}</h1>
<p class="muted">{t('discover.intro')}</p>

<div class="controls">
	<div class="chips" role="group" aria-label={t('discover.filter')}>
		<button class:on={kind === ''} aria-pressed={kind === ''} onclick={() => (kind = '')}>{t('discover.all')}</button>
		{#each KINDS as k}
			<button class:on={kind === k} aria-pressed={kind === k} onclick={() => (kind = k)}>
				<span class={`dot d-${k}`} aria-hidden="true"></span>{t(`discover.kind.${k}`)}
			</button>
		{/each}
	</div>
	<LanguageFilter bind:elsewhere />
	<label class="small order">
		{t('discover.order')}
		<select bind:value={order} style="width:auto">
			<option value="value">{t('discover.orderValue')}</option>
			<option value="recent">{t('discover.orderRecent')}</option>
		</select>
	</label>
</div>

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if items === null && !error}
	<Skeleton variant="cards" count={4} />
{:else if items && !items.length}
	<p class="muted empty">{t('discover.empty')}{#if elsewhere}{' '}<a href="/discover?lang=all">{t('lang.seeAll')}</a>{/if}</p>
{:else if items}
	<ul class="feed">
		{#each items as it (it.id)}
			<li class={`item k-${it.kind}`}>
				<p class="kind"><span class={`dot d-${it.kind}`} aria-hidden="true"></span>{t(`discover.kind.${it.kind}`)}
					{#each it.reasons as r}<span class="reason">{tOr(`discover.reason.${r}`, r)}</span>{/each}
				</p>
				<a class="claim" href={`/statements/${it.statement_id}`}>{it.question ?? it.text}</a>
				{#if it.question}<p class="detail"><span class="muted">{t('discover.about')}</span> {quoted(it.text)}</p>{/if}
				{#if it.detail}
					<p class="detail">
						{#if it.kind === 'INDEPENDENT_SOURCE'}
							<span class={`role r-${it.role}`}>{tOr(`discover.role.${it.role}`, it.role ?? '')}</span>
							{it.detail}{#if it.level}<span class="muted small">{' · '}{t('discover.level', { n: it.level })}</span>{/if}
						{:else if it.kind === 'QUESTION_ANSWERED'}
							<span class="muted">{t('discover.answer')}</span> {it.detail}
						{:else if it.kind === 'CENTRAL_OBJECTION'}
							<span class="muted">{t('discover.objection')}</span> {quoted(it.detail)}
						{:else}
							<span class="muted">{t('discover.because')}</span> {it.detail}
						{/if}
					</p>
				{/if}
				<p class="meta small muted">
					<a href={`/debates/${it.debate.id}`}>{it.debate.title}</a>
					{#if it.actor_handle} · <a href={`/users/${it.actor_handle}`}>{it.actor_handle}</a>{/if}
					· {ago(it.at)}
				</p>
			</li>
		{/each}
	</ul>
	<p class="small muted">{t('discover.note')}</p>
{/if}

<style>
	.controls { display: flex; flex-wrap: wrap; gap: .6rem 1rem; align-items: center; justify-content: space-between; margin: 1rem 0; }
	.chips { display: flex; flex-wrap: wrap; gap: .35rem; }
	.chips button { border-radius: 999px; padding: .3rem .8rem; font-size: .85rem; display: inline-flex; align-items: center; gap: .35rem; }
	.chips button.on { background: var(--ink); color: var(--surface); border-color: var(--ink); }
	.order { display: inline-flex; align-items: center; gap: .4rem; }
	.dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; background: var(--c, var(--ink-3)); flex: none; }
	.d-INDEPENDENT_SOURCE { --c: var(--ok); }
	.d-QUESTION_ANSWERED { --c: var(--accent); }
	.d-CENTRAL_OBJECTION { --c: var(--attack); }
	.d-CLARIFICATION { --c: var(--warn); }
	.feed { list-style: none; margin: 0; padding: 0; display: grid; gap: .7rem; }
	.item { padding: .8rem 1rem; border: 1px solid var(--rule); border-radius: 12px; background: var(--surface); }
	.kind { margin: 0 0 .35rem; display: flex; flex-wrap: wrap; align-items: center; gap: .4rem; font-size: .75rem; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; color: var(--ink-3); }
	.reason { font-weight: 600; text-transform: none; letter-spacing: 0; padding: .05rem .45rem; border-radius: 999px; background: color-mix(in srgb, var(--ink) 6%, transparent); }
	.claim { display: block; font-size: 1.08rem; line-height: 1.35; color: var(--ink); text-decoration: none; }
	.claim:hover { text-decoration: underline; }
	.detail { margin: .35rem 0 0; font-size: .92rem; overflow-wrap: anywhere; }
	.role { font-weight: 600; margin-right: .3rem; }
	.r-SUPPORTS { color: var(--ok); }
	.r-CONTESTS { color: var(--attack); }
	.meta { margin: .45rem 0 0; }
	.empty { padding: 2rem 0; }
</style>
