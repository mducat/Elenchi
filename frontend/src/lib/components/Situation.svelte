<script lang="ts">
	// Where things stood before the agents debated: what one that takes no side looked up online, and gave to every
	// side. Folded, since it can be long. Whoever runs the debate can say that a fact is wrong, as the sides can.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { STARTING_KINDS, type Exchange, type StartingFact } from '$lib/types';

	let { debateId, exchange, contestable, larger, onchange }: { debateId: string; exchange?: Exchange; contestable: boolean; larger: boolean; onchange: () => Promise<void> } = $props();

	const facts = $derived(exchange?.situation ?? []);
	const missing = $derived(exchange?.situation_missing ?? []);
	const kinds = $derived(STARTING_KINDS.map((k) => ({ k, facts: facts.filter((f) => f.kind === k) })).filter((x) => x.facts.length));
	const contested = $derived(facts.filter((f) => f.disputes.length).length);

	let contesting = $state('');
	let text = $state('');
	let error = $state('');
	let busy = $state(false);
	async function contest(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			await api.contestStartingFact(debateId, contesting, text);
			contesting = text = '';
			await onchange();
		} catch (err) {
			error = errorMessage(err);
		}
		busy = false;
	}
	const who = (d: StartingFact['disputes'][number]) => (d.side === 'FOR' || d.side === 'AGAINST' ? t(`agents.side.${d.side}`) : d.side ?? d.by ?? t('facts.somebody'));
</script>

{#if exchange?.situation_missing}
<section class="card" aria-labelledby="start-h">
	<div>
		<h2 id="start-h">{t('start.title')}</h2>
		<p class="muted">{facts.length ? t('start.hint') : t('start.none')}{#if larger}{' '}{t('start.larger')}{/if}</p>
		{#if facts.length}<p><a href={`/debates/${debateId}/facts`}>{t('watch.ask')}</a></p>{/if}
	</div>
	{#if facts.length || missing.length}
		<details>
			<summary>{facts.length ? t('start.show', { n: facts.length }) : t('start.missing')}{#if contested}{' '}<span class="muted">({t('start.contested', { n: contested })})</span>{/if}</summary>
			{#each kinds as { k, facts } (k)}
				<h3>{t(`start.${k}`)}</h3>
				<ul>
					{#each facts as f (f.id)}
						<li>
							<p>{f.text}</p>
							{#if f.caveat}<p class="muted">{t('start.caveat')} {f.caveat}</p>{/if}
							<p><a href={f.url} target="_blank" rel="noopener noreferrer nofollow">{f.source}</a></p>
							{#each f.disputes as d (d)}<p><strong>{t('start.contests', { x: who(d) })}</strong> {d.text}</p>{/each}
							{#if contesting === f.id}
								<form onsubmit={contest}>
									<label>{t('start.why')}<textarea bind:value={text} rows="2" minlength="3" maxlength="500" required></textarea></label>
									{#if error}<p class="error" role="alert">{error}</p>{/if}
									<div class="row"><button class="primary" type="submit" disabled={busy}>{t('facts.send')}</button><button type="button" onclick={() => (contesting = '')}>{t('facts.cancel')}</button></div>
								</form>
							{:else if contestable}<button onclick={() => { contesting = f.id; text = error = ''; }}>{t('facts.contest')}</button>{/if}
						</li>
					{/each}
				</ul>
			{/each}
			{#if missing.length}
				<h3>{t('start.missing')}</h3>
				<ul>{#each missing as m (m)}<li><p>{m}</p></li>{/each}</ul>
			{/if}
		</details>
	{/if}
</section>
{/if}

<style>
	section { display: grid; gap: 14px; margin: 0 0 20px; }
	h2, h3, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; }
	h3 { margin: 22px 0 10px; font-size: 1.05rem; letter-spacing: 0; }
	p { max-width: 46rem; overflow-wrap: anywhere; }
	summary { min-height: 44px; display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-weight: 600; cursor: pointer; }
	summary::before { content: '▸'; }
	details[open] > summary::before { content: '▾'; }
	ul { display: grid; gap: 18px; padding: 0; list-style: none; }
	li { display: grid; gap: 4px; justify-items: start; }
	form { display: grid; gap: 10px; width: 100%; max-width: 46rem; }
	label { display: grid; gap: 4px; }
	textarea { min-height: 0; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
</style>
