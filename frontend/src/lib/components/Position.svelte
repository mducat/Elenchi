<script lang="ts">
	// What somebody accepts in a debate, read as a whole: where it starts from, what opposes what, and
	// the starting points that go together, which can be named. Only they see it, except
	// for the named groups they choose to show.
	import { acceptances, loadAcceptances } from '$lib/acceptances.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t, quoted } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { ClaimRef, CoherentGroup, Opposition, Position } from '$lib/types';

	let { debateId }: { debateId: string } = $props();

	let position = $state<Position | null>(null);
	let error = $state('');
	let turn = 0;
	async function load() {
		const mine = ++turn;
		try {
			const found = await api.position(debateId);
			if (mine === turn) position = found;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void acceptances.debates; // read again with what is accepted
		load();
	});

	const text = $derived(new Map(position?.starting_points.map((c) => [c.id, c.text])));
	const groups = $derived(position?.groups ?? []);
	const several = $derived(groups.length > 1);
	/** In every group: said once. */
	const common = $derived(several ? groups[0].claims.filter((c) => groups.every((g) => g.claims.includes(c))) : []);
	const open = $derived(position?.oppositions.filter((o) => !o.reconciled) ?? []);
	const held = $derived(position?.oppositions.filter((o) => o.reconciled) ?? []);
	/** Starting points that contradict themselves, or left out of a search that was stopped. */
	const nowhere = $derived(position?.complete ? position.starting_points.filter((c) => !groups.some((g) => g.claims.includes(c.id))) : []);

	async function act(work: () => Promise<unknown>, accepted = false) {
		error = '';
		try {
			await work();
			await (accepted ? loadAcceptances() : load());
			naming = null;
			showing = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const drop = (c: ClaimRef) => act(() => api.unaccept('statements', c.id), true);
	const reconcile = (o: Opposition, on: boolean) => act(() => Promise.all(o.conflict_ids.map((k) => api.reconcile(k, on))));

	// ---- One name is written at a time; the group is known by its first claims, which stay on screen.
	let naming = $state<{ group: string; name: string } | null>(null);
	const key = (g: CoherentGroup) => g.claims.join();
	function save(e: SubmitEvent, g: CoherentGroup) {
		e.preventDefault();
		const name = naming!.name;
		act(() => (g.named ? api.changeClaimSet(g.named.id, { name, claims: g.claims }) : api.nameClaims(debateId, name, g.claims)));
	}
	let showing = $state(''); // the named group about to be shown: what others will see is said first
	const focus = (el: HTMLElement) => el.focus();
	const list = (cs: ClaimRef[]) => cs.map((c) => quoted(c.text)).join(', ');
</script>

{#if position?.starting_points.length}
	<div class="card">
		{#if open.length}
			<h3>{t('position.opposed', { n: open.length })}</h3>
			<p class="hint">{t('position.opposedHint')}</p>
			{#each open as o (o.conflict_ids[0])}
				<div class="opposition">
					<div class="sides">
						<p>{o.claim.text}</p>
						<span>{t(o.argument_id ? 'position.contests' : 'position.opposes')}</span>
						<p>{o.against.text}</p>
					</div>
					{#if o.pending}<p class="pending">{t('position.pending')}</p>{/if}
					<div class="row">
						<button class="both" onclick={() => reconcile(o, true)}>{t('position.both')}</button>
						<button onclick={() => drop(o.claim)}>{t('position.dropFirst')}</button>
						{#if o.argument_id}<button onclick={() => act(() => api.unaccept('inferences', o.argument_id!), true)}>{t('position.dropArgument')}</button>
						{:else}<button onclick={() => drop(o.against)}>{t('position.dropSecond')}</button>{/if}
					</div>
				</div>
			{/each}
		{/if}

		<h3>{several ? t('position.groups', { n: groups.length }) : t('position.starts')}</h3>
		<p class="hint">{t(several ? 'position.groupsHint' : 'position.startsHint')}{#if !position.complete}{' '}{t('position.more')}{/if}</p>
		{#if common.length}
			<p class="label">{t('position.common')}</p>
			<ul>{#each common as c (c)}<li>{text.get(c)}</li>{/each}</ul>
		{/if}
		<div class="groups" class:several>
			{#each groups as g, i (key(g))}
				<div class="group">
					{#if naming?.group === key(g)}
						<form onsubmit={(e) => save(e, g)}>
							<label for={`name-${debateId}`}>{t('position.name')}</label>
							<div class="row">
								<input id={`name-${debateId}`} bind:value={naming.name} maxlength="80" required placeholder={t('position.nameHint')} use:focus />
								<button class="primary" type="submit">{t('position.save')}</button>
								<button type="button" onclick={() => (naming = null)}>{t('quick.cancel')}</button>
							</div>
							{#if !g.named && session.user?.settings?.show_named}<p class="small muted">{t('position.shownAtOnce')}</p>{/if}
						</form>
					{:else if g.named}<h4>{g.named.name}</h4>
					{:else if several}<p class="label">{t('position.group', { i: i + 1 })}</p>{/if}
					<ul>{#each g.claims.filter((c) => !common.includes(c)) as c (c)}<li>{text.get(c)}</li>{/each}</ul>
					{#if g.named && (g.named.added.length || g.named.missing.length)}
						<p class="since">
							{#if g.named.added.length}{t('position.added', { x: list(g.named.added) })}{/if}
							{#if g.named.missing.length}{t('position.missing', { x: list(g.named.missing) })}{/if}
							<button class="link" onclick={() => act(() => api.changeClaimSet(g.named!.id, { claims: g.claims }))}>{t('position.keepName')}</button>
						</p>
					{/if}
					{#if g.named?.shown}
						<p class="shown">{t('position.shown')}{#if g.named.added.length}{' '}{t('position.shownAdded')}{/if}</p>
					{/if}
					{#if g.named && showing === g.named.id}
						<div class="confirm">
							<p>{t('position.showWhat', { who: session.handle ?? '' })}</p>
							<div class="row">
								<button class="primary" onclick={() => act(() => api.changeClaimSet(g.named!.id, { shown: true }))}>{t('position.showIt')}</button>
								<button onclick={() => (showing = '')}>{t('quick.cancel')}</button>
							</div>
						</div>
					{:else if naming?.group !== key(g)}
						<div class="row small">
							<button class="link" onclick={() => (naming = { group: key(g), name: g.named?.name ?? '' })}>{t(g.named ? 'position.rename' : 'position.nameIt')}</button>
							{#if g.named?.shown}<button class="link" onclick={() => act(() => api.changeClaimSet(g.named!.id, { shown: false }))}>{t('position.hide')}</button>
							{:else if g.named}<button class="link" onclick={() => (showing = g.named!.id)}>{t('position.show')}</button>{/if}
							{#if g.named}<button class="link" onclick={() => act(() => api.deleteClaimSet(g.named!.id))}>{t('position.unname')}</button>{/if}
						</div>
					{/if}
				</div>
			{/each}
		</div>
		{#if nowhere.length}<p class="since">{t('position.nowhere', { x: list(nowhere) })}</p>{/if}

		{#each held as o (o.conflict_ids[0])}
			<p class="held">{t('position.held', { a: o.claim.text, b: o.against.text })} <button class="link" onclick={() => reconcile(o, false)}>{t('position.reopen')}</button></p>
		{/each}
		{#each position.former_sets as s (s.id)}
			<p class="held">{t('position.former', { name: s.name, x: list(s.claims) })}{#if s.shown}{' '}{t('position.formerShown')}{/if} <button class="link" onclick={() => act(() => api.deleteClaimSet(s.id))}>{t('position.forget')}</button></p>
		{/each}
		<p class="others"><a href={`/debates/${debateId}/positions`}>{t(position.others ? 'position.others' : 'position.noOthers', { n: position.others })}</a></p>
	</div>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

<style>
	.card { margin: 0; padding: clamp(18px, 2.4vw, 28px); border: none; border-radius: 14px; }
	h3 { margin: 0; }
	h4 { margin: 0 0 6px; font-size: 1.1rem; }
	.hint { margin: 4px 0 14px; max-width: 46rem; color: var(--ink-3); }
	.opposition { margin-bottom: 14px; padding: 16px 18px; border-radius: 10px; background: var(--paper); }
	.opposition + h3 { margin-top: 32px; }
	.sides { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); gap: 6px 20px; align-items: center; }
	.sides p { margin: 0; font-size: 1.05rem; font-weight: 600; overflow-wrap: anywhere; }
	.sides span { padding: 4px 12px; border: 1.5px dashed var(--ink-3); border-radius: 999px; color: var(--ink-2); justify-self: start; }
	.pending { margin: 10px 0 0; color: var(--warn); }
	.opposition .row { margin-top: 14px; }
	.row button:not(.link) { min-height: 40px; padding: 0 16px; font-weight: 600; }
	.row button:not(.link, .primary) { border-color: var(--field); background: transparent; }
	.row .both:not(.link, .primary) { border: 2px solid var(--ink); }
	.label { margin: 0 0 4px; font-weight: 600; color: var(--ink-3); }
	ul { margin: 0; padding-left: 1.2rem; }
	li { padding: 2px 0; font-size: 1.05rem; overflow-wrap: anywhere; }
	.groups { display: grid; gap: 14px; }
	.several { grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); margin-top: 14px; }
	.several .group { padding: 16px 18px; border: 1px solid var(--rule); border-radius: 10px; }
	.small { gap: 4px 18px; margin-top: 10px; }
	form { margin-bottom: 10px; }
	form input { flex: 1 1 12rem; width: auto; min-height: 40px; }
	.link { padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; text-decoration: underline; text-underline-offset: 3px; }
	.since { margin: 10px 0 0; color: var(--warn); overflow-wrap: anywhere; }
	.shown { margin: 10px 0 0; color: var(--ink-3); }
	.confirm { margin-top: 14px; padding: 14px 16px; border-radius: 10px; background: var(--paper); }
	.confirm p { margin: 0 0 12px; }
	.others { margin: 22px 0 0; font-weight: 600; }
	.held { margin: 16px 0 0; color: var(--ink-3); overflow-wrap: anywhere; }
	@media (max-width: 640px) { .sides { grid-template-columns: 1fr; } }
</style>
