<script lang="ts">
	// The turn of a person who holds a side in a debate between agents: what is said against them, what the
	// moderator asks of them, and what they answer. Nobody else speaks until they publish it, or pass.
	import { api, errorMessage, HttpError } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { ClaimRef, Exchange, ObjectionType, PersonTurn, TurnMessage } from '$lib/types';
	import { OBJECTION_TYPES } from '$lib/reviews';
	import { onMount } from 'svelte';
	import ObjectionTag from './ObjectionTag.svelte';

	/** `side`: the one that the reader holds; none while they have yet to choose a camp. */
	let { exchange: x, side, onchange }: { exchange: Exchange; side?: string; onchange: () => Promise<void> } = $props();

	const MOST = 5; // texts in a turn
	const GRANTS = 6; // claims of the others admitted in a turn
	const FIRST = 4; // theses of the others shown, until the reader asks for the rest
	const next = $derived(x.next!);
	let turn = $state<PersonTurn | null>(null);
	let error = $state('');
	let busy = $state(false);
	let whole = $state(false);

	interface Draft {
		replies: Record<string, { text: string; partly: boolean; granted: string }>; // by objection
		wordings: Record<string, string>; // by thesis of this side: two objections to one word it again together
		objections: Record<string, string>; // by thesis of the others
		admitted: Record<string, boolean>;
		theses: { text: string; about: string }[];
		meanings: { concept: string; text: string }[];
		stances: Record<string, { holds: '' | 'yes' | 'no'; reason: string }>; // by point at stake
		types: Record<string, ObjectionType | ''>; // what an objection or a reply does, by the key of its message
		points: Record<string, string>; // the point at stake that a text bears on, by the key of its message
		facts: Record<string, { accepts: '' | 'yes' | 'no'; text: string }>; // by check
		note: string;
	}
	const empty = (): Draft => ({ replies: {}, wordings: {}, objections: {}, admitted: {}, theses: [], meanings: [], stances: {}, types: {}, points: {}, facts: {}, note: '' });
	let draft = $state<Draft>(empty());
	const kept = $derived(`elenchi.turn.${x.id}.${next.number}`);

	async function read() {
		error = '';
		try {
			const got = await api.personTurn(x.debate_id, x.id);
			let from = empty();
			try {
				from = { ...from, ...JSON.parse(localStorage.getItem(kept) ?? '{}') };
			} catch {
				/* storage unavailable */
			}
			for (const o of got.objections) {
				from.replies[o.id] ??= { text: '', partly: false, granted: '' };
				from.wordings[o.thesis.id] ??= o.thesis.text;
			}
			for (const c of got.checks) from.facts[c.id] ??= { accepts: '', text: '' };
			for (const i of x.issues) from.stances[i.id] ??= { holds: '', reason: '' };
			if (next.phase === 'DEFINE' ? !from.meanings.length : !got.mine.length && !from.theses.length) add(from);
			whole = got.others.slice(FIRST).some((o) => o.claim.id in from.objections || from.admitted[o.claim.id]);
			draft = from;
			turn = got;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	onMount(() => void (side && read()));
	function add(to: Draft) {
		if (next.phase === 'DEFINE') to.meanings.push({ concept: '', text: '' });
		else to.theses.push({ text: '', about: '' });
	}
	$effect(() => {
		if (!turn) return;
		const now = JSON.stringify(draft);
		try {
			localStorage.setItem(kept, now);
		} catch {
			/* storage unavailable */
		}
	});

	const updating = $derived(!!x.updates_after);
	/** The exchange ends: nobody could answer something new. */
	const lastWord = $derived(next.closing && !!turn?.mine.length);
	const said = $derived.by(() => {
		if (!turn || updating) return [];
		const out: { key: string; m: TurnMessage }[] = [];
		const say = (key: string, text: string, m: Omit<TurnMessage, 'text'>) => text.trim() && out.push({ key, m: { ...m, text: text.trim(), issues: x.issues.some((i) => i.id === draft.points[key]) ? [draft.points[key]] : undefined, objection_type: m.kind === 'OBJECTION' || m.kind === 'REPLY' ? draft.types[key] || undefined : undefined } });
		for (const o of turn.objections) {
			const r = draft.replies[o.id];
			const thesis = draft.wordings[o.thesis.id].trim();
			say(o.id, r.text, { kind: 'REPLY', target: o.id, step: o.concept ? undefined : r.partly ? { granted: r.granted.trim() || undefined, thesis: thesis && thesis !== o.thesis.text ? thesis : undefined } : {} });
		}
		for (const o of turn.others) if (!draft.admitted[o.claim.id]) say(o.claim.id, draft.objections[o.claim.id] ?? '', { kind: 'OBJECTION', target: o.claim.id });
		draft.theses.forEach((n, i) => {
			const about = turn!.mine.find((c) => c.id === n.about);
			say(`thesis-${i}`, n.text, { kind: about || turn!.side !== 'AGAINST' ? 'REASON' : 'OBJECTION', target: about?.id ?? turn!.answer?.id });
		});
		draft.meanings.forEach((n, i) => say(`meaning-${i}`, n.text, { kind: 'MEANING', concept: n.concept.trim() }));
		return out;
	});
	const granted = $derived(turn?.others.filter((o) => draft.admitted[o.claim.id]).map((o) => o.claim.id) ?? []);
	const stances = $derived(x.issues.flatMap((i) => {
		const s = draft.stances[i.id];
		return s?.holds && side ? [{ issue: i.id, holds: s.holds === 'yes', reason: s.reason.trim() || undefined }] : [];
	}));
	const facts = $derived(turn?.checks.flatMap((c) => {
		const f = draft.facts[c.id];
		return f.accepts && f.text.trim() ? [{ check: c.id, accepts: f.accepts === 'yes', text: f.text.trim() }] : [];
	}) ?? []);
	const something = $derived(said.length + granted.length + stances.length + facts.length > 0 || (updating && !!draft.note.trim()));
	let refused = $state(''); // the message that the server did not take

	async function act(work: () => Promise<unknown>) {
		error = refused = '';
		busy = true;
		try {
			await work();
			await onchange();
		} catch (e) {
			error = errorMessage(e);
			if (e instanceof HttpError && e.body?.item !== undefined) refused = said[e.body.item]?.key ?? '';
		}
		busy = false;
	}
	const publish = (leave: boolean) => act(async () => {
		await api.endPersonTurn(x.debate_id, x.id, { number: next.number, messages: said.map((s) => s.m), granted, stances, facts, note: draft.note.trim() || undefined, leave });
		try {
			localStorage.removeItem(kept);
		} catch {
			/* storage unavailable */
		}
		turn = null;
	});
	const giveBack = () => act(() => api.leaveSeat(x.debate_id, x.id));
	const by = (who: string) => (who === 'FOR' || who === 'AGAINST' ? t(`seat.${who}`) : who);
	const stood = (issue: Exchange['issues'][number]) => issue.stances.findLast((s) => s.camp === side);
</script>

{#snippet claim(c: ClaimRef)}<a href="/statements/{c.id}">{spaced(c.text)}</a>{/snippet}
{#snippet bears(key: string)}
	{#if x.issues.length && next.phase === 'ARGUE'}
		<label>{t('issue.bears')}
			<select bind:value={() => draft.points[key] ?? '', (v) => (draft.points[key] = v)}><option value="">{t('issue.bearsNone')}</option>{#each x.issues as i (i.id)}<option value={i.id}>{i.text}</option>{/each}</select>
		</label>
	{/if}
{/snippet}
{#snippet does(key: string)}
	<label>{t('otype.ask')}
		<select bind:value={() => draft.types[key] ?? '', (v) => (draft.types[key] = v)}><option value="">{t('otype.unsaid')}</option>{#each OBJECTION_TYPES as x}<option value={x}>{t(`otype.${x}`)} : {t(`otype.means.${x}`)}</option>{/each}</select>
	</label>
{/snippet}
{#snippet no(key: string)}{#if refused === key}<p class="error" role="alert">{t('turn.refused', { x: error })}</p>{/if}{/snippet}

<section class="card" aria-labelledby="turn-h">
	<header>
		<h2 id="turn-h">{t(side ? 'seat.yourTurn' : 'turn.choose')}</h2>
		<p class="muted">{t(side ? 'turn.wait' : 'turn.chooseHint')}</p>
	</header>
	{#if !side}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<ul class="list">
			{#each x.camps.filter((c) => c.joined) as c (c.number)}
				{@const held = x.seats.some((s) => s.side === c.name)}
				<li>
					<p id="camp-{c.number}"><strong>{c.name}</strong>{' : '}{spaced(c.text)}</p>
					<button class="primary" disabled={busy || held} aria-describedby="camp-{c.number}" onclick={() => act(() => api.takeSeat(x.debate_id, x.id, c.name))}>{t(held ? 'turn.taken' : 'turn.take')}</button>
				</li>
			{/each}
		</ul>
		<div class="row"><button disabled={busy} onclick={giveBack}>{t('turn.allAgents')}</button></div>
	{:else if turn}
		<form onsubmit={(e) => { e.preventDefault(); publish(false); }}>
			{#if turn.answer}<p>{t(turn.side === 'AGAINST' ? 'turn.youAttack' : 'turn.youDefend')}{#if turn.side !== 'FOR' && turn.side !== 'AGAINST'}{' '}{turn.side}{' : '}{/if} <strong>{@render claim(turn.answer)}</strong></p>{/if}
			{#if next.phase === 'DEFINE'}<p>{t('turn.define')}</p>{:else if updating}<p>{t('turn.updating')}</p>{:else if lastWord}<p>{t('turn.lastWord')}</p>{/if}

			{#if turn.asks.length}
				<div class="asked">
					<h3 id="asked-h">{t('turn.asked')}</h3>
					<ul aria-labelledby="asked-h">{#each turn.asks as a, i (i)}<li>{a.text}{#if a.claim}<br /><span class="muted">{t('turn.about')} {@render claim(a.claim)}</span>{/if}</li>{/each}</ul>
				</div>
			{/if}

			{#if turn.objections.length && !updating}
				<div>
					<h3 id="against-h">{t('turn.against', { n: turn.objections.length })}</h3>
					<ul class="list" aria-labelledby="against-h">
						{#each turn.objections as o (o.id)}
							{@const r = draft.replies[o.id]}
							<li>
								<p class="muted">{o.concept ? t('turn.toYourWord', { x: o.concept }) : t('turn.toYour')} {@render claim(o.thesis)}</p>
								<p id="objection-{o.id}" class="claim"><strong>{by(o.by)}</strong>{#if o.objection_type}{' '}<ObjectionTag type={o.objection_type} />{/if}{' : '}{@render claim(o.claim)}</p>
								<label>{t('turn.reply')}<textarea rows="2" minlength="3" maxlength="500" aria-describedby="objection-{o.id}" required={r.partly} bind:value={r.text}></textarea></label>
								{#if r.text.trim()}{@render does(o.id)}{/if}
								{#if !o.concept}<label class="check"><input type="checkbox" bind:checked={r.partly} /> {t('turn.partly')}</label>{/if}
								{#if r.partly}
									<label>{t('turn.granted')}<textarea rows="2" minlength="3" maxlength="500" bind:value={r.granted}></textarea></label>
									<label>{t('turn.now')}<textarea rows="2" minlength="3" maxlength="500" bind:value={draft.wordings[o.thesis.id]}></textarea></label>
								{/if}
								{@render no(o.id)}
							</li>
						{/each}
					</ul>
				</div>
			{/if}

			{#if turn.checks.length}
				<div>
					<h3 id="checks-h">{t('turn.checks')}</h3>
					<ul class="list" aria-labelledby="checks-h">
						{#each turn.checks as c (c.id)}
							{@const f = draft.facts[c.id]}
							<li>
								<p class="muted">{t('turn.toYour')} {@render claim(c.claim)}</p>
								<p id="check-{c.id}" class="claim">{c.finding}{#if c.url}{' '}<a class="page" href={c.url} target="_blank" rel="noopener noreferrer nofollow">{c.source || new URL(c.url).hostname}</a>{/if}</p>
								<label>{t('turn.checkIs')}
									<select aria-describedby="check-{c.id}" bind:value={f.accepts}>
										<option value="">{t('turn.silent')}</option><option value="yes">{t('turn.checkRight')}</option><option value="no">{t('turn.checkWrong')}</option>
									</select>
								</label>
								{#if f.accepts}<label>{t(f.accepts === 'yes' ? 'turn.checkLeft' : 'turn.checkMisread')}<textarea rows="2" minlength="3" maxlength="500" required bind:value={f.text}></textarea></label>{/if}
							</li>
						{/each}
					</ul>
				</div>
			{/if}

			{#if turn.others.length}
				<div>
					<h3 id="others-h">{t(next.phase === 'DEFINE' ? 'turn.theirWords' : 'turn.others')}</h3>
					<ul class="list" aria-labelledby="others-h">
						{#each whole ? turn.others : turn.others.slice(0, FIRST) as o (o.claim.id)}
							{@const id = o.claim.id}
							<li>
								<p id="other-{id}" class="claim"><strong>{by(o.by)}</strong>{' : '}{#if o.concept}<em>{o.concept}</em>{' : '}{/if}{@render claim(o.claim)}</p>
								{#if o.reply}<p class="muted">{t('turn.answered')} {@render claim(o.reply)}</p>{/if}
								<div class="row">
									{#if !o.worn && !lastWord && !updating}<button type="button" aria-describedby="other-{id}" aria-expanded={id in draft.objections} onclick={() => { if (id in draft.objections) delete draft.objections[id]; else { draft.objections[id] = ''; delete draft.admitted[id]; } }}>{t('turn.object')}</button>{/if}
									<button type="button" aria-describedby="other-{id}" aria-pressed={!!draft.admitted[id]} disabled={!draft.admitted[id] && granted.length >= GRANTS} onclick={() => { if (draft.admitted[id]) delete draft.admitted[id]; else { draft.admitted[id] = true; delete draft.objections[id]; } }}>{t('turn.admit')}</button>
								</div>
								{#if id in draft.objections}<label>{t('turn.objection')}<textarea rows="2" minlength="3" maxlength="500" required bind:value={draft.objections[id]}></textarea></label>{@render does(id)}{@render bears(id)}{/if}
								{@render no(id)}
							</li>
						{/each}
					</ul>
					{#if granted.length >= GRANTS}<p class="muted">{t('turn.grants', { n: GRANTS })}</p>{/if}
					{#if !whole && turn.others.length > FIRST}<button type="button" onclick={() => (whole = true)}>{t('turn.rest', { n: turn.others.length - FIRST })}</button>{/if}
				</div>
			{/if}

			{#if next.phase === 'DEFINE'}
				<div>
					<h3>{t('turn.meanings')}</h3>
					<ul class="list">
						{#each draft.meanings as n, i (i)}
							<li>
								<label>{t('turn.word')}<input minlength="2" maxlength="60" required={!!n.text.trim()} bind:value={n.concept} /></label>
								<label>{t('turn.meaning')}<textarea rows="2" minlength="3" maxlength="500" required={!!n.concept.trim()} bind:value={n.text}></textarea></label>
								{@render no(`meaning-${i}`)}
							</li>
						{/each}
					</ul>
					{#if draft.meanings.length < MOST}<button type="button" onclick={() => add(draft)}>{t('turn.addMeaning')}</button>{/if}
				</div>
			{:else if !updating && !lastWord}
				<div>
					<h3>{t('turn.yours')}</h3>
					<p class="muted">{t('turn.yoursHint')}</p>
					<ul class="list">
						{#each draft.theses as n, i (i)}
							<li>
								{#if turn.mine.length}
									<label>{t('turn.for')}
										<select bind:value={n.about}>
											<option value="">{t(turn.side === 'AGAINST' ? 'turn.contraAnswer' : 'turn.forAnswer')}</option>
											{#each turn.mine as c (c.id)}<option value={c.id}>{t('turn.support', { x: c.text })}</option>{/each}
										</select>
									</label>
								{/if}
								<label>{t('turn.thesis')}<textarea rows="2" minlength="3" maxlength="500" bind:value={n.text}></textarea></label>
								{@render bears(`thesis-${i}`)}
								{@render no(`thesis-${i}`)}
							</li>
						{/each}
					</ul>
					{#if draft.theses.length < MOST}<button type="button" onclick={() => add(draft)}>{t('turn.addThesis')}</button>{/if}
				</div>
			{/if}

			{#if x.issues.length && next.phase === 'ARGUE' && !updating}
				<details>
					<summary>{t('turn.stances')}</summary>
					<ul class="list">
						{#each x.issues as i (i.id)}
							{@const was = stood(i)}
							{@const s = draft.stances[i.id]}
							<li>
								<label>{spaced(i.text)}
									<select bind:value={s.holds}>
										<option value="">{t(!was ? 'turn.silent' : was.holds ? 'turn.stillHolds' : 'turn.stillContests')}</option>
										<option value="yes">{t('turn.holds')}</option><option value="no">{t('turn.contests')}</option>
									</select>
								</label>
								{#if s.holds}<label>{t('turn.why')}<input maxlength="500" bind:value={s.reason} /></label>{/if}
							</li>
						{/each}
					</ul>
				</details>
			{/if}
			{#if updating}<label>{t('turn.note')}<textarea rows="4" maxlength="2000" bind:value={draft.note}></textarea></label>{/if}

			{#if error && !refused}<p class="error" role="alert">{error}</p>{/if}
			<footer>
				<p class="muted" role="status">{#if said.length > MOST}{t('turn.tooMany', { n: said.length, max: MOST })}{:else if !updating}{t('turn.count', { n: said.length, max: MOST })}{/if} {t('turn.kept')}</p>
				<div class="row">
					<button class="primary" type="submit" disabled={busy || said.length > MOST}>{t(something ? 'turn.publish' : 'turn.pass')}</button>
					{#if something}<button type="button" disabled={busy || said.length > MOST} onclick={(e) => e.currentTarget.form?.reportValidity() && publish(true)}>{t('turn.publishLeave')}</button>
					{:else}<button type="button" disabled={busy} onclick={giveBack}>{t('turn.leave')}</button>{/if}
				</div>
			</footer>
		</form>
	{:else if error}
		<p class="error" role="alert">{error}</p>
		<div class="row"><button onclick={read}>{t('turn.again')}</button><button disabled={busy} onclick={giveBack}>{t('turn.leave')}</button></div>
	{/if}
</section>

<style>
	section { margin: 0 0 20px; box-shadow: inset 0 0 0 2px var(--ink); overflow-wrap: anywhere; }
	section, form { display: grid; gap: 22px; }
	form > div { display: grid; gap: 12px; justify-items: start; }
	h2, h3, p, ul { margin: 0; }
	h2 { font-size: 1.45rem; }
	h3 { font-size: 1.1rem; }
	header { display: grid; gap: 4px; }
	p, label, .list { max-width: 50rem; }
	.asked { padding: 16px 20px; border-radius: 10px; background: color-mix(in srgb, var(--accent) 10%, var(--surface)); }
	.asked ul { display: grid; gap: 8px; padding-left: 1.2rem; }
	.list { display: grid; width: 100%; padding: 0; list-style: none; }
	.list li { display: grid; gap: 10px; justify-items: start; padding: 16px 0; border-top: 1px solid var(--rule); }
	.claim { font-size: 1.06rem; }
	.claim a, .muted a { color: inherit; text-decoration: none; }
	.claim .page { text-decoration: underline; }
	.claim a:hover, .muted a:hover { text-decoration: underline; }
	label { display: grid; gap: 4px; width: 100%; }
	.check { display: flex; gap: 10px; align-items: center; min-height: 32px; }
	.check input { flex: none; width: auto; }
	textarea { min-height: 4.4rem; }
	select, input:not([type='checkbox']) { min-height: 44px; max-width: 100%; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	li button { font-weight: 500; }
	button[aria-pressed='true'], button[aria-expanded='true'] { background: var(--ink); color: var(--paper); }
	summary { cursor: pointer; font-weight: 600; }
	details .list { margin-top: 12px; }
	footer { display: grid; gap: 12px; padding-top: 18px; border-top: 1px solid var(--rule); }
</style>
