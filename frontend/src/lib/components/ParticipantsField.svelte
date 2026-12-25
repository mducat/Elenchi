<script lang="ts">
	// Who takes part in the debate being created. Models read public debates only.
	import { t } from '$lib/i18n.svelte';
	import { PARTICIPANTS, type Participants } from '$lib/types';

	let { value = $bindable(), isPrivate = false }: { value: Participants; isPrivate?: boolean } = $props();
	const id = $props.id();
	$effect(() => {
		if (isPrivate && value === 'MODELS') value = 'BOTH';
	});
</script>

<div>
	<label for={id}>{t('participants.title')}</label>
	<select {id} bind:value aria-describedby={`${id}-hint`}>
		{#each PARTICIPANTS as p (p)}<option value={p} disabled={isPrivate && p === 'MODELS'}>{t(`participants.${p}`)}</option>{/each}
	</select>
	<p id={`${id}-hint`} class="small muted">{t(isPrivate ? 'participants.private' : `participants.${value}.hint`)}</p>
</div>

<style>
	p { margin: .35rem 0 0; }
</style>
