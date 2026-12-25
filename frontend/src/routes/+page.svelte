<script lang="ts">
	import { goto } from '$app/navigation';
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import type { Debate, Group } from '$lib/types';
	import { keepDraft } from '$lib/draft';
	import { session } from '$lib/session.svelte';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import AnswerFields from '$lib/components/AnswerFields.svelte';
	import SimilarDebates from '$lib/components/SimilarDebates.svelte';
	import TextWorkshop from '$lib/components/TextWorkshop.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let debates = $state<Debate[]>([]);
	const open = $derived(debates.filter((d) => !d.concluded_at));
	const concluded = $derived(debates.filter((d) => d.concluded_at));
	let loaded = $state(false);
	let error = $state('');
	let title = $state('');
	let question = $state('');
	let answers = $state<string[]>([]);
	let kind = $state<'INQUIRY' | 'DELIBERATION'>('DELIBERATION');

	$effect(() => {
		api.listDebates()
			.then((r) => (debates = r.items))
			.catch((e) => (error = errorMessage(e)))
			.finally(() => (loaded = true));
	});

	let creating = $state(false);
	let titleInput = $state<HTMLInputElement | null>(null);
	/** Written in the workshop, to go on with once the debate exists. */
	let firstText = '';
	async function start(text = '') {
		firstText = text;
		creating = true;
		await tick();
		titleInput?.focus();
	}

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
			const d = await api.createDebate({ title, question, kind, language: i18n.locale, answers: answers.filter((a) => a.trim()),
				group_id: gid, visibility: vis as 'PUBLIC' | 'PRIVATE' | undefined });
			keepDraft(firstText);
			goto(`/debates/${d.id}${firstText ? '?tab=discussion&write=1' : ''}`);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<div class="home">
	<h1>{t('home.title')}</h1>
	<TextWorkshop onstart={start} />

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<section aria-labelledby="list-h">
		<div class="head">
			<h2 id="list-h">{t('home.openQuestions')}</h2>
			<button class="start" aria-expanded={creating} aria-controls="new" onclick={() => (creating ? (creating = false) : start())}>{t('home.start')}</button>
		</div>
		<div id="new" hidden={!creating}>
			<form class="card stack" aria-label={t('home.start')} onsubmit={create}>
				<div><label for="t">{t('common.title')}</label><input id="t" bind:this={titleInput} bind:value={title} required minlength="3" maxlength="200" /></div>
				<div><label for="q">{t('home.question')}</label><textarea id="q" bind:value={question} required minlength="3"></textarea></div>
				<SimilarDebates {question} />
				<fieldset>
					<legend>{t('answers.title')}</legend>
					<p class="small muted">{t('answers.hint')}</p>
					<AnswerFields bind:answers {question} />
				</fieldset>
				<fieldset class="row">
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
		</div>

		{#if !loaded}
			<Skeleton variant="cards" count={3} />
		{:else if open.length}
			{@render cards(open)}
		{:else if !concluded.length}
			<p class="muted">{t('home.none')}</p>
		{/if}
	</section>
	{#if concluded.length}
		<section aria-labelledby="concluded-h">
			<div class="head"><h2 id="concluded-h">{t('home.concluded')}</h2></div>
			{@render cards(concluded)}
		</section>
	{/if}
</div>

{#snippet cards(list: Debate[])}
	<ul class="debates">
		{#each list as d (d.id)}
			{@const synthesis = d.concluded_at && `/debates/${d.id}/synthesis`}
			<li>
				<a class="question" href={synthesis || `/debates/${d.id}`}>{d.question}</a>
				{#if d.group_name}<span class="badge group" class:private={d.visibility === 'PRIVATE'}>{d.visibility === 'PRIVATE' ? '🔒 ' : ''}{d.group_name}</span>{/if}
				{#if synthesis}<a class="open" href={synthesis}>{t('synthesis.dated', { date: day(d.concluded_at!) })}<span class="visually-hidden"> : {d.question}</span></a>
				{:else}<a class="open" href={`/debates/${d.id}/graph`}>{t('home.openGraph')}<span class="visually-hidden"> : {d.question}</span></a>{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<style>
	.home { display: flex; flex-direction: column; gap: 28px; padding-top: 12px; }
	h1 { margin: 0; font-size: clamp(2.1rem, 4.4vw, 3.5rem); line-height: 1.06; letter-spacing: -.035em; text-wrap: balance; }
	.head { display: flex; flex-wrap: wrap; gap: 12px; align-items: center; justify-content: space-between; margin-bottom: 18px; }
	h2 { margin: 0; font-size: 1.6rem; }
	.start { font-size: 1.06rem; font-weight: 700; min-height: 48px; padding: 0 20px; border: 2px solid var(--ink); background: transparent; }
	fieldset { border: none; padding: 0; margin: .6rem 0 0; }
	.debates { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 16px; }
	.debates li { background: var(--surface); border-radius: 12px; padding: 22px; display: flex; flex-direction: column; align-items: flex-start; gap: 16px; min-width: 0; }
	.question { color: var(--ink); font-size: 1.3rem; line-height: 1.3; font-weight: 700; text-decoration: none; text-wrap: pretty; overflow-wrap: anywhere; }
	.question:hover { text-decoration: underline; text-underline-offset: 4px; }
	.open { margin-top: auto; color: var(--ink); font-weight: 700; text-underline-offset: 4px; }
	.badge.group { color: var(--accent); }
	.badge.group.private { color: var(--warn); }
</style>
