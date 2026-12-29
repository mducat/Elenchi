<script lang="ts">
	// The camps of a debate: what it goes into, two of them at a time, what sets them all apart, what each granted over time,
	// and the place that nobody holds.
	import { commands, launch, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { campPairs, concessions, joined, silence, stand, type Concession } from '$lib/camps';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { spaced } from '$lib/prose';
	import { colours } from '$lib/theses';
	import type { Exchange, Thesis } from '$lib/types';
	import AgentCommand from './AgentCommand.svelte';
	import DugPoints from './DugPoints.svelte';
	import IssueArguments from './IssueArguments.svelte';

	let { exchange: x, theses, onchange }: { exchange: Exchange; theses: Thesis[]; onchange: () => void } = $props();

	const camps = $derived(joined(x));
	// Those that the moderator proposed, as long as there is room for one.
	const free = $derived(camps.length < 4 ? x.camps.filter((c) => !c.joined) : []);
	const over = $derived(x.turns.length);
	let moment = $state<number | null>(null); // a turn, or now
	const at = $derived(Math.min(moment ?? over, over));
	const pairs = $derived(campPairs(x, at));
	let chosen = $state('');
	const key = (p: { a: string; b: string }) => `${p.a} / ${p.b}`;
	const pair = $derived(pairs.find((p) => key(p) === chosen) ?? pairs.reduce((best, p) => (p.apart.length > best.apart.length ? p : best), pairs[0]));
	const given = $derived(concessions(x, theses));
	const soFar = $derived(given.filter((g) => g.turn <= at || moment === null));
	let opened = $state(''); // the issue whose arguments are shown
	const SHOWN = 8; // of what was given, until the reader asks for the rest
	let whole = $state(false);
	const paint = $derived(colours(theses, camps.map((c) => c.name)));
	const colour = (camp: string) => paint({ model: `(${camp})` });
	const debate = $derived(`/debates/${x.debate_id}`);

	// Where each camp stands on the map, in hundredths of it.
	const PLACES: Record<number, number[][]> = { 2: [[15, 50], [85, 50]], 3: [[15, 20], [85, 20], [50, 82]], 4: [[15, 18], [85, 18], [15, 82], [85, 82]] };
	const places = $derived(PLACES[camps.length] ?? PLACES[4]);
	const drawn = $derived(pairs.map((p) => {
		const [i, j] = [p.a, p.b].map((n) => camps.findIndex((c) => c.name === n));
		const [from, to] = [places[i], places[j]];
		const share = camps.length === 4 && from[0] !== to[0] && from[1] !== to[1] ? 0.33 : 0.5; // two lines cross in the middle
		return { ...p, from, to, x: from[0] + share * (to[0] - from[0]), y: from[1] + share * (to[1] - from[1]) };
	}));

	/** Whether the reader can speak for the camp that they add: they hold one at most. */
	const canHold = $derived(!x.next ? !x.led : !x.led && !x.seats.some((s) => s.by === session.handle));
	const holder = (camp: string) => x.next && x.seats.find((s) => s.side === camp);
	const says = (g: Concession) => t(`camps.gave.${g.kind}`);

	let busy = $state(false);
	let error = $state('');
	let command = $state('');
	let entered = $state('');
	let mine = $state(false); // the reader speaks for it
	let again = $state(false); // it was over: somebody has to run it
	$effect(() => (x.can_join ? watchConnectors() : undefined));
	let name = $state('');
	let text = $state('');
	let own = $state(false);
	async function join(b: { proposed: number } | { camp: { name: string; text: string } }, who: string, defend = false) {
		busy = true;
		error = '';
		try {
			const made = await api.joinExchange(x.debate_id, x.id, { ...b, defend });
			again = !!made.secret;
			if (made.secret) {
				await launch(x, made.secret);
				command = commands[x.id] ?? '';
			}
			entered = who;
			mine = defend;
			name = text = '';
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
		busy = false;
	}
</script>

<div class="camps">
	<DugPoints exchange={x} {colour} />
	<section aria-labelledby="camps-h">
		<h2 id="camps-h">{t('camps.title')}</h2>
		<p class="dim">{t('camps.hint')}</p>
		<div class="map" class:two={camps.length === 2}>
			<svg aria-hidden="true">
				{#each drawn as p (key(p))}
					<line class:on={p === drawn.find((o) => key(o) === key(pair))} x1="{p.from[0]}%" y1="{p.from[1]}%" x2="{p.to[0]}%" y2="{p.to[1]}%" stroke-width={2 + 2 * p.apart.length} />
				{/each}
			</svg>
			{#each camps as c, i (c.number)}
				<div class="camp" style="{colour(c.name)}; left: {places[i][0]}%; top: {places[i][1]}%">
					<strong>{c.name}</strong>
					{#if c.answer}<a href="/statements/{c.answer.id}">{c.text}</a>{/if}
					{#if holder(c.name)}<span>{holder(c.name)!.by === session.handle ? t('seat.yours') : t('seat.heldBy', { x: holder(c.name)!.by ?? t('seat.aPerson') })}</span>{/if}
					{#if c.after_turn > 1}<span>{t('camps.since', { n: c.after_turn })}</span>{/if}
				</div>
			{/each}
			<div class="links" role="group" aria-label={t('camps.two')}>
				{#each drawn as p (key(p))}
					<button style="left: {p.x}%; top: {p.y}%" aria-pressed={key(p) === key(pair)} onclick={() => (chosen = key(p))}>
						<span class="who">{t('camps.pair', { a: p.a, b: p.b })}</span>
						<span>{t('camps.shared', { n: p.same.length })}, {t('camps.apart', { n: p.apart.length })}</span>
					</button>
				{/each}
			</div>
		</div>
	</section>

	{#if pair}
		<section class="card" aria-labelledby="pair-h">
			<h3 id="pair-h">{t('camps.pair', { a: pair.a, b: pair.b })}</h3>
			<h4>{t('camps.both')}</h4>
			{#if pair.same.length}<ul class="same">{#each pair.same as s (s.issue.id)}<li>{s.holds ? '' : t('camps.bothContest')}{spaced(s.issue.text)}</li>{/each}</ul>{:else}<p class="dim">{t('camps.nothingShared')}</p>{/if}
			<h4 class="next">{t('camps.between')}</h4>
			{#if pair.apart.length}<ul class="apart">
				{#each pair.apart as s (s.issue.id)}
					<li>
						<strong>{spaced(s.issue.text)}</strong>
						<div class="sides">
							{#each [pair.a, pair.b] as who (who)}
								<div style={colour(who)}>
									<p><strong class="tag">{who}</strong> {t(who === s.holds ? 'camps.heldBy' : 'camps.contestedBy')}</p>
									<p>{spaced(stand(s.issue, who, at)?.reason ?? '')}</p>
								</div>
							{/each}
						</div>
					</li>
				{/each}
			</ul>{:else}<p class="dim">{t('camps.nothingApart')}</p>{/if}
			<a href="{debate}/graph?threads&camps={encodeURIComponent(key(pair))}">{t('camps.read')}</a>
		</section>
	{/if}

	{#if x.issues.length}
		<section aria-labelledby="table-h">
			<h2 id="table-h">{t('camps.table')}</h2>
			<p class="dim">{t('issue.hint')}</p>
			{#if over > 2}
				<label class="moment">
					<span>{at === over ? t('camps.now', { n: over }) : t('camps.after', { n: at, max: over })}</span>
					<input type="range" min="1" max={over} value={at} aria-valuetext={t('camps.after', { n: at, max: over })} oninput={(e) => { const n = +e.currentTarget.value; moment = n === over ? null : n; }} />
				</label>
			{/if}
			<table>
				<thead><tr><th scope="col">{t('camps.issue')}</th>{#each camps as c (c.number)}<th scope="col" class="name" style={colour(c.name)}><span>{c.name}</span></th>{/each}</tr></thead>
				<tbody>
					{#each x.issues.filter((i) => i.turn <= at) as i (i.id)}
						<tr>
							<th scope="row"><button class="point" aria-expanded={opened === i.id} aria-controls="issue-{i.id}" onclick={() => (opened = opened === i.id ? '' : i.id)}>{i.text}</button></th>
							{#each camps as c (c.number)}
								{@const now = stand(i, c.name, at)}
								<td data-camp={c.name} class:holds={now?.holds} style={colour(c.name)}>
									{#if now}<span class="mark">{t(now.holds ? 'camps.holds' : 'camps.contests')}</span>{#if now.changed}<span class="dim">{t('camps.changed', { n: now.changed })}</span>{/if}{#if now.precised}<details><summary class="dim">{t('camps.precised', { n: now.precised })}</summary>{now.reason}</details>{/if}
									{:else}<span class="dim">{t(silence(x, i))}</span>{/if}
								</td>
							{/each}
						</tr>
						{#if opened === i.id}<tr id="issue-{i.id}" class="opened"><td colspan={camps.length + 1}><IssueArguments exchange={x} issue={i} {theses} {at} {colour} /></td></tr>{/if}
					{/each}
				</tbody>
				<tfoot><tr><th scope="row">{t('camps.given')}</th>{#each camps as c (c.number)}<td data-camp={c.name}><strong>{soFar.filter((g) => g.camp === c.name).length}</strong></td>{/each}</tr></tfoot>
			</table>
		</section>

		<section aria-labelledby="given-h">
			<h2 id="given-h">{t('camps.overTime')}</h2>
			{#if soFar.length}
				<ol>
					{#each whole ? soFar : soFar.slice(0, SHOWN) as g, i (i)}
						<li style={colour(g.camp)}>
							<span class="dim">{t('camps.turn', { n: g.turn })}</span>
							<p><strong class="tag">{g.camp}</strong> {says(g)} {#if g.thesis}<a href="{debate}?tab=arguments&thesis={g.thesis}#step-{g.step}">{g.text}</a>{:else}{g.text}{/if}{#if g.why}<span class="dim why">{g.why}</span>{/if}</p>
						</li>
					{/each}
				</ol>
				{#if !whole && soFar.length > SHOWN}<button class="rest" onclick={() => (whole = true)}>{t('camps.givenRest', { n: soFar.length - SHOWN })}</button>{/if}
			{:else}<p class="dim">{t('camps.noneGiven')}</p>{/if}
		</section>
	{/if}

	{#if free.length || x.can_join || command || entered}
		<section class="card free" aria-labelledby="free-h">
			<h2 id="free-h">{t(free.length ? 'camps.free' : 'camps.more')}</h2>
			{#if error}<p class="error" role="alert">{error}</p>{/if}
			{#if entered}<p role="status">{t(command ? 'camps.enteredAgain' : again ? 'camps.enteredRuns' : 'camps.entered', { x: entered })}{#if mine}{' '}{t('camps.enteredYours')} <a href={debate}>{t('camps.toYourTurn')}</a>{/if}</p>{/if}
			{#if command}<AgentCommand {command} />{/if}
			{#each free as c, i (c.number)}
				<div class="proposed">
					{#if c.why}<p>{c.why}</p>{/if}
					<p id="proposed-{c.number}"><strong>{c.name}</strong> : {c.text}</p>
					{#if x.can_join}<div class="row">
						<button class:primary={!i} disabled={busy} aria-describedby="proposed-{c.number}" onclick={() => join({ proposed: c.number }, c.name)}>{t('camps.letIn')}</button>
						{#if canHold}<button disabled={busy} aria-describedby="proposed-{c.number}" onclick={() => join({ proposed: c.number }, c.name, true)}>{t('camps.defend')}</button>{/if}
					</div>{/if}
				</div>
			{/each}
			{#if x.can_join}
				{#snippet form()}
					<form onsubmit={(e) => { e.preventDefault(); join({ camp: { name, text } }, name, canHold && own); }}>
						<label>{t('camps.name')}<input required minlength="2" maxlength="40" bind:value={name} placeholder={t('camps.nameExample')} /></label>
						<label class="wide">{t('camps.text')}<input required minlength="3" maxlength="500" bind:value={text} /></label>
						{#if canHold}<label class="check wide"><input type="checkbox" bind:checked={own} /> {t('camps.own')}</label>{/if}
						<button type="submit" disabled={busy}>{t('camps.add')}</button>
					</form>
				{/snippet}
				<p class="dim">{t(x.next ? 'camps.cost' : 'camps.costAgain', { n: x.more_turns ?? 0 })}{#if x.next}{' '}{t('camps.early')}{/if}</p>
				{#if free.length}<details><summary>{t('camps.another')}</summary>{@render form()}</details>{:else}{@render form()}{/if}
			{/if}
		</section>
	{/if}
</div>

<style>
	.camps, section { display: grid; gap: 12px; }
	.camps { gap: 30px; }
	h2, h3, h4, p, ul, ol { margin: 0; }
	h2 { font-size: 1.3rem; }
	h3 { font-size: 1.1rem; }
	h4 { font-size: 1rem; }
	.dim { color: var(--ink-3); max-width: 46rem; }
	.map { position: relative; height: 460px; max-width: 900px; }
	.map.two { height: 200px; }
	svg { position: absolute; inset: 0; width: 100%; height: 100%; }
	line { stroke: var(--rule); }
	line.on { stroke: var(--ink); }
	.camp { position: absolute; display: grid; gap: 4px; width: 29%; padding: 12px 14px; border-radius: 12px; background: var(--camp); color: var(--claim-ink); transform: translate(-50%, -50%); line-height: 1.35; overflow-wrap: anywhere; }
	.camp strong { font-size: 1.1rem; }
	.camp a { color: inherit; }
	.camp span { font-size: .9rem; }
	.links button { position: absolute; display: grid; padding: 6px 14px; border-radius: 12px; background: var(--surface); transform: translate(-50%, -50%); font-size: .95rem; white-space: nowrap; }
	button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
	.links .who { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
	.same { display: grid; gap: 8px; max-width: 46rem; padding-left: 1.2rem; }
	.next { margin-top: 12px; }
	.apart { padding: 0; list-style: none; }
	.apart li { display: grid; gap: 10px; padding: 18px 0; border-top: 1px solid var(--rule); }
	.sides { display: grid; grid-template-columns: 1fr 1fr; gap: 14px 32px; }
	.sides div { display: grid; gap: 6px; align-content: start; min-width: 0; overflow-wrap: anywhere; }
	.moment { display: grid; gap: 4px; max-width: 26rem; }
	input[type='range'] { width: 100%; min-height: 32px; padding: 0; accent-color: var(--ink); }
	table { width: 100%; border-collapse: collapse; }
	th, td { padding: 10px 12px; border-bottom: 1px solid var(--rule); text-align: left; vertical-align: top; font-weight: 400; }
	thead th, tfoot th { font-weight: 650; }
	tbody th { min-width: 12rem; }
	.point { display: block; width: 100%; min-height: 32px; padding: 0 0 0 1.2rem; border: none; background: none; font: inherit; text-align: left; text-indent: -1.2rem; }
	.point::before { content: '▸'; display: inline-block; width: 1.2rem; text-indent: 0; color: var(--ink-3); }
	.point[aria-expanded='true'] { font-weight: 600; }
	.point[aria-expanded='true']::before { content: '▾'; }
	.point:hover { text-decoration: underline; text-underline-offset: 3px; }
	.name span, .tag { display: inline-block; max-width: 100%; padding: 2px 10px; border-radius: 12px; line-height: 1.35; background: var(--camp); color: var(--claim-ink); }
	.mark { display: inline-block; padding: 2px 10px; border: 1px solid var(--ink-3); border-radius: 8px; }
	.holds .mark { border-color: transparent; background: var(--camp); color: var(--claim-ink); font-weight: 600; }
	td .dim { display: block; font-size: .9rem; }
	ol { display: grid; gap: 16px; padding: 0; list-style: none; }
	ol li { display: grid; grid-template-columns: 5rem 1fr; gap: 10px; }
	ol p { max-width: 46rem; overflow-wrap: anywhere; }
	.why { display: block; margin-top: 2px; }
	.free { justify-items: start; }
	.proposed { display: grid; gap: 10px; justify-items: start; }
	.proposed + .proposed { padding-top: 14px; border-top: 1px solid var(--rule); width: 100%; }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; width: 100%; }
	form label { display: grid; gap: 4px; }
	form .wide { flex: 1 1 24rem; }
	form .check { display: flex; flex-basis: 100%; gap: 10px; align-items: center; min-height: 44px; }
	form .check input { flex: none; width: auto; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	details { width: 100%; }
	details form { margin-top: 14px; }
	summary { cursor: pointer; font-weight: 600; }
	td summary { font-weight: 400; }
	.rest { justify-self: start; min-height: 44px; padding: 0 18px; }
	.free button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	@media (max-width: 760px) {
		.map, .map.two { display: grid; gap: 10px; height: auto; }
		svg { display: none; }
		.camp, .links button { position: static; width: auto; transform: none; }
		.links { display: grid; gap: 8px; }
		.links button { white-space: normal; text-align: left; }
		.links .who { position: static; width: auto; height: auto; clip-path: none; font-weight: 600; }
		.sides { grid-template-columns: 1fr; }
		thead { display: none; }
		table, tbody, tfoot, tr, tbody th, tfoot th { display: block; }
		tr { padding: 12px 0; border-bottom: 1px solid var(--rule); }
		tbody th, tfoot th { padding: 0 0 6px; border: 0; font-weight: 600; }
		td { display: flex; flex-wrap: wrap; gap: 4px 10px; align-items: center; padding: 4px 0; border: 0; }
		.opened td { display: block; }
		td[data-camp]::before { content: attr(data-camp); flex: 0 0 9.5rem; }
		ol li { grid-template-columns: 1fr; gap: 2px; }
	}
</style>
