<script lang="ts">
	// Everything a statement is connected to in one debate's graph: the arguments it
	// supports or is supported by, the objections it makes or faces (including undercuts
	// on the reasoning around it), the questions it answers, and related statements.
	import type { Graph, GraphEdge } from '$lib/types';
	import { t, tOr, statusLabel } from '$lib/i18n.svelte';

	let { graph, statementId, debateId }: { graph: Graph; statementId: string; debateId: string } = $props();

	type Ref = { id: string; text: string };
	type Item = {
		key: string;
		verb: string;
		refs: Ref[]; // statements to link (joined with "+")
		prefix?: string; // e.g. "the argument for"
		via?: string; // reasoning pattern
		context?: { label: string; ref?: Ref }; // e.g. which argument is being undercut
		why?: string; // for an objection, in the words of its author
		status?: string;
		attack?: boolean;
		question?: boolean;
	};
	type Group = { key: 'arguments' | 'against' | 'objects' | 'questions' | 'related'; title: string; items: Item[]; hidden?: number };
	const MAX_OPEN_QUESTIONS = 3; // the rest are one click away, in the debate's Questions tab

	const ATTACKS = new Set(['REBUT', 'UNDERCUT', 'UNDERMINE']);
	const live = (e: GraphEdge) => e.status !== 'RETRACTED';

	const groups = $derived.by((): Group[] => {
		const byId = new Map(graph.nodes.map((n) => [n.id, n]));
		const edges = graph.edges.filter(live);
		const premisesOf = (inf: string) => edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === inf).map((e) => e.source);
		const conclusionOf = (inf: string) => edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === inf)?.target;
		const ref = (id: string | undefined): Ref | undefined => {
			const n = id ? byId.get(id) : undefined;
			return n ? { id: n.id, text: n.label } : undefined;
		};
		const scheme = (inf: string) => {
			const label = byId.get(inf)?.label ?? '';
			return tOr(`scheme.${label}`, label);
		};
		// An attacker or target can be a statement or a whole argument (an inference):
		// an argument is shown through its conclusion, as "the argument for …".
		const side = (id: string): Pick<Item, 'refs' | 'prefix'> => {
			if (byId.get(id)?.type === 'INFERENCE') {
				const c = ref(conclusionOf(id));
				return { refs: c ? [c] : [], prefix: t('conn.argumentFor') };
			}
			const r = ref(id);
			return { refs: r ? [r] : [] };
		};
		const me = statementId;
		const asConclusion = edges.filter((e) => e.type === 'HAS_CONCLUSION' && e.target === me).map((e) => e.source);
		const asPremise = edges.filter((e) => e.type === 'HAS_PREMISE' && e.source === me).map((e) => e.target);
		const mine = new Set([me, ...asConclusion]); // objections made by this statement or by the argument for it

		const args: Item[] = [];
		for (const inf of asConclusion) {
			args.push({ key: `by:${inf}`, verb: t('conn.supportedBy'), refs: premisesOf(inf).map(ref).filter((r): r is Ref => !!r),
				via: scheme(inf), status: byId.get(inf)?.status });
		}
		for (const inf of asPremise) {
			const c = ref(conclusionOf(inf));
			const others = premisesOf(inf).filter((p) => p !== me).length;
			args.push({ key: `for:${inf}`, verb: t('conn.supports'), refs: c ? [c] : [], via: scheme(inf), status: byId.get(inf)?.status,
				context: others ? { label: t('conn.withOthers', { n: others }) } : undefined });
		}

		const against: Item[] = [];
		for (const e of edges.filter((e) => ATTACKS.has(e.type) && e.target === me)) {
			against.push({ key: e.id, verb: tOr(`attack.${e.type}`, t('attack.other')), ...side(e.source), status: e.status, attack: true, why: e.rationale });
		}
		for (const inf of asConclusion) {
			for (const e of edges.filter((e) => e.type === 'UNDERCUT' && e.target === inf)) {
				against.push({ key: e.id, verb: t('conn.reasoningForThis'), ...side(e.source), status: e.status, attack: true, why: e.rationale });
			}
		}
		for (const inf of asPremise) {
			const c = ref(conclusionOf(inf));
			for (const e of edges.filter((e) => e.type === 'UNDERCUT' && e.target === inf)) {
				against.push({ key: e.id, verb: t('conn.reasoningFromThis'), ...side(e.source), status: e.status, attack: true, why: e.rationale,
					context: c ? { label: t('conn.towards'), ref: c } : undefined });
			}
		}

		const objects: Item[] = [];
		for (const e of edges.filter((e) => ATTACKS.has(e.type) && mine.has(e.source))) {
			objects.push({ key: e.id, verb: tOr(`conn.${e.type}`, e.type), ...side(e.target), status: e.status, attack: true, why: e.rationale,
				context: e.source !== me ? { label: t('conn.throughArgument') } : undefined });
		}

		const questions: Item[] = [];
		let hiddenQuestions = 0;
		for (const e of edges.filter((e) => e.type === 'ANSWERS' && e.source === me)) {
			questions.push({ key: e.id, verb: t('conn.answers'), refs: [{ id: '', text: byId.get(e.target)?.label ?? '' }], question: true,
				status: byId.get(e.target)?.status });
		}
		for (const inf of asConclusion) {
			for (const e of edges.filter((e) => e.type === 'HAS_QC' && e.source === inf)) {
				const q = byId.get(e.target);
				if (q?.status !== 'OPEN') continue;
				if (questions.filter((x) => x.verb === t('conn.openQuestion')).length >= MAX_OPEN_QUESTIONS) hiddenQuestions++;
				else questions.push({ key: e.id, verb: t('conn.openQuestion'), refs: [{ id: '', text: q.label }], question: true });
			}
		}

		const related: Item[] = [];
		for (const e of edges.filter((e) => (e.type === 'DUPLICATE_OF' || e.type === 'REFINES') && (e.source === me || e.target === me))) {
			const out = e.source === me;
			related.push({ key: e.id, verb: tOr(`${out ? 'edgeOut' : 'edgeIn'}.${e.type}`, e.type), ...side(out ? e.target : e.source), status: e.status });
		}

		const all: Group[] = [
			{ key: 'arguments', title: t('conn.inArguments'), items: args },
			{ key: 'against', title: t('conn.against'), items: against },
			{ key: 'objects', title: t('conn.objects'), items: objects },
			{ key: 'questions', title: t('conn.questions'), items: questions, hidden: hiddenQuestions },
			{ key: 'related', title: t('conn.related'), items: related }
		];
		return all.filter((g) => g.items.length);
	});

	// Proposed and rejected links are shown, labelled; validated ones need no label.
	const shownStatus = (s?: string) => (s && s !== 'VALIDATED' && s !== 'OPEN' && s !== 'ANSWERED' ? statusLabel(s) : '');
</script>

{#if groups.length === 0}
	<p class="muted small">{t('conn.none')}</p>
{/if}

{#each groups as g (g.key)}
	<h3 class={`group ${g.key}`}>{g.title}</h3>
	<ul class="items">
		{#each g.items as it (it.key)}
			<li class:attack={it.attack} class:question={it.question} class:dim={it.status === 'REJECTED'}>
				<span class="verb">{it.verb}</span>
				{#if it.prefix}<span class="muted">{it.prefix}</span>{/if}
				{#each it.refs as r, i (i)}
					{#if i > 0}<span class="plus">+</span>{/if}
					{#if r.id}<a href={`/statements/${r.id}`}>{r.text}</a>{:else}<a href={`/debates/${debateId}?tab=questions`}>{r.text}</a>{/if}
				{/each}
				{#if it.context}
					<span class="context muted">
						{it.context.label}
						{#if it.context.ref}<a href={`/statements/${it.context.ref.id}`}>{it.context.ref.text}</a>{/if}
					</span>
				{/if}
				{#if it.why}<span class="context muted">{t('steps.why', { x: it.why })}</span>{/if}
				{#if it.via || shownStatus(it.status)}
					<span class="meta">
						{#if it.via}<span class="via" title={t('map.pattern')}>{it.via}</span>{/if}
						{#if shownStatus(it.status)}<span class="status">{shownStatus(it.status)}</span>{/if}
					</span>
				{/if}
			</li>
		{/each}
	</ul>
	{#if g.hidden}
		<a class="more" href={`/debates/${debateId}?tab=questions`}>{t('conn.moreQuestions', { n: g.hidden })}</a>
	{/if}
{/each}

<style>
	.group { font-family: var(--sans); font-size: .78rem; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); margin: 1rem 0 .4rem; }
	.group.against, .group.objects { color: var(--attack); }
	.items { list-style: none; margin: 0; padding: 0; display: grid; gap: .35rem; }
	li {
		font-size: .92rem; line-height: 1.45; padding: .35rem .65rem; border-radius: 0 6px 6px 0;
		border-left: 3px solid var(--accent); background: color-mix(in srgb, var(--accent) 5%, transparent);
	}
	li.attack { border-left-color: var(--attack); background: color-mix(in srgb, var(--attack) 6%, transparent); }
	li.question { border-left-color: var(--warn); background: color-mix(in srgb, var(--warn) 6%, transparent); }
	li.dim { opacity: .55; }
	.verb { font-weight: 600; font-size: .8rem; margin-right: .3rem; }
	li.attack .verb { color: var(--attack); }
	a { color: var(--ink); text-decoration: underline; text-decoration-color: var(--rule); text-underline-offset: 3px; }
	a:hover { text-decoration-color: var(--accent); }
	.more { display: inline-block; margin-top: .45rem; font-size: .85rem; font-family: var(--sans); text-decoration: none; color: var(--accent); }
	.plus { color: var(--ink-3); margin: 0 .25rem; }
	.context { display: block; font-size: .8rem; margin-top: .15rem; }
	.meta { display: inline-flex; gap: .4rem; margin-left: .4rem; vertical-align: middle; }
	.via { font-size: .72rem; color: var(--ink-3); border: 1px solid var(--rule); border-radius: 999px; padding: 0 .45rem; white-space: nowrap; }
	.status { font-size: .72rem; color: var(--warn); white-space: nowrap; }
</style>
