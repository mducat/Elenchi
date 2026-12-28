<script lang="ts">
	// Which debates are listed: by default, those in the language of the site. Nothing to choose while there is no other.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { languageName, listedLanguage } from '$lib/languages';
	import { session } from '$lib/session.svelte';

	let { elsewhere = $bindable(false) }: {
		/** There are debates in a language that is not listed. */
		elsewhere?: boolean;
	} = $props();
	const id = $props.id();
	let counts = $state.raw<{ language: string; debates: number }[]>([]);
	$effect(() => {
		void session.handle; // who reads changes what there is
		api.languages().then((r) => (counts = r)).catch(() => {});
	});
	const listed = $derived(listedLanguage(page.url));
	const count = (l: string) => counts.find((c) => c.language === l)?.debates ?? 0;
	const choices = $derived([...new Set([i18n.locale as string, ...(listed ? [listed] : []), ...counts.map((c) => c.language)])]);
	$effect(() => {
		elsewhere = !!listed && counts.some((c) => c.language !== listed);
	});

	function choose(l: string) {
		const url = new URL(location.href); // a page may have changed it without the router
		if (l === i18n.locale) url.searchParams.delete('lang');
		else url.searchParams.set('lang', l);
		goto(url, { noScroll: true, keepFocus: true });
	}
</script>

{#if choices.length > 1}
	<div>
		<label for={id}>{t('lang.listed')}</label>
		<select {id} value={listed ?? 'all'} onchange={(e) => choose(e.currentTarget.value)}>
			{#each choices as l (l)}<option value={l} lang={l}>{languageName(l)} ({count(l)})</option>{/each}
			<option value="all">{t('lang.all')}</option>
		</select>
	</div>
{/if}

<style>
	div { display: inline-flex; gap: 8px; align-items: center; }
	label { margin: 0; white-space: nowrap; }
	select { width: auto; min-height: 44px; }
</style>
