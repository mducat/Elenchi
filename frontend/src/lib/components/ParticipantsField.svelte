<script lang="ts">
	// Who takes part in the debate being created.
	import { t } from '$lib/i18n.svelte';
	import { PARTICIPANTS, type Participants } from '$lib/types';

	let { value = $bindable(), isPrivate = false }: { value: Participants; isPrivate?: boolean } = $props();
	const id = $props.id();
</script>

<div>
	<label for={id}>{t('participants.title')}</label>
	<select {id} bind:value aria-describedby={`${id}-hint`}>
		{#each PARTICIPANTS as p (p)}<option value={p}>{t(`participants.${p}`)}</option>{/each}
	</select>
	<p id={`${id}-hint`} class="small muted">{t(isPrivate ? `participants.${value}.private` : `participants.${value}.hint`)}</p>
</div>

<style>
	p { margin: .35rem 0 0; }
</style>
