<script lang="ts" module>
	/** What a post answers: another post, or one claim. */
	export interface ReplyTo { contribution_id?: string; statement_id?: string; author?: string; text: string }
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { takeDraft } from '$lib/draft';
	import { i18n, t, LOCALES } from '$lib/i18n.svelte';

	let { debateId, to, onposted, onclose }: {
		debateId: string; to?: ReplyTo;
		onposted: (contributionId: string, jobId?: string) => void;
		onclose: () => void;
	} = $props();
	// svelte-ignore state_referenced_locally
	let text = $state(to ? '' : takeDraft());
	let language = $state<string>(i18n.locale);
	let consent = $state(true);
	let error = $state('');
	let field = $state<HTMLTextAreaElement | null>(null);
	onMount(() => field?.focus());

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const r = await api.contribute(debateId, text, language, consent, to && { contribution_id: to.contribution_id, statement_id: to.statement_id });
			onposted(r.contribution_id, r.job_id);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form class="card stack" onsubmit={submit} aria-label={t(to ? 'contrib.reply' : 'debate.contribute')}>
	{#if to}
		<p class="to">{to.author ? t('reply.toPost', { who: to.author }) : t('reply.toClaim')} <q>{to.text}</q></p>
	{/if}
	<textarea id="contrib-text" aria-label={t(to ? 'contrib.reply' : 'contrib.aria')} bind:value={text} bind:this={field} required maxlength="20000"
		class:short={!!to} placeholder={t(to ? 'contrib.replyPlaceholder' : 'contrib.placeholder')}></textarea>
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
	<div class="row">
		<button class="primary" type="submit" disabled={!text.trim()}>{t('contrib.post')}</button>
		<button class="cancel" type="button" onclick={onclose}>{t('home.cancel')}</button>
	</div>
</form>

<style>
	.to { color: var(--ink-3); overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; line-clamp: 3; -webkit-line-clamp: 3; overflow: hidden; }
	textarea { margin: 0; font-size: 1.06rem; min-height: 8rem; }
	.short { min-height: 5.5rem; }
	button { min-height: 44px; padding: 0 22px; font-size: 1rem; }
	.cancel { border-color: var(--field); background: transparent; }
</style>
