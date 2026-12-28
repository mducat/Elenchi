<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import type { ConflictKind, CriticalQuestion, Graph, Scheme, StatementKind, Value } from '$lib/types';
	import { i18n, t, kindLabel, statusLabel, nameOfValue } from '$lib/i18n.svelte';
	import { writingIn } from '$lib/writing.svelte';

	let { debateId, graph, questions, onchange }: { debateId: string; graph: Graph; questions: CriticalQuestion[]; onchange: () => void } = $props();

	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];
	const statements = $derived(graph.nodes.filter((n) => n.type === 'STATEMENT'));
	const inferences = $derived(graph.nodes.filter((n) => n.type === 'INFERENCE'));
	let schemes = $state<Scheme[]>([]);
	let values = $state<Value[]>([]);
	let error = $state('');
	let info = $state('');

	$effect(() => {
		void i18n.locale; // scheme names are localized by the server
		api.schemes().then((r) => (schemes = r.schemes));
		api.values().then((v) => (values = v));
	});

	// New statement
	let sText = $state('');
	let sKind = $state<StatementKind>('FACT');
	// New inference
	let premises = $state<string[]>([]);
	let conclusion = $state('');
	let scheme = $state('causal_reasoning');
	let infValues = $state<string[]>([]);
	// New attack
	let aKind = $state<ConflictKind>('UNDERCUT');
	let aSourceText = $state('');
	let aSourceKind = $state<StatementKind>('FACT');
	let aTarget = $state('');
	let aRationale = $state('');
	let aQuestion = $state('');

	async function run(fn: () => Promise<unknown>, ok: string) {
		error = '';
		info = '';
		try {
			await fn();
			info = ok;
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}

	const addStatement = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			await api.createStatement(debateId, { text: sText, kind: sKind, language: writingIn() });
			sText = '';
		}, t('build.added'));
	};

	const addInference = (e: SubmitEvent) => {
		e.preventDefault();
		run(() => api.createInference(debateId, { scheme, premise_ids: premises, conclusion_id: conclusion, value_ids: infValues }),
			t('build.inferenceProposed'));
	};

	const addAttack = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			const src = await api.createStatement(debateId, { text: aSourceText, kind: aSourceKind, language: writingIn() });
			await api.createConflict({
				debate_id: debateId, kind: aKind, source_statement_id: src.id,
				target_inference_id: aKind === 'UNDERCUT' ? aTarget : undefined,
				target_statement_id: aKind === 'UNDERCUT' ? undefined : aTarget,
				rationale: aRationale, critical_question_id: aQuestion || undefined
			});
			aSourceText = '';
			aRationale = '';
		}, t('build.objectionProposed'));
	};

	const cqsForTarget = $derived(questions.filter((q) => q.inference_id === aTarget));
	const schemeName = (id: string) => schemes.find((s) => s.id === id)?.name ?? id;
</script>

<div class="stack">
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if info}<p class="small" role="status">{info}</p>{/if}

	<form class="card stack" onsubmit={addStatement}>
		<h3>{t('build.addStatement')}</h3>
		<p class="small muted">{t('build.addStatementHint')}</p>
		<div class="row">
			<input aria-label={t('common.statement')} bind:value={sText} required style="flex:1" />
			<select aria-label={t('common.type')} bind:value={sKind} style="width:auto">{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}</select>
			<button class="primary" type="submit">{t('common.add')}</button>
		</div>
	</form>

	<form class="card stack" onsubmit={addInference}>
		<h3>{t('build.link')}</h3>
		<div class="grid2">
			<div>
				<label for="prem">{t('build.premises')}</label>
				<select id="prem" multiple size="6" bind:value={premises}>
					{#each statements as s}<option value={s.id}>[{kindLabel(s.kind)}] {s.label}</option>{/each}
				</select>
			</div>
			<div class="stack">
				<div>
					<label for="concl">{t('build.conclusion')}</label>
					<select id="concl" bind:value={conclusion} required>
						<option value="" disabled>{t('common.choose')}</option>
						{#each statements as s}<option value={s.id}>[{kindLabel(s.kind)}] {s.label}</option>{/each}
					</select>
				</div>
				<div>
					<label for="scheme">{t('build.scheme')}</label>
					<select id="scheme" bind:value={scheme}>{#each schemes as sc}<option value={sc.id}>{sc.name}</option>{/each}</select>
				</div>
				<div>
					<label for="vals">{t('build.values')}</label>
					<select id="vals" multiple size="3" bind:value={infValues}>{#each values as v}<option value={v.id}>{nameOfValue(v)}</option>{/each}</select>
				</div>
			</div>
		</div>
		<button class="primary" type="submit" disabled={!premises.length || !conclusion}>{t('build.propose')}</button>
	</form>

	<form class="card stack" onsubmit={addAttack}>
		<h3>{t('build.object')}</h3>
		<fieldset class="row" style="border:none;padding:0">
			<legend class="small muted">{t('build.challenge')}</legend>
			<label class="inline"><input type="radio" bind:group={aKind} value="UNDERCUT" /> {t('build.undercut')}</label>
			<label class="inline"><input type="radio" bind:group={aKind} value="UNDERMINE" /> {t('build.undermine')}</label>
			<label class="inline"><input type="radio" bind:group={aKind} value="REBUT" /> {t('build.rebut')}</label>
		</fieldset>
		<div>
			<label for="target">{t('build.target')}</label>
			<select id="target" bind:value={aTarget} required>
				<option value="" disabled>{t('common.choose')}</option>
				{#if aKind === 'UNDERCUT'}
					{#each inferences as i}<option value={i.id}>⟹ {schemeName(i.label)} ({statusLabel(i.status)})</option>{/each}
				{:else}
					{#each statements as s}<option value={s.id}>[{kindLabel(s.kind)}] {s.label}</option>{/each}
				{/if}
			</select>
		</div>
		<div class="row">
			<input aria-label={t('build.counter')} placeholder={t('build.counter')} bind:value={aSourceText} required style="flex:1" />
			<select aria-label={t('common.type')} bind:value={aSourceKind} style="width:auto">{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}</select>
		</div>
		<div>
			<label for="why">{t('build.why')}</label>
			<textarea id="why" bind:value={aRationale}></textarea>
		</div>
		{#if aKind === 'UNDERCUT' && cqsForTarget.length}
			<div>
				<label for="cq">{t('build.cq')}</label>
				<select id="cq" bind:value={aQuestion}>
					<option value="">{t('common.none')}</option>
					{#each cqsForTarget as q}<option value={q.id}>{q.prompt}</option>{/each}
				</select>
			</div>
		{/if}
		<button class="primary" type="submit" disabled={!aTarget || !aSourceText}>{t('build.proposeObjection')}</button>
	</form>
</div>
