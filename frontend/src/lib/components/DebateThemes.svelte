<script lang="ts">
	// What a debate is about, and its language when it is not the one of the site: each leads to the other
	// debates that have it. Whoever the
	// rules of the debate let can change them, even once it is concluded.
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { base, languageName } from '$lib/languages';
	import LanguageField from './LanguageField.svelte';
	import { byName, themeName, type Theme } from '$lib/themes';
	import type { Debate } from '$lib/types';
	import ThemePicker from './ThemePicker.svelte';

	let { debate, onchange }: { debate: Debate; onchange: (d: Debate) => void } = $props();

	let chosen = $state<Theme[] | null>(null); // while they are being changed
	let language = $state('');
	const foreign = $derived(base(debate.language) !== i18n.locale);
	const listed = $derived(foreign ? `&lang=${base(debate.language)}` : '');
	let error = $state('');
	let opener = $state<HTMLButtonElement | null>(null);
	async function close() {
		chosen = null;
		error = '';
		await tick();
		opener?.focus();
	}
	async function save(e: SubmitEvent) {
		e.preventDefault();
		try {
			onchange(await api.setThemes(debate.id, chosen!, language === base(debate.language) ? undefined : language));
			await close();
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

{#if chosen}
	<form class="card" onsubmit={save}>
		<ThemePicker bind:themes={chosen} />
		<LanguageField bind:value={language} />
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<div class="row">
			<button class="primary" type="submit">{t('themes.save')}</button>
			<button type="button" onclick={close}>{t('home.cancel')}</button>
		</div>
	</form>
{:else if foreign || debate.themes.length || debate.can_choose_themes}
	<p class="themes">
		{#if foreign}<a href={`/?lang=${base(debate.language)}#list-h`} lang={base(debate.language)}>{languageName(debate.language)}</a>{/if}
		{#each byName(debate.themes) as x (x)}<a href={`/?theme=${x}${listed}#list-h`}>{themeName(x)}</a>{/each}
		{#if debate.can_choose_themes}<button bind:this={opener} onclick={() => ((chosen = [...debate.themes]), (language = base(debate.language)))}>{t(debate.themes.length ? 'themes.change' : 'themes.choose')}</button>{/if}
	</p>
{/if}

<style>
	.themes { display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 0; }
	.themes > * { display: inline-flex; align-items: center; min-height: 28px; }
	.themes button { padding: 0; border: none; background: none; font-size: 1rem; color: var(--ink-3); text-decoration: underline; text-underline-offset: 3px; }
	form { display: grid; gap: 16px; margin: 0; padding: 20px 22px; border: none; }
	.row button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	.row button:not(.primary) { border-color: var(--field); background: transparent; }
</style>
