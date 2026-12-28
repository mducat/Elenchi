<script lang="ts">
	// One fact found online: what became of its page, who uses it, what would change if it were wrong, and what somebody
	// makes of it. Nothing here changes the debate.
	import { api, errorMessage } from '$lib/api';
	import { day, i18n, t, quoted } from '$lib/i18n.svelte';
	import type { AnswerSupport, DebateSupport, PageReading, PageWatch, PageWatches, Statement } from '$lib/types';
	import { figure, isWrong } from '$lib/watches';

	let { debateId, fact, editable, reopen, claims, now, onchange }: {
		debateId: string;
		fact: PageWatch;
		/** Whether the reader looks after the debate. */
		editable: boolean;
		/** The debate is concluded and the reader can open it again. */
		reopen: boolean;
		claims: Statement[];
		/** The answers as the debate stands. */
		now: DebateSupport | null;
		onchange: (w: PageWatches) => void;
	} = $props();

	const last = $derived(fact.change ?? fact.readings[0]);
	const name = $derived(`fact-${fact.id}`);
	const who = (x?: string) => x ?? t('watch.somebody');
	const host = (url: string) => new URL(url).hostname.replace(/^www\./, '');

	// What the server found, or could not.
	const said = $derived.by(() => {
		if (!last || last.by_person) return '';
		if (last.trouble) return t(`watch.say.${last.trouble}`);
		if (last.outcome === 'MISSING') return t('watch.say.MISSING', { x: last.missing.map((f) => figure(f, i18n.locale)).join(', ') });
		return last.outcome === 'RETRACTED' ? t('watch.say.RETRACTED') : '';
	});

	let error = $state('');
	let busy = $state(false);
	async function send(what: () => Promise<PageWatches>) {
		error = '';
		busy = true;
		try {
			onchange(await what());
			return true;
		} catch (e) {
			error = errorMessage(e);
			return false;
		} finally {
			busy = false;
		}
	}

	// ---- What would fall without it. The server works it out; asked when the fact is wrong, or on demand.
	let supposing = $state(false);
	let without = $state<DebateSupport | null>(null);
	const uses = $derived(fact.claims.map((c) => c.id).join());
	const suppose = $derived(supposing || isWrong(fact.change));
	$effect(() => {
		void now;
		without = null;
		if (!suppose || !uses) return;
		const mine = uses;
		api.support(debateId, mine.split(',').slice(0, 50)).then((s) => { if (mine === uses) without = s; }, (e) => (error = errorMessage(e)));
	});
	/** The arguments for an answer whose premises all hold. */
	const reasons = (a: AnswerSupport) => {
		const holds = new Set(a.claims.filter((c) => c.status === 'ACCEPTED').map((c) => c.id));
		const links = a.links.filter((l) => l.kind === 'REASON' && l.to === a.statement_id);
		const weak = new Set(links.filter((l) => !holds.has(l.from)).map((l) => l.id));
		return new Set(links.map((l) => l.id).filter((x) => !weak.has(x))).size;
	};
	const effects = $derived(without?.answers.flatMap((a) => {
		const was = now?.answers.find((x) => x.statement_id === a.statement_id);
		if (!was) return [];
		const text = a.claims[0].text;
		if (was.standing !== a.standing) return [{ id: a.statement_id, text, bad: a.standing === 'REJECTED', word: t(a.standing === 'REJECTED' ? 'watch.falls' : a.standing === 'UNDECIDED' ? 'watch.unsure' : 'watch.rises') }];
		if (reasons(a) >= reasons(was)) return [];
		if (a.standing === 'ACCEPTED') return [{ id: a.statement_id, text, bad: false, word: t(reasons(a) ? 'watch.weaker' : 'watch.bare') }];
		return reasons(a) ? [] : [{ id: a.statement_id, text, bad: true, word: t('watch.lastReason') }];
	}));

	// ---- What the person does.
	let note = $state('');
	async function rule(holds: boolean) {
		if (await send(() => api.ruleOnFact(debateId, fact.id, holds, note))) note = '';
	}
	const OUTCOMES = ['UPDATED', 'CONTRADICTED', 'RETRACTED', 'SAME'] as const;
	let checking = $state(false);
	let outcome = $state<PageReading['outcome']>('UPDATED');
	let finding = $state('');
	let url = $state('');
	async function record(e: SubmitEvent) {
		e.preventDefault();
		if (await send(() => api.addPageReading(debateId, fact.id, { outcome, finding, url }))) [checking, finding, url] = [false, '', ''];
	}
	let added = $state('');
	const addable = $derived(claims.filter((c) => !fact.claims.some((u) => u.id === c.id)));
	async function add() {
		if (added && (await send(() => api.setFactUse(debateId, fact.id, added, true)))) added = '';
	}
</script>

<div class="fact">
	{#if fact.found}<p><strong>{t('watch.found')}</strong> {fact.found}</p>{/if}
	{#if said}<p>{said}</p>{/if}
	{#if last?.by_person}
		<p><strong>{t('watch.person', { x: who(last.by), date: day(last.read_at) })}</strong> {last.finding ?? ''} {#if last.url !== fact.url}<a href={last.url} target="_blank" rel="noopener noreferrer nofollow">{t('watch.newPage')} ({host(last.url)})</a>{/if}</p>
	{/if}
	{#if last?.passage}<p class="soft">{t('watch.passage')} {quoted(last.passage)}</p>{/if}
	{#if fact.due}<p>{t(fact.due.past ? 'watch.duePast' : 'watch.due', { date: day(fact.due.on) })}{#if fact.due.why !== fact.text}{' '}<span class="soft">{quoted(fact.due.why)}</span>{/if}</p>{/if}
	<p><a href={fact.url} target="_blank" rel="noopener noreferrer nofollow">{t('watch.open')}</a> <span class="soft">{fact.source ?? host(fact.url)}</span></p>

	<div class="path">
		<section>
			<h4>{fact.claims.length ? t('watch.uses', { n: fact.claims.length }) : t('watch.unused')}</h4>
			<ul>
				{#each fact.claims as c (c.id)}
					<li>
						<a href={`/debates/${debateId}?tab=arguments&point=${c.id}`}>{c.text}</a>
						<span class="soft">{t(`watch.why.${c.why}`)}{#if editable}{' '}<button class="link" disabled={busy} aria-label={t('watch.removeWhat', { x: c.text })} onclick={() => send(() => api.setFactUse(debateId, fact.id, c.id, false))}>{t('watch.remove')}</button>{/if}</span>
					</li>
				{/each}
			</ul>
			{#if editable && addable.length}
				<label class="add">{t('watch.add')}
					<select bind:value={added} onchange={add} disabled={busy}>
						<option value="">{t('watch.choose')}</option>
						{#each addable as c (c.id)}<option value={c.id}>{c.text}</option>{/each}
					</select>
				</label>
			{/if}
		</section>
		{#if fact.claims.length && now?.answers.length}
			<section aria-live="polite">
				{#if effects}
					<h4>{t('watch.effect')}</h4>
					{#if effects.length}
						<ul>{#each effects as e (e.id)}<li class:bad={e.bad}><span>{e.text}</span><strong>{e.word}</strong></li>{/each}</ul>
					{:else}<p>{t('watch.noEffect')}</p>{/if}
				{:else if !suppose}<button onclick={() => (supposing = true)}>{t('watch.try')}</button>{/if}
			</section>
		{/if}
		{#if fact.sentences.length}
			<section>
				<h4>{t('watch.sentences')}</h4>
				<p class="soft">{t('watch.sentencesHint')}</p>
				<ul>{#each fact.sentences as s, i (i)}<li>{quoted(s)}</li>{/each}</ul>
			</section>
		{/if}
	</div>

	{#each fact.rulings as r (r.id)}<p class="ruled"><strong>{t(`watch.ruled.${r.holds}`, { x: who(r.by), date: day(r.at) })}</strong> {r.note ?? ''}</p>{/each}
	{#if editable && fact.to_review}
		<section class="decide" aria-labelledby={`${name}-d`}>
			<h4 id={`${name}-d`}>{t('watch.decide')}</h4>
			<p class="soft">{t('watch.decideHint')}</p>
			<label>{t('watch.note')}<input bind:value={note} maxlength="500" /></label>
			<div class="row">
				<button disabled={busy} onclick={() => rule(true)}>{t('watch.holds')}</button>
				<button disabled={busy} onclick={() => rule(false)}>{t('watch.fallsRuling')}</button>
				{#if reopen}<a class="btn" href={`/debates/${debateId}/synthesis?reopen`}>{t('watch.reopen')}</a>{/if}
			</div>
		</section>
	{/if}
	{#if editable && checking}
		<form onsubmit={record}>
			<fieldset>
				<legend>{t('watch.outcome')}</legend>
				{#each OUTCOMES as o (o)}<label class="radio"><input type="radio" name={name} value={o} bind:group={outcome} />{t(`watch.outcome.${o}`)}</label>{/each}
			</fieldset>
			<label>{t('watch.finding')}<textarea bind:value={finding} rows="2" minlength="3" maxlength="500" required></textarea></label>
			<label>{t('watch.address')}<input type="url" bind:value={url} maxlength="2000" required placeholder="https://" /></label>
			<div class="row"><button class="primary" type="submit" disabled={busy}>{t('watch.save')}</button><button type="button" onclick={() => (checking = false)}>{t('watch.cancel')}</button></div>
		</form>
	{:else if editable}<div><button onclick={() => (checking = true)}>{t('watch.mine')}</button></div>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
	.fact { display: grid; gap: 10px; }
	p, ul, h4 { margin: 0; }
	p { max-width: 50rem; overflow-wrap: anywhere; }
	h4 { font-size: 1.05rem; letter-spacing: 0; }
	.soft { color: var(--ink-3); }
	.path { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr)); gap: 20px 28px; margin: 8px 0; }
	section { display: grid; gap: 10px; align-content: start; justify-items: start; min-width: 0; }
	ul { display: grid; gap: 10px; width: 100%; padding: 0; list-style: none; }
	li { display: grid; gap: 4px; padding-left: 12px; border-left: 3px solid var(--field); overflow-wrap: anywhere; }
	li.bad { border-color: var(--attack); }
	li.bad strong { color: var(--attack); }
	.decide { padding: 16px 18px; border-radius: 12px; background: var(--paper); }
	form { display: grid; gap: 12px; max-width: 46rem; }
	fieldset { display: grid; margin: 0; padding: 0; border: 0; }
	legend { padding: 0; font-weight: 600; }
	label { display: grid; gap: 4px; width: 100%; }
	.radio { display: flex; align-items: center; gap: 10px; min-height: 44px; }
	.radio input { width: 20px; height: 20px; margin: 0; }
	select, input:not([type='radio']) { width: 100%; min-height: 44px; }
	textarea { min-height: 0; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	button:not(.link), .btn { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.btn { display: inline-flex; align-items: center; }
	.link { min-height: 28px; padding: 0 4px; border: none; background: none; font-size: 1rem; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
</style>
