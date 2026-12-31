<script lang="ts">
	// Moderators' workspace: the report queue, appeals waiting for a second moderator,
	// the debates set aside, the audit log of every decision, and (for administrators) roles.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t, tOr, ago } from '$lib/i18n.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import PlatformMetricsPanel from '$lib/components/PlatformMetricsPanel.svelte';
	import SignalsPanel from '$lib/components/SignalsPanel.svelte';
	import type { DebateSetAside, ModerationAction, ModerationActionKind, ModerationReportView } from '$lib/types';

	const ALLOWED: Record<string, ModerationActionKind[]> = {
		contribution: ['HIDE', 'RESTORE', 'WARN', 'SUSPEND', 'REINSTATE', 'DISMISS'],
		statement: ['HIDE', 'RESTORE', 'WARN', 'SUSPEND', 'REINSTATE', 'DISMISS'],
		conflict: ['RETRACT', 'WARN', 'SUSPEND', 'REINSTATE', 'DISMISS'],
		claim_set: ['HIDE', 'RESTORE', 'WARN', 'SUSPEND', 'REINSTATE', 'DISMISS'],
		user: ['WARN', 'SUSPEND', 'REINSTATE', 'DISMISS']
	};
	type Tab = 'reports' | 'appeals' | 'debates' | 'log' | 'signals' | 'roles' | 'metrics';
	const initial = page.url.searchParams.get('tab') as Tab | null;
	let tab = $state<Tab>(initial ?? 'reports');
	let reports = $state<ModerationReportView[]>([]);
	let appeals = $state<ModerationAction[]>([]);
	let log = $state<ModerationAction[]>([]);
	let aside = $state<DebateSetAside[]>([]);
	let error = $state('');
	let loaded = $state(false);
	let info = $state('');
	const choice = $state<Record<string, { action: ModerationActionKind; reason: string }>>({});
	const decision = $state<Record<string, string>>({});
	let roleHandle = $state('');
	let role = $state<'PARTICIPANT' | 'REVIEWER' | 'MODERATOR' | 'ADMIN'>('REVIEWER');

	const caps = $derived(session.user?.capabilities);
	// One card per reported item: a single action settles every report about it.
	const groups = $derived.by(() => {
		const by = new Map<string, ModerationReportView[]>();
		for (const r of reports) {
			if (!choice[r.id]) continue;
			const k = `${r.target_type}:${r.target_id}`;
			by.set(k, [...(by.get(k) ?? []), r]);
		}
		return [...by.values()];
	});

	async function load() {
		if (!caps?.moderate) return;
		try {
			const [rs, ap, lg, ds] = await Promise.all([api.moderationReports(), api.moderationActions(true), api.moderationActions(false), api.debatesSetAside()]);
			// Each report's form state must exist before the list renders.
			for (const r of rs) choice[r.id] ??= { action: r.target_type === 'conflict' ? 'RETRACT' : r.target_type === 'user' ? 'WARN' : 'HIDE', reason: '' };
			[reports, appeals, log, aside] = [rs, ap, lg, ds];
			loaded = true;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void caps?.moderate;
		load();
	});

	async function act(r: ModerationReportView) {
		error = info = '';
		try {
			await api.actOnReport(r.id, choice[r.id].action, choice[r.id].reason);
			info = t('mod.done');
			load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function decide(a: ModerationAction, d: 'UPHOLD' | 'REVERSE') {
		error = info = '';
		try {
			await api.decideAppeal(a.id, d, decision[a.id] ?? '');
			info = t('mod.done');
			load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function bringBack(d: DebateSetAside) {
		error = info = '';
		try {
			await api.moderateDebate(d.id, d.state === 'DELETED' ? 'UNDELETE' : 'UNARCHIVE', t('aside.mistake'));
			info = t('mod.done');
			load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function setRole(e: SubmitEvent) {
		e.preventDefault();
		error = info = '';
		try {
			const u = await api.setRole(roleHandle.trim().toLowerCase(), role);
			info = t('mod.roleSet', { handle: u.handle, role: tOr(`role.user.${u.role}`, u.role) });
			roleHandle = '';
		} catch (err) {
			error = errorMessage(err);
		}
	}
	const targetHref = (r: ModerationReportView) =>
		r.target_type === 'statement' ? `/statements/${r.target_id}` : !r.debate_id ? null : r.target_type === 'claim_set' ? `/debates/${r.debate_id}/positions` : `/debates/${r.debate_id}?tab=discussion`;
</script>

<h1>{t('mod.title')}</h1>

{#if session.mode === 'unknown'}
	<div class="sk-wrap"><Skeleton variant="cards" count={3} /></div>
{:else if !caps?.moderate}
	<p class="muted">{t('mod.only')}</p>
{:else}
	<div class="tabs" role="tablist" aria-label={t('mod.title')}>
		<button role="tab" aria-selected={tab === 'reports'} onclick={() => (tab = 'reports')}>{t('mod.reports')}{#if groups.length}<span class="count">{groups.length}</span>{/if}</button>
		<button role="tab" aria-selected={tab === 'appeals'} onclick={() => (tab = 'appeals')}>{t('mod.appeals')}{#if appeals.length}<span class="count alert">{appeals.length}</span>{/if}</button>
		<button role="tab" aria-selected={tab === 'debates'} onclick={() => (tab = 'debates')}>{t('aside.tab')}{#if aside.length}<span class="count">{aside.length}</span>{/if}</button>
		<button role="tab" aria-selected={tab === 'log'} onclick={() => (tab = 'log')}>{t('mod.log')}</button>
		{#if caps.moderate_scope === 'platform'}<button role="tab" aria-selected={tab === 'signals'} onclick={() => (tab = 'signals')}>{t('signals.tab')}</button>{/if}
		{#if caps.admin}<button role="tab" aria-selected={tab === 'roles'} onclick={() => (tab = 'roles')}>{t('mod.roles')}</button>{/if}
		{#if caps.admin}<button role="tab" aria-selected={tab === 'metrics'} onclick={() => (tab = 'metrics')}>{t('metrics.tab')}</button>{/if}
	</div>
	{#if caps.moderate_scope === 'groups'}<p class="notice small">{t('mod.groupScope')}</p>{/if}

	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if info}<p class="notice small" role="status">{info}</p>{/if}

	{#if tab === 'signals' && caps.moderate_scope === 'platform'}
		<SignalsPanel />
	{:else if tab === 'metrics' && caps.admin}
		<PlatformMetricsPanel />
	{:else if !loaded && !error && tab !== 'roles'}
		<div class="sk-wrap"><Skeleton variant="cards" count={3} /></div>
	{:else if tab === 'reports'}
		<p class="muted small">{t('mod.reportsIntro')}</p>
		{#each groups as group (group[0].id)}
			{@const r = group[0]}
			{@const restrictive = !['DISMISS', 'RESTORE', 'REINSTATE'].includes(choice[r.id].action)}
			<article class="item">
				<header>
					<span class="type">{tOr(`mod.target.${r.target_type}`, r.target_type)}</span>
					{#if group.length > 1}<span class="many">{t('mod.reportsOnTarget', { n: group.length })}</span>{/if}
				</header>
				<ul class="reports">
					{#each group as g (g.id)}
						<li>
							<span class="reason">{tOr(`report.reason.${g.reason}`, g.reason)}</span>
							<span class="muted small">{t('mod.by', { handle: g.reporter_handle })} · {ago(g.created_at)}</span>
							{#if g.details}<span class="small details">— {g.details}</span>{/if}
						</li>
					{/each}
				</ul>
				<blockquote class:hidden={r.target_hidden}>{r.target_text}</blockquote>
				<p class="small muted">
					{#if r.target_author}{t('mod.author', { handle: r.target_author })}{/if}
					{#if r.target_hidden} · {t('mod.currentlyHidden')}{/if}
					{#if r.edited_since} · {t('mod.editedSince')}{/if}
					{#if targetHref(r)} · <a href={targetHref(r)}>{t('mod.open')}</a>{/if}
				</p>
				<form class="row" onsubmit={(e) => { e.preventDefault(); act(r); }}>
					<select aria-label={t('mod.action')} bind:value={choice[r.id].action} style="width:auto">
						{#each ALLOWED[r.target_type] ?? [] as a}<option value={a}>{t(`mod.action.${a}`)}</option>{/each}
					</select>
					<input aria-label={t('mod.reason')} placeholder={t('mod.reasonPh')} bind:value={choice[r.id].reason} required minlength="3" style="flex:1" />
					<button class:danger={restrictive} type="submit">{t('mod.apply')}</button>
				</form>
			</article>
		{:else}
			<p class="muted empty">{t('mod.noReports')}</p>
		{/each}
	{:else if tab === 'appeals'}
		<p class="muted small">{t('mod.appealsIntro')}</p>
		{#each appeals as a (a.id)}
			<article class="item">
				<header>
					<span class="type">{t(`mod.action.${a.action}`)}</span>
					<span class="muted small meta">{t('mod.decidedBy', { handle: a.moderator_handle })} · {ago(a.created_at)}</span>
				</header>
				<p class="small"><strong>{t('mod.reasonLabel')}</strong> {a.reason}</p>
				<blockquote>{a.appeal_text}</blockquote>
				<p class="small muted">{t('mod.appealBy', { handle: a.affected_handle ?? '?' })}</p>
				{#if a.moderator_handle === session.user?.handle}
					<p class="small muted">{t('mod.notYourAppeal')}</p>
				{:else}
					<div class="row">
						<input aria-label={t('mod.reason')} placeholder={t('mod.appealReasonPh')} bind:value={decision[a.id]} style="flex:1" />
						<button onclick={() => decide(a, 'UPHOLD')}>{t('mod.uphold')}</button>
						<button class="primary" onclick={() => decide(a, 'REVERSE')}>{t('mod.reverse')}</button>
					</div>
				{/if}
			</article>
		{:else}
			<p class="muted empty">{t('mod.noAppeals')}</p>
		{/each}
	{:else if tab === 'debates'}
		<p class="muted small">{t('aside.intro')}</p>
		{#each aside as d (d.id)}
			<article class="item">
				<header>
					<span class="type">{t(`aside.state.${d.state}`)}</span>
					<span class="muted small">{#if d.moderator_handle}{t('mod.decidedBy', { handle: d.moderator_handle })}{' · '}{/if}{ago(d.since)}</span>
				</header>
				<p class="question">{#if d.state === 'ARCHIVED'}<a href={`/debates/${d.id}`}>{d.question}</a>{:else}{d.question}{/if}</p>
				<p class="small muted">{t('aside.opened', { handle: d.author_handle })}{#if d.reason}{' · '}{t('mod.reasonLabel')} {d.reason}{/if}</p>
				<button onclick={() => bringBack(d)}>{t(d.state === 'DELETED' ? 'aside.UNDELETE' : 'aside.UNARCHIVE')}</button>
			</article>
		{:else}
			<p class="muted empty">{t('aside.none')}</p>
		{/each}
	{:else if tab === 'log'}
		<div class="wide">
		<table>
			<thead><tr><th scope="col">{t('mod.when')}</th><th scope="col">{t('mod.moderator')}</th><th scope="col">{t('mod.action')}</th><th scope="col">{t('mod.concerns')}</th><th scope="col">{t('mod.reason')}</th><th scope="col">{t('mod.appeal')}</th></tr></thead>
			<tbody>
				{#each log as a (a.id)}
					<tr>
						<td class="nowrap">{ago(a.created_at)}</td>
						<td>{a.moderator_handle}</td>
						<td><a href={`/moderation/actions/${a.id}`}>{t(`mod.action.${a.action}`)}</a></td>
						<td>{tOr(`mod.target.${a.target_type}`, a.target_type)}{a.debate_title ? ` · ${a.debate_title}` : ''}{a.affected_handle ? ` · ${a.affected_handle}` : ''}</td>
						<td>{a.reason}</td>
						<td>{a.appeal_status === 'NONE' ? '—' : t(`mod.appealStatus.${a.appeal_status}`)}</td>
					</tr>
				{:else}
					<tr><td colspan="6" class="muted">{t('mod.noActions')}</td></tr>
				{/each}
			</tbody>
		</table>
		</div>
	{:else if tab === 'roles' && caps.admin}
		<form class="card stack roles" onsubmit={setRole}>
			<p class="small muted">{t('mod.rolesIntro')}</p>
			<div class="row">
				<input aria-label={t('mod.handle')} placeholder={t('layout.handlePlaceholder')} bind:value={roleHandle} required style="flex:1" />
				<select aria-label={t('mod.role')} bind:value={role} style="width:auto">
					{#each ['PARTICIPANT', 'REVIEWER', 'MODERATOR', 'ADMIN'] as r}<option value={r}>{tOr(`role.user.${r}`, r)}</option>{/each}
				</select>
				<button class="primary" type="submit">{t('mod.apply')}</button>
			</div>
		</form>
	{/if}
{/if}

<style>
	.tabs .count { display: inline-block; min-width: 1.4em; margin-left: .4rem; padding: 0 .35em; border-radius: 999px; font-size: .75rem; font-weight: 600; background: var(--rule); color: var(--ink-2); text-align: center; }
	.tabs .count.alert { background: var(--warn); color: var(--surface); }
	.item { background: var(--surface); border: 1px solid var(--rule); border-radius: 10px; padding: .9rem 1.1rem; margin-bottom: .8rem; max-width: 52rem; }
	.item header { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; margin-bottom: .4rem; }
	.type { font-size: .72rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); }
	.reason { font-weight: 600; color: var(--attack); font-size: .9rem; }
	.many { font-size: .75rem; padding: 0 .5rem; border-radius: 999px; background: color-mix(in srgb, var(--attack) 12%, transparent); color: var(--attack); }
	.reports { list-style: none; margin: 0 0 .5rem; padding: 0; display: grid; gap: .2rem; }
	.reports li { display: flex; flex-wrap: wrap; gap: .45rem; align-items: baseline; }
	.details { color: var(--ink-2); }
	blockquote { margin: .3rem 0 .5rem; padding: .4rem .8rem; border-left: 3px solid var(--rule); font-size: 1.02rem; background: var(--paper); }
	blockquote.hidden { opacity: .6; }
	.question { margin: 0 0 .3rem; font-size: 1.02rem; overflow-wrap: anywhere; }
	.empty { padding: 2rem 0; }
	table { max-width: 64rem; }
	@media (max-width: 760px) { table { width: 46rem; } .wide { overflow-x: auto; } }
	.nowrap { white-space: nowrap; }
	.roles { max-width: 40rem; }
	.sk-wrap { max-width: 52rem; }
</style>
