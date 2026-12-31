<script lang="ts">
	// One moderation decision, as seen by the person it concerns (who may appeal once)
	// or by a moderator (who may decide an appeal they did not cause).
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t, tOr, ago } from '$lib/i18n.svelte';
	import type { ModerationAction } from '$lib/types';
	import Skeleton from '$lib/components/Skeleton.svelte';


	const id = $derived(page.params.id as string);
	let a = $state<ModerationAction | null>(null);
	let error = $state('');
	let text = $state('');
	let reason = $state('');

	async function load() {
		try {
			a = await api.moderationAction(id);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		load();
	});

	const mine = $derived(!!a && a.affected_handle === session.user?.handle);
	const appealable = $derived(!!a && mine && a.appeal_status === 'NONE' && !['DISMISS', 'RESTORE', 'REINSTATE', 'UNARCHIVE', 'UNDELETE'].includes(a.action));
	const canDecide = $derived(!!a && !!session.user?.capabilities?.moderate && a.appeal_status === 'PENDING' && a.moderator_handle !== session.user?.handle && !mine);

	async function appeal(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			a = await api.appeal(id, text.trim());
		} catch (err) {
			error = errorMessage(err);
		}
	}
	async function decide(d: 'UPHOLD' | 'REVERSE') {
		error = '';
		try {
			a = await api.decideAppeal(id, d, reason.trim());
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if a}
	<p class="eyebrow">{t('mod.decision')}</p>
	<h1>{t(`mod.action.${a.action}`)}</h1>
	<p class="muted">{tOr(`mod.target.${a.target_type}`, a.target_type)}{a.debate_title ? ` · ${a.debate_title}` : ''}{a.affected_handle ? ` · ${a.affected_handle}` : ''} · {t('mod.decidedBy', { handle: a.moderator_handle })} · {ago(a.created_at)}</p>
	<blockquote>{a.reason}</blockquote>
	{#if a.action === 'SUSPEND' && mine && a.appeal_status !== 'REVERSED'}<p class="notice small">{t('mod.suspendedNote')}</p>{/if}

	<section class="appeal">
		<h2>{t('mod.appeal')}</h2>
		{#if a.appeal_status === 'NONE'}
			{#if appealable}
				<form class="stack" onsubmit={appeal}>
					<label for="appeal">{t('mod.appealHow')}</label>
					<textarea id="appeal" bind:value={text} required minlength="10" maxlength="2000"></textarea>
					<div><button class="primary" type="submit">{t('mod.sendAppeal')}</button></div>
				</form>
			{:else}
				<p class="muted small">{t('mod.noAppeal')}</p>
			{/if}
		{:else}
			<p><strong>{t(`mod.appealStatus.${a.appeal_status}`)}</strong></p>
			{#if a.appeal_text}<blockquote>{a.appeal_text}</blockquote>{/if}
			{#if a.appeal_reason}<p class="small">{t('mod.reasonLabel')} {a.appeal_reason}</p>{/if}
			{#if a.appeal_status === 'PENDING' && mine}<p class="muted small">{t('mod.appealPending')}</p>{/if}
			{#if canDecide}
				<div class="row">
					<input aria-label={t('mod.reason')} placeholder={t('mod.appealReasonPh')} bind:value={reason} style="flex:1" />
					<button onclick={() => decide('UPHOLD')}>{t('mod.uphold')}</button>
					<button class="primary" onclick={() => decide('REVERSE')}>{t('mod.reverse')}</button>
				</div>
			{/if}
		{/if}
	</section>
{:else if !error}
	<Skeleton variant="header" />
	<Skeleton variant="lines" count={3} />
{/if}

<style>
	.eyebrow { margin: 0 0 .3rem; font-size: .75rem; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); }
	blockquote { margin: .6rem 0 1rem; padding: .5rem .9rem; border-left: 3px solid var(--rule); font-size: 1.05rem; background: var(--surface); max-width: 46rem; }
	.appeal { margin-top: 2rem; max-width: 46rem; }
	.appeal h2 { font-family: var(--sans); font-size: .8rem; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); }
</style>
