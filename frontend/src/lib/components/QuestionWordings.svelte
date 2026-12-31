<script lang="ts">
	// Under the question of a debate: how it was worded before, and the way to give it clearer words.
	import { day, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, DebateConcepts, DebateWordings } from '$lib/types';
	import RewordForm from './RewordForm.svelte';

	let { debate, wordings, concepts, writing = $bindable(false), onchange }: {
		debate: Debate; wordings: DebateWordings; concepts: DebateConcepts | null;
		/** The form for the question is open. */
		writing?: boolean;
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	let told = $state('');
	const former = $derived(wordings.question.slice(0, -1).reverse());
	const now = $derived(wordings.question.at(-1)!);
	const canWrite = $derived(!!session.handle && !debate.concluded_at && !debate.archived_at && (debate.can_reword || debate.settings.participants !== 'MODELS'));
	const by = (w: { author?: string; model?: string }) => w.model ?? w.author ?? t('notif.someone');

	function done() {
		writing = false;
		told = debate.can_reword ? '' : t('reword.proposed');
		return onchange();
	}
</script>

{#if former.length || canWrite}
	<div class="line">
		{#if former.length}
			<details>
				<summary>{t('reword.since', { date: day(now.since) })}</summary>
				{#if now.reason}<p>{t('reword.why', { who: by(now), x: now.reason })}</p>{/if}
				<ol>
					{#each former as w (w.number)}
						<li>
							<p class="old">{w.text}</p>
							<p class="muted">{t('reword.under', { date: day(w.since), arguments: t('count.arguments', { n: w.arguments }), objections: t('count.objections', { n: w.objections }) })}{#if w.reason}{' '}{t('reword.why', { who: by(w), x: w.reason })}{/if}</p>
						</li>
					{/each}
				</ol>
			</details>
		{/if}
		{#if canWrite && !writing}<button class="quiet" onclick={() => { writing = true; told = ''; }}>{t(debate.can_reword ? 'reword.do' : 'reword.suggest')}</button>{/if}
	</div>
{/if}
{#if told}<p role="status" class="told">{told}</p>{/if}
{#if writing && canWrite}
	<RewordForm debateId={debate.id} was={debate.question} may={debate.can_reword} {concepts} ondone={done} onclose={() => (writing = false)} />
{/if}

<style>
	.line { display: flex; flex-wrap: wrap; gap: 4px 20px; align-items: flex-start; margin-top: -8px; color: var(--ink-3); }
	details[open] { flex: 1 0 100%; }
	summary, .quiet { min-height: 28px; padding: 0; cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
	.quiet { border: none; background: none; font-size: 1rem; color: var(--ink-3); }
	.quiet:hover, summary:hover { color: var(--ink); }
	p { margin: 0; max-width: 50rem; overflow-wrap: anywhere; }
	ol { display: grid; gap: 14px; margin: 10px 0 0; padding: 0; list-style: none; }
	ol li { padding-left: 14px; border-left: 3px solid var(--rule); }
	.old { color: var(--ink-2); }
	.told { color: var(--ink-3); }
</style>
