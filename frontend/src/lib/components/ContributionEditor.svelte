<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import { takeDraft } from '$lib/draft';
	import { i18n, t, LOCALES } from '$lib/i18n.svelte';

	let { debateId, onposted }: { debateId: string; onposted: (contributionId: string, jobId?: string) => void } = $props();
	let text = $state(takeDraft());
	let language = $state<string>(i18n.locale);
	let consent = $state(true);
	let busy = $state(false);
	let error = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const r = await api.contribute(debateId, text, language, consent);
			text = '';
			onposted(r.contribution_id, r.job_id);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}
</script>

<form class="card stack" onsubmit={submit} aria-labelledby="contrib-h">
	<h2 id="contrib-h" class="visually-hidden">{t('debate.contribute')}</h2>
	<textarea id="contrib-text" aria-label={t('contrib.aria')} bind:value={text} required maxlength="20000"
		placeholder={t('contrib.placeholder')}></textarea>
	<div class="row">
		<label for="lang" class="small">{t('common.language')}</label>
		<select id="lang" bind:value={language} style="width:auto">
			{#each LOCALES as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
		</select>
		<label class="inline small">
			<input type="checkbox" bind:checked={consent} />
			{t('contrib.consent')}
		</label>
	</div>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div><button class="primary" type="submit" disabled={busy || !text.trim()}>{busy ? t('contrib.posting') : t('contrib.post')}</button></div>
</form>

<style>
	textarea { margin: 0; font-size: 1.06rem; min-height: 8rem; }
	.primary { min-height: 44px; padding: 0 22px; font-size: 1rem; }
</style>
