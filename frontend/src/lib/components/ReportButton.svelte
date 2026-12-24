<script lang="ts">
	// "Report" for moderators: about behaviour and process abuse, never about whether a
	// claim is true — that is what objections are for.
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t } from '$lib/i18n.svelte';
	import type { ReportReason } from '$lib/types';

	let { targetType, targetId }: { targetType: 'contribution' | 'statement' | 'conflict' | 'claim_set' | 'user'; targetId: string } = $props();
	const REASONS: ReportReason[] = ['HARASSMENT', 'SPAM', 'MISINFORMATION_PROCESS', 'PRIVACY', 'OTHER'];

	let open = $state(false);
	let reason = $state<ReportReason>('HARASSMENT');
	let details = $state('');
	let done = $state(false);
	let error = $state('');

	async function send(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await api.report({ target_type: targetType, target_id: targetId, reason, details: details.trim() || undefined });
			done = true;
			open = false;
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

{#if session.handle}
	<span class="report">
		{#if done}
			<span class="thanks">{t('report.thanks')}</span>
		{:else}
			<button class="link" aria-expanded={open} onclick={() => (open = !open)}>{t('report.button')}</button>
		{/if}
		{#if open}
			<form class="pop" onsubmit={send}>
				<p class="hint">{t('report.hint')}</p>
				<select aria-label={t('report.reason')} bind:value={reason}>
					{#each REASONS as r}<option value={r}>{t(`report.reason.${r}`)}</option>{/each}
				</select>
				<textarea rows="2" maxlength="2000" placeholder={t('report.details')} bind:value={details}></textarea>
				{#if error}<p class="error small">{error}</p>{/if}
				<div class="buttons">
					<button type="button" onclick={() => (open = false)}>{t('quick.cancel')}</button>
					<button class="primary" type="submit">{t('report.send')}</button>
				</div>
			</form>
		{/if}
	</span>
{/if}

<style>
	.report { position: relative; display: inline-block; }
	.link { border: none; background: none; padding: 0; font-size: .78rem; color: var(--ink-3); cursor: pointer; text-decoration: underline; text-decoration-color: var(--rule); }
	.link:hover { color: var(--attack); }
	.thanks { font-size: .78rem; color: var(--ok); }
	.pop {
		position: absolute; z-index: 30; top: calc(100% + 4px); left: 0; width: 18rem; display: grid; gap: .5rem; padding: .8rem;
		background: var(--surface); border: 1px solid var(--rule); border-radius: 10px; box-shadow: 0 4px 18px rgb(0 0 0 / .12);
	}
	.hint { margin: 0; font-size: .78rem; color: var(--ink-3); }
	textarea { min-height: 3.2rem; }
	.buttons { display: flex; justify-content: flex-end; gap: .4rem; }
	.buttons button { font-size: .82rem; padding: .3rem .7rem; }
</style>
