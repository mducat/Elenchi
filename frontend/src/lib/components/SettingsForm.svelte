<script lang="ts">
	// The frame of a page of settings: its fields, and one button that saves them together.
	import type { Snippet } from 'svelte';
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { changed, locked = false, onsave, children }: {
		/** Something is not saved yet. */
		changed: boolean;
		/** They can be read only. */
		locked?: boolean;
		onsave: () => Promise<unknown>; children: Snippet;
	} = $props();

	let saved = $state(false);
	let error = $state('');
	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await onsave();
			saved = true;
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form class="settings" onsubmit={save}>
	<fieldset class="all" disabled={locked}>{@render children()}</fieldset>
	{#if !locked}
		<div class="row" class:changed>
			<button class="primary" type="submit" disabled={!changed}>{t('settings.save')}</button>
			<p role="status">{changed ? t('settings.unsaved') : saved ? t('settings.saved') : ''}</p>
		</div>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
	{/if}
</form>

<style>
	.settings { max-width: 50rem; }
	.settings :global(fieldset) { min-width: 0; margin: 0; padding: 0; border: none; }
	.settings :global(section) { margin-bottom: 16px; padding: clamp(18px, 2.4vw, 28px); border-radius: 14px; background: var(--surface); }
	.settings :global(section h2) { margin: 0 0 14px; font-size: 1.2rem; }
	.settings :global(section > * + fieldset), .settings :global(section > label + label) { margin-top: 22px; }
	.settings :global(legend) { margin: 0 0 4px; font-size: 1.05rem; font-weight: 600; color: var(--ink); }
	.settings :global(fieldset p), .settings :global(label small) { margin: 0 0 6px; font-size: .92rem; color: var(--ink-3); }
	.settings :global(label) { display: flex; gap: 12px; align-items: flex-start; min-height: 40px; margin: 0; padding: 8px 0; font-size: 1rem; line-height: 1.45; color: var(--ink); }
	.settings :global(label small) { display: block; margin: 2px 0 0; }
	.settings :global(input) { flex: none; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
	.settings :global(label:not(:has(:disabled))) { cursor: pointer; }
	/* Whoever can only read them still sees which one holds. */
	.settings :global(label:has(:checked:disabled)) { font-weight: 600; }
	.row { gap: 16px; padding: 12px 0; background: var(--paper); }
	.row.changed { position: sticky; bottom: 0; }
	.row p { margin: 0; color: var(--ink-3); }
</style>
