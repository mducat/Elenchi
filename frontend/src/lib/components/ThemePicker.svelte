<script lang="ts">
	// What a debate is about, to find it among the others: a few themes of the list.
	import { t } from '$lib/i18n.svelte';
	import { byName, MAX_THEMES, themeName, THEMES, type Theme } from '$lib/themes';

	let { themes = $bindable() }: { themes: Theme[] } = $props();
</script>

<fieldset>
	<legend>{t('themes.title')}</legend>
	<p>{t('themes.hint', { n: MAX_THEMES })}</p>
	<div>
		{#each byName(THEMES) as x (x)}
			<label><input type="checkbox" value={x} bind:group={themes} disabled={themes.length >= MAX_THEMES && !themes.includes(x)} />{themeName(x)}</label>
		{/each}
	</div>
</fieldset>

<style>
	fieldset { border: none; margin: 0; padding: 0; }
	p { margin: 0 0 8px; font-size: .875rem; color: var(--ink-3); }
	div { display: flex; flex-wrap: wrap; gap: 8px; }
	label { display: inline-flex; gap: 8px; align-items: center; min-height: 40px; margin: 0; padding: 0 14px; border: 1px solid var(--field); border-radius: 999px; color: var(--ink); cursor: pointer; }
	label:has(:checked) { border-color: var(--ink); box-shadow: inset 0 0 0 1px var(--ink); font-weight: 600; }
	label:has(:disabled) { opacity: .55; cursor: not-allowed; }
	label:has(:focus-visible) { outline: 3px solid var(--accent); outline-offset: 2px; }
	input { width: auto; margin: 0; accent-color: var(--ink); outline: none; }
</style>
