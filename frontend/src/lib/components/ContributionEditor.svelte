<script lang="ts" module>
	/** What a post answers: another post, or one claim. */
	export interface ReplyTo { contribution_id?: string; statement_id?: string; author?: string; text: string }
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { takeDraft } from '$lib/draft';
	import { t } from '$lib/i18n.svelte';
	import { languageName, languagesWith } from '$lib/languages';
	import { writingIn } from '$lib/writing.svelte';
	import type { Contribution } from '$lib/types';

	let { debateId, to, edited, onposted, onclose }: {
		debateId: string; to?: ReplyTo;
		/** One's own post, to give it another text. */
		edited?: Contribution;
		onposted: (contributionId: string, jobId?: string) => void;
		onclose: () => void;
	} = $props();
	// svelte-ignore state_referenced_locally
	let text = $state(to || edited ? '' : takeDraft());
	// svelte-ignore state_referenced_locally
	let language = $state<string>(edited?.language ?? writingIn());
	// svelte-ignore state_referenced_locally
	let consent = $state(edited?.extraction_consent ?? true);
	let error = $state('');
	let field = $state<HTMLTextAreaElement | null>(null);
	let was = $state('');
	// svelte-ignore state_referenced_locally
	let loading = $state(!!edited);
	const same = $derived(!!edited && text === was && language === edited.language && consent === edited.extraction_consent);
	onMount(async () => {
		try { // moderation can hide it: only its history tells its author what it says
			if (edited) text = was = (await api.contributionVersions(edited.id)).at(-1)!.text;
			loading = false;
		} catch (err) {
			error = errorMessage(err);
		}
		field?.focus();
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const r = edited
				? await api.editContribution(edited.id, { text, language, extraction_consent: consent })
				: await api.contribute(debateId, text, language, consent, to && { contribution_id: to.contribution_id, statement_id: to.statement_id });
			onposted(r.contribution_id, r.job_id);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form class="card stack" onsubmit={submit} aria-label={t(edited ? 'contrib.edit' : to ? 'contrib.reply' : 'debate.contribute')}>
	{#if to}
		<p class="to">{to.author ? t('reply.toPost', { who: to.author }) : t('reply.toClaim')} <q>{to.text}</q></p>
	{/if}
	<textarea id="contrib-text" aria-label={t(edited ? 'contrib.edit' : to ? 'contrib.reply' : 'contrib.aria')} bind:value={text} bind:this={field} required readonly={loading} maxlength="20000"
		class:short={!!to} placeholder={t(to ? 'contrib.replyPlaceholder' : 'contrib.placeholder')}></textarea>
	<div class="row">
		<label for="lang" class="small">{t('common.language')}</label>
		<select id="lang" bind:value={language} style="width:auto">
			{#each languagesWith(language) as l (l)}<option value={l}>{languageName(l)}</option>{/each}
		</select>
		<label class="inline small">
			<input type="checkbox" bind:checked={consent} />
			{t('contrib.consent')}
		</label>
	</div>
	{#if edited}<p class="small muted">{t('contrib.kept')}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row">
		<button class="primary" type="submit" disabled={!text.trim() || same}>{t(edited ? 'contrib.save' : 'contrib.post')}</button>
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
