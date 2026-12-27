<script lang="ts">
	// What an objection does, who said so, and the reader's part in it: whoever objects says it, whoever wrote the target can
	// recognise it as a mere limit, and somebody else decides between them.
	import { api, errorMessage } from '$lib/api';
	import type { Objection } from '$lib/argumentTree';
	import { t } from '$lib/i18n.svelte';
	import { OBJECTION_TYPES } from '$lib/reviews';
	import type { ObjectionType, ObjectionTypeSaid } from '$lib/types';
	import { writer } from '$lib/writing.svelte';
	import ObjectionTag from './ObjectionTag.svelte';

	let { objection: o, target, reply, onchange }: {
		objection: Objection;
		/** Who wrote what it aims at. */
		target?: string;
		/** It aims at another objection. */
		reply: boolean; onchange: () => unknown;
	} = $props();
	const LEAST = 10; // characters, like the server
	const id = $props.id();

	const last = $derived(o.types.at(-1));
	const decided = $derived(o.types.findLast((x) => x.said_by === 'ARBITER'));
	const disputed = $derived(last?.said_by === 'TARGET' ? last : undefined);
	const me = $derived(writer.user?.id);
	/** What the reader can say, if anything. */
	const part = $derived(
		!me ? '' : o.by === me ? (decided && o.type === 'LIMIT' ? '' : 'AUTHOR')
		: target === me ? (decided || disputed || o.type === 'LIMIT' ? '' : 'TARGET')
		: disputed && (writer.user?.capabilities?.review ?? true) ? 'ARBITER' : ''
	);
	const choices = $derived<ObjectionType[]>(part === 'TARGET' || (part === 'AUTHOR' && decided) ? ['LIMIT'] : OBJECTION_TYPES);
	const who = (x: ObjectionTypeSaid) => (x.side === 'FOR' || x.side === 'AGAINST' ? t(`agents.side.${x.side}`) : x.side === 'MODERATOR' ? t('otype.moderator') : (x.side ?? x.by ?? t('facts.somebody')));

	let open = $state(false);
	let type = $state<ObjectionType | ''>('');
	let reason = $state('');
	let error = $state('');
	let busy = $state(false);
	function start() {
		[open, type, reason, error] = [true, choices.length === 1 ? choices[0] : part === 'AUTHOR' ? (o.type ?? '') : '', '', ''];
	}
	async function say(e: SubmitEvent) {
		e.preventDefault();
		if (!type) return;
		busy = true;
		error = '';
		try {
			await api.sayObjectionType(o.id, type, reason.trim() || undefined);
			open = false;
			await onchange();
		} catch (err) {
			error = errorMessage(err);
		}
		busy = false;
	}
</script>

{#if o.type || last || part}
	<div class="type">
		{#if o.type}<p><ObjectionTag type={o.type} effect {reply} /></p>{/if}
		{#if disputed}<p>{t('otype.disputed', { who: who(disputed), x: disputed.reason ?? '' })}</p>
		{:else if decided}<p>{t('otype.decided', { who: who(decided), x: decided.reason ?? '' })}</p>{/if}
		{#if open && part}
			<form onsubmit={say}>
				{#if choices.length > 1}
					<fieldset>
						<legend>{t('otype.ask')}</legend>
						{#each choices as c (c)}<label class="check"><input type="radio" name={id} value={c} required bind:group={type} /><span><strong>{t(`otype.${c}`)}</strong>{' : '}{t(`otype.means.${c}`)}</span></label>{/each}
					</fieldset>
				{/if}
				{#if part !== 'AUTHOR'}
					<label for={`${id}-why`}>{t(part === 'TARGET' ? 'otype.whichLimit' : 'otype.whyDecide')}</label>
					<textarea id={`${id}-why`} rows="2" required minlength={LEAST} maxlength="500" bind:value={reason}></textarea>
				{/if}
				{#if error}<p class="error" role="alert">{error}</p>{/if}
				<div class="row"><button class="primary" type="submit" disabled={busy}>{t('otype.say')}</button><button type="button" onclick={() => (open = false)}>{t('home.cancel')}</button></div>
			</form>
		{:else if part}<button class="linkish" onclick={start}>{t(part === 'AUTHOR' && decided ? 'otype.do.SOFTEN' : `otype.do.${part}`)}</button>{/if}
	</div>
{/if}

<style>
	.type { display: grid; gap: 8px; justify-items: start; margin: 10px 0; }
	p { margin: 0; line-height: 1.45; }
	p.error { color: var(--attack); }
	form { display: grid; gap: 10px; width: 100%; }
	fieldset { display: grid; gap: 6px; margin: 0; padding: 0; border: none; }
	legend { padding: 0; margin-bottom: 4px; font-weight: 600; }
	.check { display: flex; gap: 10px; align-items: baseline; min-height: 32px; margin: 0; color: var(--ink); }
	.linkish { padding: 0; border: none; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
</style>
