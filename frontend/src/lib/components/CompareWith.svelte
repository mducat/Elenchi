<script lang="ts">
	// Leads from a debate between agents to the same question debated another time.
	import { goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { day, t } from '$lib/i18n.svelte';
	import type { ComparableDebate } from '$lib/types';

	let { debateId }: { debateId: string } = $props();
	let all = $state<ComparableDebate[]>([]);
	let other = $state('');
	$effect(() => {
		const of = debateId;
		api.comparable(of).then((found) => { if (of === debateId) all = found; }, () => {}); // the page does without it
	});
	const near = $derived(all.filter((d) => d.close || d.compared).slice(0, 5));
	const rest = $derived(all.filter((d) => !near.includes(d)));
	const at = (id: string) => `/debates/${debateId}/compare/${id}`;
</script>

{#if all.length}
	<section class="card" aria-labelledby="compare-h">
		<div>
			<h2 id="compare-h">{t('beside.title')}</h2>
			<p class="muted">{t('beside.hint')}</p>
		</div>
		{#if near.length}
			<ul>
				{#each near as d (d.id)}
					<li><a href={at(d.id)}>{d.question}</a> <span class="muted">{t('beside.held', { date: day(d.created_at) })}{#if d.compared}{' · '}{t('beside.done')}{/if}</span></li>
				{/each}
			</ul>
		{/if}
		{#if rest.length}
			<form onsubmit={(e) => { e.preventDefault(); goto(at(other)); }}>
				<label>{t('beside.choose')}
					<select bind:value={other} required>
						<option value=""></option>
						{#each rest as d (d.id)}<option value={d.id}>{d.question} ({day(d.created_at)})</option>{/each}
					</select>
				</label>
				<button disabled={!other}>{t('beside.go')}</button>
			</form>
		{/if}
	</section>
{/if}

<style>
	section { display: grid; gap: 14px; margin: 0 0 20px; }
	h2, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; }
	ul { display: grid; gap: 10px; padding: 0; list-style: none; }
	li { overflow-wrap: anywhere; }
	li a { font-weight: 600; }
	li span { display: block; }
	form { display: flex; flex-wrap: wrap; gap: 12px; align-items: end; }
	label { display: grid; flex: 1 1 18rem; gap: 4px; min-width: 0; }
	select { width: 100%; min-height: 44px; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
</style>
