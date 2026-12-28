<script lang="ts">
	// The language of a debate: read from its question until somebody chooses it.
	import { i18n, t } from '$lib/i18n.svelte';
	import { guessLanguage, languageName, languagesWith } from '$lib/languages';

	let { value = $bindable(), question }: { value: string; question?: string } = $props();
	const id = $props.id();
	let chosen = $state(false);
	$effect(() => {
		if (question !== undefined && !chosen) value = guessLanguage(question) ?? i18n.locale;
	});
</script>

<div>
	<label for={id}>{t('lang.ofDebate')}</label>
	<select {id} bind:value onchange={() => (chosen = true)} aria-describedby={`${id}-hint`}>
		{#each languagesWith(value) as l (l)}<option value={l} lang={l}>{languageName(l)}</option>{/each}
	</select>
	<p id={`${id}-hint`} class="small muted">{t(question === undefined ? 'lang.changeHint' : 'lang.hint')}</p>
</div>

<style>
	p { margin: .35rem 0 0; }
</style>
