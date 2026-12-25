<script lang="ts">
	// How the application works for the reader alone. The rules of a debate are in the debate.
	import { api } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { UserSettings } from '$lib/types';
	import ChoiceField from '$lib/components/ChoiceField.svelte';
	import SettingsForm from '$lib/components/SettingsForm.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	type Switch = { [K in keyof UserSettings]: UserSettings[K] extends boolean ? K : never }[keyof UserSettings];

	let mine = $state<UserSettings | null>(null);
	const now = $derived(session.user?.settings);
	$effect(() => {
		mine = now ? { ...now } : null; // those of somebody else when the identity changes
	});
	const changed = $derived(!!mine && JSON.stringify(mine) !== JSON.stringify(now));
</script>

<svelte:head><title>{t('settings.title')} · Elenchi</title></svelte:head>

{#snippet yes(key: Switch)}
	<label><input type="checkbox" bind:checked={mine![key]} /><span>{t(`settings.${key}`)}<small>{t(`settings.${key}.hint`)}</small></span></label>
{/snippet}

<h1>{t('settings.title')}</h1>
<p class="intro">{t('settings.intro')}</p>

{#if mine}
	<SettingsForm {changed} onsave={async () => (session.user = await api.setMySettings(mine!))}>
		<section>
			<h2>{t('accept.title')}</h2>
			{@render yes('accept_own')}
			{@render yes('reviewed_oppositions')}
			{@render yes('show_named')}
		</section>
		<section>
			<h2>{t('settings.lists')}</h2>
			<ChoiceField legend={t('settings.list_order')} bind:value={mine.list_order} options={[
				{ value: 'DEVELOPED', label: t('settings.list_order.DEVELOPED') }, { value: 'WRITTEN', label: t('settings.list_order.WRITTEN') }]} />
			<ChoiceField legend={t('settings.list_length')} bind:value={mine.list_length}
				options={([8, 20, 50] as const).map((value) => ({ value, label: String(value) }))} />
		</section>
		<section>
			<h2>{t('settings.told')}</h2>
			{@render yes('tell_conclusions')}
			{@render yes('tell_repeats')}
			{@render yes('llm_proposals')}
		</section>
	</SettingsForm>
{:else if session.mode !== 'unknown' && !session.handle}
	<p class="card">{t('settings.signIn')}</p>
{:else}
	<Skeleton variant="cards" count={3} />
{/if}

<style>
	.intro { max-width: 46rem; margin-bottom: 24px; color: var(--ink-3); }
</style>
