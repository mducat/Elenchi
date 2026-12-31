<script lang="ts">
	// The rules of a debate. Everybody can read them; whoever runs the debate can change them as long
	// as it is open, for what comes next.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { LLM_GAPS, PARTICIPANTS, type Debate, type DebateSettings } from '$lib/types';
	import ChoiceField from '$lib/components/ChoiceField.svelte';
	import SettingsForm from '$lib/components/SettingsForm.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let rules = $state<DebateSettings | null>(null);
	let error = $state('');
	/** In the order of the list, whatever the order they were ticked in. */
	const tidy = (s: DebateSettings) => ({ ...s, llm_gaps: LLM_GAPS.filter((g) => s.llm_gaps.includes(g)) });
	function show(d: Debate) {
		debate = d;
		rules = tidy(d.settings);
	}
	$effect(() => {
		void session.handle; // what they may do
		error = '';
		api.getDebate(id).then(show, (e) => (error = errorMessage(e)));
	});

	const locked = $derived(!debate?.can_set || !!debate.concluded_at || !!debate.archived_at);
	const hidden = $derived(debate?.visibility === 'PRIVATE');
	const changed = $derived(!!rules && JSON.stringify(tidy(rules)) !== JSON.stringify(tidy(debate!.settings)));
	const who = $derived([{ value: 'RUNNERS' as const, label: t('rules.RUNNERS') }, { value: 'ANYONE' as const, label: t('rules.ANYONE') }]);
</script>

<svelte:head><title>{t('rules.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#if debate && rules}
	<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
	<h1>{t('rules.title')}</h1>
	<p class="intro">{t(debate.archived_at ? 'aside.closed' : debate.concluded_at ? 'rules.concluded' : debate.can_set ? 'rules.intro' : 'rules.readOnly')}</p>
	<SettingsForm {changed} {locked} onsave={async () => show(await api.setDebateSettings(id, tidy(rules!)))}>
		<section>
			<h2>{t('participants.title')}</h2>
			<ChoiceField legend={t('participants.legend')} hint={t('participants.hint')} bind:value={rules.participants}
				options={PARTICIPANTS.map((p) => ({ value: p, label: `${t(`participants.${p}`)}. ${t(`participants.${p}.${hidden ? 'private' : 'hint'}`)}` }))} />
		</section>
		<section>
			<h2>{t('concepts.title')}</h2>
			<fieldset aria-describedby="defining-hint">
				<legend class="visually-hidden">{t('concepts.title')}</legend>
				<label><input type="checkbox" bind:checked={rules.defining} /><span>{t('rules.defining')}<small id="defining-hint">{t('rules.defining.hint')}</small></span></label>
			</fieldset>
		</section>
		<section>
			<h2>{t('rules.who')}</h2>
			<ChoiceField legend={t('rules.conclude')} options={who} bind:value={rules.conclude} />
			<ChoiceField legend={t('rules.reopen')} hint={t('rules.reopen.hint')} options={who} bind:value={rules.reopen} />
			<ChoiceField legend={t('rules.themes')} options={who} bind:value={rules.themes} />
			<ChoiceField legend={t('rules.reword')} hint={t('rules.reword.hint')} options={who} bind:value={rules.reword} />
		</section>
		<section>
			<h2>{t('rules.repeats')}</h2>
			<ChoiceField legend={t('rules.repeats.legend')} hint={t('rules.repeats.hint')} bind:value={rules.repeats} options={[
				{ value: 'TWO', label: t('rules.repeats.TWO') }, { value: 'RULES', label: t('rules.repeats.RULES') }, { value: 'ONE', label: t('rules.repeats.ONE') }]} />
		</section>
		{#if rules.participants !== 'PEOPLE'}<section>
			<h2>{t('rules.llm')}</h2>
			<fieldset aria-describedby="llm-hint">
				<legend>{t('rules.llm.legend')}</legend>
				<p id="llm-hint">{t(rules.participants === 'MODELS' ? 'rules.llm.among' : hidden ? 'rules.llm.private' : 'rules.llm.hint')}</p>
				{#each LLM_GAPS as g (g)}
					<label><input type="checkbox" value={g} bind:group={rules.llm_gaps} /><span>{t(`rules.llm.${g}`)}</span></label>
				{/each}
			</fieldset>
			{#if !rules.llm_gaps.length && !hidden}<p>{t('rules.llm.none')}</p>{/if}
			{#if rules.participants === 'MODELS'}
				<fieldset aria-describedby="calculation-hint">
					<legend>{t('rules.calculation')}</legend>
					<label><input type="checkbox" bind:checked={rules.calculation} /><span>{t('rules.calculation.on')}<small id="calculation-hint">{t('rules.calculation.hint')}</small></span></label>
				</fieldset>
			{/if}
			{#if rules.participants === 'MODELS' && !hidden}
				<fieldset aria-describedby="start-hint">
					<legend>{t('rules.start')}</legend>
					<label><input type="checkbox" bind:checked={rules.starting_facts} /><span>{t('rules.start.on')}<small id="start-hint">{t('rules.start.hint')}</small></span></label>
				</fieldset>
				<ChoiceField legend={t('rules.checks')} hint={t('rules.checks.hint')} bind:value={rules.fact_checks}
					options={[0, 3, 6, 12].map((n) => ({ value: n, label: n ? t('rules.checks.most', { n }) : t('rules.checks.none') }))} />
			{/if}
		</section>{/if}
	</SettingsForm>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else}
	<Skeleton variant="header" />
	<Skeleton variant="cards" count={3} />
{/if}

<style>
	.crumb { color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	h1 { margin: 14px 0 10px; font-size: clamp(2rem, 4vw, 2.8rem); letter-spacing: -.03em; }
	.intro { max-width: 46rem; margin-bottom: 24px; color: var(--ink-3); }
	section p { margin: 10px 0 0; color: var(--ink-2); }
</style>
