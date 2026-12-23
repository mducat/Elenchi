<script lang="ts">
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import type { Debate, Group } from '$lib/types';
	import { session } from '$lib/session.svelte';
	import { i18n, t } from '$lib/i18n.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let debates = $state<Debate[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let title = $state('');
	let question = $state('');
	let kind = $state<'INQUIRY' | 'DELIBERATION'>('DELIBERATION');

	$effect(() => {
		api.listDebates()
			.then((r) => (debates = r.items))
			.catch((e) => (error = errorMessage(e)))
			.finally(() => (loaded = true));
	});

	// Where the new debate lives: everyone's, or one of your groups (public or private).
	let groups = $state<Group[]>([]);
	let where = $state('public');
	$effect(() => {
		if (!session.handle) return;
		api.myGroups().then((g) => (groups = g)).catch(() => {});
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		try {
			const [gid, vis] = where === 'public' ? [undefined, undefined] : where.split(':');
			const d = await api.createDebate({ title, question, kind, language: i18n.locale, group_id: gid,
				visibility: vis as 'PUBLIC' | 'PRIVATE' | undefined });
			goto(`/debates/${d.id}`);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<h1>{t('home.title')}</h1>
<p class="muted">{t('home.intro')}</p>

{#if error}<p class="error" role="alert">{error}</p>{/if}

<div class="grid2">
	<section aria-labelledby="list-h">
		<h2 id="list-h">{t('home.openQuestions')}</h2>
		{#if !loaded}
			<Skeleton variant="cards" count={3} />
		{:else}
		{#each debates as d (d.id)}
			<article class="card">
				<h3><a href={`/debates/${d.id}`}>{d.title}</a></h3>
				<p>{d.question}</p>
				<span class="badge">{d.kind === 'INQUIRY' ? t('home.inquiryBadge') : t('home.deliberationBadge')}</span>
				{#if d.group_name}<span class="badge group" class:private={d.visibility === 'PRIVATE'}>{d.visibility === 'PRIVATE' ? '🔒 ' : ''}{d.group_name}</span>{/if}
			</article>
		{:else}
			<p class="muted">{t('home.none')}</p>
		{/each}
		{/if}
	</section>

	<section aria-labelledby="new-h">
		<form class="card stack" onsubmit={create}>
			<h2 id="new-h">{t('home.start')}</h2>
			<div><label for="t">{t('common.title')}</label><input id="t" bind:value={title} required minlength="3" maxlength="200" /></div>
			<div><label for="q">{t('home.question')}</label><textarea id="q" bind:value={question} required minlength="3"></textarea></div>
			<fieldset class="row" style="border:none;padding:0">
				<legend class="small muted">{t('home.kind')}</legend>
				<label class="inline"><input type="radio" bind:group={kind} value="INQUIRY" /> {t('home.inquiry')}</label>
				<label class="inline"><input type="radio" bind:group={kind} value="DELIBERATION" /> {t('home.deliberation')}</label>
			</fieldset>
			{#if groups.length}
				<div>
					<label for="where">{t('groups.where')}</label>
					<select id="where" bind:value={where}>
						<option value="public">{t('groups.whereEveryone')}</option>
						{#each groups as g (g.id)}
							<option value={`${g.id}:PRIVATE`}>{t('groups.whereGroupPrivate', { name: g.name })}</option>
							<option value={`${g.id}:PUBLIC`}>{t('groups.whereGroupPublic', { name: g.name })}</option>
						{/each}
					</select>
				</div>
			{/if}
			<button class="primary" type="submit">{t('home.create')}</button>
		</form>
	</section>
</div>

<style>
	.badge.group { margin-left: .3rem; color: var(--accent); }
	.badge.group.private { color: var(--warn); }
</style>
