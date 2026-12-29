<script lang="ts">
	// Right-click menu of the graph page: what can be added depends on what was clicked.
	//   statement → a reason for it, a conclusion from it, a contradiction, a premise dispute
	//   argument  → an undercut (challenge the reasoning), optionally tied to a critical question
	//   question  → an answer
	//   empty     → a new statement
	// Everything goes through the normal API, so arguments and objections are created
	// PROPOSED and still need another participant's review.
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { onScreen, writingIn } from '$lib/writing.svelte';
	import { i18n, t, tOr, kindLabel } from '$lib/i18n.svelte';
	import type { ConflictKind, Graph, GraphNode, Scheme, StatementKind, ObjectionType } from '$lib/types';
	import { OBJECTION_TYPES } from '$lib/reviews';

	type Action = 'statement' | 'support' | 'conclude' | 'rebut' | 'undermine' | 'undercut' | 'answer';

	let { graph, debateId, node, at, onclose, ondone }: {
		graph: Graph;
		debateId: string;
		node: GraphNode | null;
		at: { x: number; y: number };
		onclose: () => void;
		/** After a successful change: the node to select (if any) and a message to show. */
		ondone: (selectId: string | null, message: string) => void;
	} = $props();

	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];
	const NEEDS_SCHEME: Action[] = ['support', 'conclude'];
	const OBJECTIONS: Action[] = ['rebut', 'undermine', 'undercut'];

	let action = $state<Action | null>(null);
	let text = $state('');
	let kind = $state<StatementKind>('FACT');
	let scheme = $state('causal_reasoning');
	let rationale = $state('');
	let type = $state<ObjectionType | ''>('');
	let cq = $state('');
	let schemes = $state<Scheme[]>([]);
	let busy = $state(false);
	let error = $state('');

	const isPremise = $derived(!!node && graph.edges.some((e) => e.type === 'HAS_PREMISE' && e.source === node.id));
	const actions = $derived.by((): Action[] => {
		if (!node) return ['statement'];
		switch (node.type) {
			case 'STATEMENT':
				return ['support', 'conclude', 'rebut', ...(isPremise ? (['undermine'] as Action[]) : [])];
			case 'INFERENCE':
				return ['undercut'];
			case 'CRITICAL_QUESTION':
				return node.status === 'OPEN' ? ['answer'] : [];
			default:
				return [];
		}
	});
	// Open questions on the argument being undercut: citing one makes the rationale optional.
	const openQuestions = $derived(
		node?.type === 'INFERENCE'
			? graph.edges
					.filter((e) => e.type === 'HAS_QC' && e.source === node.id)
					.map((e) => graph.nodes.find((n) => n.id === e.target))
					.filter((q): q is GraphNode => q?.status === 'OPEN')
			: []
	);
	const rationaleRequired = $derived(!!action && OBJECTIONS.includes(action) && !cq);

	$effect(() => {
		void i18n.locale;
		if (action && NEEDS_SCHEME.includes(action) && !schemes.length) api.schemes().then((r) => (schemes = r.schemes));
	});

	function choose(a: Action) {
		action = a;
		error = '';
		if (a === 'conclude' || (a === 'support' && node?.kind === 'NORM')) {
			// A practical conclusion ("should…") is usually reached through goals and values.
			kind = a === 'conclude' ? 'NORM' : 'FACT';
			scheme = 'practical_reasoning';
		}
	}

	const TEXT_LABEL: Record<Action, Parameters<typeof t>[0]> = {
		statement: 'quick.textStatement', support: 'quick.textReason', conclude: 'quick.textConclusion',
		rebut: 'quick.textObjection', undermine: 'quick.textObjection', undercut: 'quick.textObjection', answer: 'quick.textAnswer'
	};

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!action || busy) return;
		// Checked here too (trimmed, like the API) so a statement is never left unlinked.
		if (rationaleRequired && [...rationale.trim()].length < 10) {
			error = t('err.rationale_required');
			return;
		}
		busy = true;
		error = '';
		const language = writingIn();
		let created: string | null = null;
		try {
			if (action === 'answer') {
				const q = await api.answerQuestion(node!.id, { mode: 'ANSWER', answer: { text, kind, language } });
				return ondone(q.answer_statement_id ?? null, t('quick.answered'));
			}
			const s = await api.createStatement(debateId, { text, kind, language });
			created = s.id;
			switch (action) {
				case 'statement':
					return ondone(s.id, t('build.added'));
				case 'support':
					await api.createInference(debateId, { scheme, premise_ids: [s.id], conclusion_id: node!.id });
					return ondone(s.id, t('build.inferenceProposed'));
				case 'conclude':
					await api.createInference(debateId, { scheme, premise_ids: [node!.id], conclusion_id: s.id });
					return ondone(s.id, t('build.inferenceProposed'));
				default: {
					const k: ConflictKind = action === 'rebut' ? 'REBUT' : action === 'undermine' ? 'UNDERMINE' : 'UNDERCUT';
					await api.createConflict({
						debate_id: debateId, kind: k, source_statement_id: s.id,
						target_statement_id: k === 'UNDERCUT' ? undefined : node!.id,
						target_inference_id: k === 'UNDERCUT' ? node!.id : undefined,
						rationale: rationale.trim() || undefined, objection_type: type || undefined, critical_question_id: cq || undefined
					});
					return ondone(s.id, t('build.objectionProposed'));
				}
			}
		} catch (err) {
			// The statement exists but the link failed: show it rather than losing it.
			if (created) return ondone(created, t('quick.partial', { e: errorMessage(err) }));
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}

	// Keep the panel on screen.
	const width = $derived(action ? 352 : 260);
	// Offset from the cursor so the release of the right button does not land on the menu.
	const left = $derived(Math.max(8, Math.min(at.x + 4, (typeof window === 'undefined' ? 1200 : window.innerWidth) - width - 8)));
	// Its real height: the questions of an argument can arrive once the form is open.
	let height = $state(240);
	const top = $derived(Math.max(8, Math.min(at.y + 4, window.innerHeight - height - 8)));

	function autofocus(el: HTMLElement) {
		el.focus();
	}
	function focusIf(el: HTMLElement, first: boolean) {
		if (first) el.focus();
	}
	const short = (s: string) => (s.length > 90 ? s.slice(0, 89) + '…' : s);
</script>

<div class="quick" bind:offsetHeight={height} style:left={`${left}px`} style:top={`${top}px`} style:width={`${width}px`} role="dialog" tabindex="-1" aria-label={t('quick.menu')}
	oncontextmenu={(e) => !(e.target as Element).closest('input, textarea, select') && e.preventDefault()}>
	{#if onScreen.closed || !session.handle}
		<p class="muted small">{t(onScreen.closed === 'models' ? 'err.models_only' : onScreen.closed ? 'err.debate_concluded' : 'debate.needIdentity')}</p>
	{:else if !action}
		<p class="head">{t('quick.menu')}</p>
		{#if actions.length}
			<ul class="menu" role="menu">
				{#each actions as a, i (a)}
					<li role="none">
						<button role="menuitem" class:attack={OBJECTIONS.includes(a)} onclick={() => choose(a)}
							use:focusIf={i === 0}>{t(`quick.${a}`)}</button>
					</li>
				{/each}
				{#if node?.type === 'STATEMENT'}
					<li role="none" class="sep"><a role="menuitem" href={`/statements/${node.id}`}>{t('quick.open')}</a></li>
				{/if}
			</ul>
		{:else}
			<p class="muted small">{t('quick.nothing')}</p>
		{/if}
	{:else}
		<form class="form" onsubmit={submit}>
			<p class="head" class:attack={OBJECTIONS.includes(action)}>{t(`quick.${action}`)}</p>
			{#if node}<p class="about muted">{short(node.type === 'INFERENCE' ? `${t('type.INFERENCE')} · ${tOr(`scheme.${node.label}`, node.label)}` : node.label)}</p>{/if}
			<label>{t(TEXT_LABEL[action])}
				<textarea bind:value={text} required minlength="3" rows="3" use:autofocus></textarea>
			</label>
			<div class="row2">
				<label>{t('common.type')}
					<select bind:value={kind}>{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}</select>
				</label>
				{#if NEEDS_SCHEME.includes(action)}
					<label>{t('build.scheme')}
						<select bind:value={scheme}>{#each schemes as sc}<option value={sc.id}>{sc.name}</option>{/each}</select>
					</label>
				{/if}
			</div>
			{#if action === 'undercut' && openQuestions.length}
				<label>{t('build.cq')}
					<select bind:value={cq}>
						<option value="">{t('common.none')}</option>
						{#each openQuestions as q (q.id)}<option value={q.id}>{short(q.label)}</option>{/each}
					</select>
				</label>
			{/if}
			{#if OBJECTIONS.includes(action)}
				<label>{t('otype.ask')}
					<select bind:value={type}><option value="">{t('otype.unsaid')}</option>{#each OBJECTION_TYPES as x}<option value={x}>{t(`otype.${x}`)} : {t(`otype.means.${x}`)}</option>{/each}</select>
				</label>
				<label>{rationaleRequired ? t('quick.why') : t('quick.whyOptional')}
					<textarea bind:value={rationale} rows="2" required={rationaleRequired} minlength={rationaleRequired ? 10 : undefined}></textarea>
				</label>
			{/if}
			{#if error}<p class="error small" role="alert">{error}</p>{/if}
			<div class="buttons">
				<button type="button" onclick={onclose}>{t('quick.cancel')}</button>
				<button class="primary" type="submit" disabled={busy}>{busy ? t('quick.adding') : t('quick.add')}</button>
			</div>
		</form>
	{/if}
</div>

<style>
	.quick {
		position: fixed; z-index: 30; max-height: calc(100dvh - 16px); overflow-y: auto; padding: .5rem; background: var(--surface);
		border: 1px solid var(--rule); border-radius: 12px; box-shadow: 0 2px 6px rgb(0 0 0 / .1), 0 10px 30px rgb(0 0 0 / .15);
		font-size: .9rem;
	}
	.head { margin: .2rem .4rem .4rem; font-size: .75rem; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); }
	.head.attack { color: var(--attack); }
	.menu { list-style: none; margin: 0; padding: 0; display: grid; }
	.menu button, .menu a {
		display: block; width: 100%; text-align: left; padding: .45rem .6rem; border: none; border-radius: 8px;
		background: transparent; color: var(--ink); font: inherit; cursor: pointer; text-decoration: none;
	}
	.menu button:hover, .menu button:focus-visible, .menu a:hover { background: color-mix(in srgb, var(--accent) 12%, transparent); }
	.menu button.attack { color: var(--attack); }
	.menu button.attack:hover { background: color-mix(in srgb, var(--attack) 10%, transparent); }
	.sep { border-top: 1px solid var(--rule); margin-top: .3rem; padding-top: .3rem; }
	.sep a { color: var(--ink-2); font-size: .85rem; }
	.form { display: grid; gap: .6rem; padding: .3rem .4rem .4rem; }
	.form .head { margin: 0; }
	.about { margin: -.3rem 0 0; font-size: .9rem; }
	label { display: grid; gap: .25rem; margin: 0; font-size: .82rem; color: var(--ink-2); }
	.row2 { display: grid; grid-template-columns: auto 1fr; gap: .5rem; }
	.buttons { display: flex; justify-content: flex-end; gap: .5rem; }
	.error { margin: 0; }
</style>
