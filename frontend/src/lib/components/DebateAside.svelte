<script lang="ts">
	// A moderator archives or deletes a debate, or brings it back, and says why to whoever opened it.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, DebateAction } from '$lib/types';

	let { debate, action, onclose, onchange }: { debate: Debate; action: DebateAction; onclose: () => void; onchange?: () => void } = $props();
	const own = $derived(debate.created_by === session.user?.id);
	let reason = $state('');
	let error = $state('');
	let field = $state<HTMLInputElement | null>(null);
	onMount(() => field?.focus());

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await api.moderateDebate(debate.id, action, reason.trim());
			if (action === 'DELETE') return goto('/moderation?tab=debates');
			onclose();
			onchange?.();
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="dialog card" role="dialog" aria-modal="true" aria-labelledby="aside-h">
	<form class="stack" onsubmit={submit}>
		<h2 id="aside-h">{t(`aside.${action}`)}</h2>
		<p class="which">{debate.question}</p>
		<p>{t(`aside.${action}.hint`)}</p>
		<div>
			<label for="aside-why">{t(own ? 'aside.whyOptional' : 'aside.why')}</label>
			<input id="aside-why" bind:this={field} bind:value={reason} required={!own} minlength="3" maxlength="2000" />
		</div>
		{#if error}<p class="error small" role="alert">{error}</p>{/if}
		<div class="row end">
			<button type="button" onclick={onclose}>{t('common.cancel')}</button>
			<button class={action === 'DELETE' ? 'danger' : 'primary'} type="submit">{t(`aside.${action}`)}</button>
		</div>
	</form>
</div>

<style>
	.scrim { position: fixed; inset: 0; background: rgb(0 0 0 / .3); z-index: 50; }
	.dialog { position: fixed; z-index: 51; left: 50%; top: 10vh; transform: translateX(-50%); width: min(34rem, calc(100vw - 32px)); max-height: 80vh; overflow-y: auto; }
	form { display: grid; gap: 14px; }
	h2, p { margin: 0; }
	.which { padding-left: .8rem; border-left: 3px solid var(--rule); color: var(--ink-2); overflow-wrap: anywhere; }
	.end { justify-content: flex-end; }
	.end button { min-height: 44px; }
</style>
