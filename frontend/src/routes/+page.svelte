<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import type { Debate, Group, Participants } from '$lib/types';
	import { keepDraft } from '$lib/draft';
	import { session } from '$lib/session.svelte';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import { base, languageName, listedLanguage } from '$lib/languages';
	import LanguageField from '$lib/components/LanguageField.svelte';
	import LanguageFilter from '$lib/components/LanguageFilter.svelte';
	import AnswerFields from '$lib/components/AnswerFields.svelte';
	import SimilarDebates from '$lib/components/SimilarDebates.svelte';
	import TextWorkshop from '$lib/components/TextWorkshop.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import ParticipantsField from '$lib/components/ParticipantsField.svelte';
	import ThemePicker from '$lib/components/ThemePicker.svelte';
	import { byName, themeName, THEMES, type Theme } from '$lib/themes';

	let debates = $state<Debate[]>([]);
	const open = $derived(debates.filter((d) => !d.concluded_at));
	const concluded = $derived(debates.filter((d) => d.concluded_at));
	let loaded = $state(false);
	let error = $state('');
	let title = $state('');
	let question = $state('');
	let answers = $state<string[]>([]);
	let themes = $state<Theme[]>([]);
	let defining = $state(true);
	let written = $state<string>(i18n.locale);
	let kind = $state<'INQUIRY' | 'DELIBERATION'>('DELIBERATION');

	/** The only one listed, from the address. */
	const theme = $derived(THEMES.find((x) => x === page.url.searchParams.get('theme')) ?? null);
	const language = $derived(listedLanguage(page.url));
	let elsewhere = $state(false);
	/** The address of this list with another theme, or in another language. */
	const at = (x: Theme | null, lang = page.url.searchParams.get('lang')) =>
		`/?${new URLSearchParams({ ...(x && { theme: x }), ...(lang && { lang }) })}`.replace(/\?$/, '');
	let known = $state<{ theme: Theme; debates: number }[]>([]);
	let next = $state<string>();
	$effect(() => {
		const [only, spoken] = [theme, language];
		let current = true;
		loaded = false;
		api.listDebates(only, spoken)
			.then((r) => current && ((debates = r.items), (next = r.next_cursor)))
			.catch((e) => current && (error = errorMessage(e)))
			.finally(() => current && (loaded = true));
		return () => (current = false);
	});
	$effect(() => {
		let current = true;
		api.themes(language).then((r) => current && (known = r)).catch(() => {});
		return () => (current = false);
	});
	// On a phone the themes are on one line that slides: the one listed is kept in view.
	let row = $state<HTMLElement | null>(null);
	$effect(() => {
		void theme;
		const on = row?.querySelector<HTMLElement>('[aria-current]');
		if (row && on) row.scrollLeft = on.offsetLeft - row.offsetLeft - (row.clientWidth - on.offsetWidth) / 2;
	});
	async function more() {
		const [only, spoken] = [theme, language];
		try {
			const r = await api.listDebates(only, spoken, next);
			if (only !== theme || spoken !== language) return;
			debates.push(...r.items);
			next = r.next_cursor;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	let creating = $state(false);
	let titleInput = $state<HTMLInputElement | null>(null);
	/** Written in the workshop, to go on with once the debate exists. */
	let firstText = '';
	async function start(text = '') {
		firstText = text;
		if (text) defining = false; // it is the first argument
		creating = true;
		await tick();
		titleInput?.focus();
	}

	// Where the new debate lives: everyone's, or one of your groups (public or private).
	let groups = $state<Group[]>([]);
	let where = $state('public');
	let participants = $state<Participants>('BOTH');
	$effect(() => {
		if (!session.handle) return;
		api.myGroups().then((g) => (groups = g)).catch(() => {});
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		try {
			const [gid, vis] = where === 'public' ? [undefined, undefined] : where.split(':');
			const d = await api.createDebate({ title, question, kind, language: written, answers: answers.filter((a) => a.trim()), themes, participants, defining,
				group_id: gid, visibility: vis as 'PUBLIC' | 'PRIVATE' | undefined });
			keepDraft(firstText);
			goto(`/debates/${d.id}${firstText && !defining ? '?tab=discussion&write=1' : defining ? '?tab=concepts' : ''}`);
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
				<LanguageField bind:value={written} {question} />
				<SimilarDebates {question} />
				<fieldset>
					<legend>{t('answers.title')}</legend>
					<p class="small muted">{t('answers.hint')}</p>
					<AnswerFields bind:answers {question} />
				</fieldset>
				<ThemePicker bind:themes />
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
				<ParticipantsField bind:value={participants} isPrivate={where.endsWith(':PRIVATE')} />
				<div>
					<label class="inline"><input type="checkbox" bind:checked={defining} aria-describedby="defining-hint" /> {t('concepts.first')}</label>
					<p id="defining-hint" class="small muted">{t('concepts.firstHint')}</p>
				</div>
				<button class="primary" type="submit">{t('home.create')}</button>
			</form>
		</div>

		<div class="filter"><LanguageFilter bind:elsewhere /></div>
		{#if known.length}
			<nav class="themes" bind:this={row} aria-label={t('themes.title')} data-sveltekit-noscroll data-sveltekit-keepfocus>
				<a href={at(null)} aria-current={theme ? undefined : 'true'}>{t('themes.all')}</a>
				{#each byName(known.map((x) => x.theme)) as x (x)}
					<a href={at(x)} aria-current={theme === x ? 'true' : undefined}>{themeName(x)} <span>{known.find((k) => k.theme === x)!.debates}</span></a>
				{/each}
			</nav>
		{/if}

		{#if !loaded}
			<Skeleton variant="cards" count={3} />
		{:else if open.length}
			{@render cards(open)}
		{:else if !concluded.length}
			<p class="muted">{t(theme ? 'themes.none' : elsewhere && language === i18n.locale ? 'lang.none' : 'home.none')}
				{#if elsewhere}{' '}<a href={at(theme, 'all')} data-sveltekit-noscroll>{t('lang.seeAll')}</a>{/if}</p>
		{/if}
	</section>
	{#if loaded && concluded.length}
		<section aria-labelledby="concluded-h">
			<div class="head"><h2 id="concluded-h">{t('home.concluded')}</h2></div>
			{@render cards(concluded)}
		</section>
	{/if}
	{#if loaded && next}<button class="start" onclick={more}>{t('home.more')}</button>{/if}
</div>

{#snippet cards(list: Debate[])}
	<ul class="debates">
		{#each list as d (d.id)}
			{@const synthesis = d.concluded_at && `/debates/${d.id}/synthesis`}
			<li>
				<a class="question" lang={d.language} href={synthesis || `/debates/${d.id}`}>{d.question}</a>
				{#if d.themes.length}<p>{byName(d.themes).map(themeName).join(' · ')}</p>{/if}
				{#if base(d.language) !== i18n.locale}<span class="badge" lang={d.language}>{languageName(d.language)}</span>{/if}
				{#if d.group_name}<span class="badge group" class:private={d.visibility === 'PRIVATE'}>{d.visibility === 'PRIVATE' ? '🔒 ' : ''}{d.group_name}</span>{/if}
				{#if d.settings.participants === 'MODELS'}<span class="badge">{t('participants.among')}</span>{/if}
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
	h2 { margin: 0; font-size: 1.6rem; scroll-margin-top: 90px; }
	.start { font-size: 1.06rem; font-weight: 700; min-height: 48px; padding: 0 20px; border: 2px solid var(--ink); background: transparent; }
	.home > .start { align-self: center; }
	.filter:not(:empty) { margin-bottom: 14px; }
	.themes { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 18px; }
	.themes a { display: inline-flex; gap: 6px; align-items: center; min-height: 40px; padding: 0 14px; border-radius: 999px; background: var(--surface); color: var(--ink); text-decoration: none; }
	.themes a:hover { text-decoration: underline; text-underline-offset: 3px; }
	.themes [aria-current] { background: var(--ink); color: var(--paper); font-weight: 600; }
	.themes a:not([aria-current]) span { color: var(--ink-3); }
	@media (max-width: 640px) {
		.themes { flex-wrap: nowrap; margin-inline: -16px; padding: 4px 16px; overflow-x: auto; scrollbar-width: none; }
		.themes a { flex: none; }
	}
	fieldset { border: none; padding: 0; margin: .6rem 0 0; }
	.debates { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 16px; }
	.debates li { background: var(--surface); border-radius: 12px; padding: 22px; display: flex; flex-direction: column; align-items: flex-start; gap: 16px; min-width: 0; }
	.question { color: var(--ink); font-size: 1.3rem; line-height: 1.3; font-weight: 700; text-decoration: none; text-wrap: pretty; overflow-wrap: anywhere; }
	.question:hover { text-decoration: underline; text-underline-offset: 4px; }
	li p { margin: 0; color: var(--ink-3); }
	.open { margin-top: auto; color: var(--ink); font-weight: 700; text-underline-offset: 4px; }
	.badge.group { color: var(--accent); }
	.badge.group.private { color: var(--warn); }
</style>
