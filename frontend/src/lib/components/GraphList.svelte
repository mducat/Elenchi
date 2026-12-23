<script lang="ts">
	import type { Graph } from '$lib/types';
	import { t, tOr, kindLabel, statusLabel } from '$lib/i18n.svelte';
	let { graph }: { graph: Graph } = $props();

	const nodes = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n])));
	const statements = $derived(graph.nodes.filter((n) => n.type === 'STATEMENT'));
	const inferences = $derived(
		graph.nodes
			.filter((n) => n.type === 'INFERENCE')
			.map((n) => ({
				node: n,
				premises: graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === n.id).map((e) => nodes[e.source]),
				conclusion: graph.edges.filter((e) => e.type === 'HAS_CONCLUSION' && e.source === n.id).map((e) => nodes[e.target])[0]
			}))
	);
	const attacks = $derived(graph.edges.filter((e) => ['REBUT', 'UNDERCUT', 'UNDERMINE'].includes(e.type)));
	const name = (id: string) => nodes[id]?.label ?? id;
</script>

<section aria-labelledby="ls-h" class="stack">
	<h3 id="ls-h">{t('gl.statements')}</h3>
	<table>
		<thead><tr><th scope="col">{t('common.type')}</th><th scope="col">{t('common.statement')}</th><th scope="col">{t('eval.editorial')}</th></tr></thead>
		<tbody>
			{#each statements as s (s.id)}
				<tr>
					<td><span class={`badge k-${s.kind}`}>{kindLabel(s.kind)}</span></td>
					<td><a href={`/statements/${s.id}`}>{s.label}</a></td>
					<td>{statusLabel(s.status)}</td>
				</tr>
			{/each}
		</tbody>
	</table>

	<h3>{t('gl.inferences')}</h3>
	{#each inferences as i (i.node.id)}
		<div class="card small">
			<p><strong>{tOr(`scheme.${i.node.label}`, i.node.label)}</strong> <span class={`badge s-${i.node.status}`}>{statusLabel(i.node.status)}</span></p>
			<ul>{#each i.premises as p}<li>{p?.label}</li>{/each}</ul>
			<p>⟹ {i.conclusion?.label}</p>
		</div>
	{:else}<p class="muted">{t('gl.noInferences')}</p>{/each}

	<h3>{t('gl.attacks')}</h3>
	{#each attacks as a (a.id)}
		<p class="small"><span class="badge">{tOr(`conflict.${a.type}`, a.type)}</span> <span class={`badge s-${a.status}`}>{statusLabel(a.status)}</span> “{name(a.source)}” → “{name(a.target)}”</p>
	{:else}<p class="muted">{t('gl.noAttacks')}</p>{/each}
</section>
