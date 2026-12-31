<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { ago, day, i18n, t, tOr } from '$lib/i18n.svelte';
	import type { GroupDetail, GroupRole, Participants } from '$lib/types';
	import { base, languageName } from '$lib/languages';
	import LanguageField from '$lib/components/LanguageField.svelte';
	import AnswerFields from '$lib/components/AnswerFields.svelte';
	import ParticipantsField from '$lib/components/ParticipantsField.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	let detail = $state<GroupDetail | null>(null);
	let error = $state('');
	let info = $state('');
	let copied = $state(false);
	// New debate in this group.
	let title = $state('');
	let question = $state('');
	let answers = $state<string[]>([]);
	let written = $state<string>(i18n.locale);
	let kind = $state<'INQUIRY' | 'DELIBERATION'>('DELIBERATION');
	let visibility = $state<'PUBLIC' | 'PRIVATE'>('PRIVATE');
	let participants = $state<Participants>('BOTH');

	async function load() {
		try {
			detail = await api.group(id);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		void session.handle;
		detail = null;
		load();
	});

	const role = $derived(detail?.group.my_role);
	const manages = $derived(role === 'OWNER' || role === 'MODERATOR');
	const inviteLink = $derived(detail?.group.invite_code ? `${location.origin}/groups/join/${detail.group.invite_code}` : '');
	const myId = $derived(detail?.members.find((m) => m.handle === session.handle)?.user_id);

	async function copy() {
		try {
			await navigator.clipboard.writeText(inviteLink);
			copied = true;
			setTimeout(() => (copied = false), 2000);
		} catch {
			/* clipboard unavailable: the link is selectable */
		}
	}
	async function rotate() {
		error = '';
		try {
			const g = await api.rotateInvite(id);
			if (detail) detail.group = g;
			info = t('groups.rotated');
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function setRole(userId: string, r: GroupRole) {
		error = info = '';
		try {
			await api.setMemberRole(id, userId, r);
			await load();
		} catch (e) {
			error = errorMessage(e);
			await load();
		}
	}
	async function remove(userId: string, self: boolean) {
		error = info = '';
		try {
			await api.removeMember(id, userId);
			if (self) goto('/groups');
			else await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function createDebate(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const d = await api.createDebate({ title, question, kind, language: written, answers: answers.filter((a) => a.trim()), group_id: id, visibility, participants });
			goto(`/debates/${d.id}`);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<svelte:head><title>{detail?.group.name ?? t('groups.title')} · Elenchi</title></svelte:head>

<a class="crumb" href="/groups">← {t('groups.title')}</a>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if info}<p class="notice small" role="status">{info}</p>{/if}

{#if detail}
	{@const g = detail.group}
	<header class="head">
		<p class="eyebrow">{t('groups.group')} · {tOr(`groups.role.${role}`, role ?? '')}</p>
		<h1>{g.name}</h1>
		{#if g.description}<p class="desc">{g.description}</p>{/if}
	</header>

	<div class="layout">
		<div class="main stack">
			<section aria-labelledby="deb-h">
				<h2 id="deb-h" class="label">{t('groups.debatesTitle')}</h2>
				{#each detail.debates as d (d.id)}
					<article class="card deb">
						<h3 lang={d.language}><a href={`/debates/${d.id}`}>{d.title}</a></h3>
						<p class="small" lang={d.language}>{d.question}</p>
						<p class="small muted">
							<span class="vis" class:private={d.visibility === 'PRIVATE'}>{d.visibility === 'PRIVATE' ? t('groups.private') : t('groups.public')}</span>
							· {ago(d.created_at)}{#if base(d.language) !== i18n.locale}{' · '}<span lang={d.language}>{languageName(d.language)}</span>{/if}
							{#if d.archived_at}· {t('aside.since', { date: day(d.archived_at) })}{/if}
							{#if d.concluded_at}· <a href={`/debates/${d.id}/synthesis`}>{t('conclude.since', { date: day(d.concluded_at) })}</a>{/if}
						</p>
					</article>
				{:else}
					<p class="muted">{t('groups.noDebates')}</p>
				{/each}
			</section>
			<form class="card stack" onsubmit={createDebate}>
				<h2>{t('groups.newDebate')}</h2>
				<div><label for="dt">{t('common.title')}</label><input id="dt" bind:value={title} required minlength="3" maxlength="200" /></div>
				<div><label for="dq">{t('home.question')}</label><textarea id="dq" bind:value={question} required minlength="3" maxlength="1000" rows="2"></textarea></div>
				<LanguageField bind:value={written} {question} />
				<fieldset>
					<legend>{t('answers.title')}</legend>
					<p class="small muted">{t('answers.hint')}</p>
					<AnswerFields bind:answers {question} />
				</fieldset>
				<ParticipantsField bind:value={participants} isPrivate={visibility === 'PRIVATE'} />
				<div class="row">
					<select aria-label={t('common.type')} bind:value={kind} style="width:auto">
						<option value="DELIBERATION">{t('home.deliberation')}</option>
						<option value="INQUIRY">{t('home.inquiry')}</option>
					</select>
					<select aria-label={t('groups.visibility')} bind:value={visibility} style="width:auto">
						<option value="PRIVATE">{t('groups.visPrivate')}</option>
						<option value="PUBLIC">{t('groups.visPublic')}</option>
					</select>
					<button class="primary" type="submit">{t('home.create')}</button>
				</div>
			</form>
		</div>

		<aside class="side stack">
			{#if manages && g.invite_code}
				<section class="card stack">
					<h2 class="label">{t('groups.invite')}</h2>
					<p class="small muted">{t('groups.inviteIntro')}</p>
					<input readonly value={inviteLink} aria-label={t('groups.inviteLink')} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
					<p class="small">{t('groups.code')} : <code>{g.invite_code}</code></p>
					<div class="row">
						<button onclick={copy}>{copied ? t('groups.copied') : t('groups.copy')}</button>
						<button class="linkish" onclick={rotate} title={t('groups.rotateHint')}>{t('groups.rotate')}</button>
					</div>
				</section>
			{/if}
			<section class="card">
				<h2 class="label">{t('groups.membersTitle', { n: detail.members.length })}</h2>
				<ul class="members">
					{#each detail.members as m (m.user_id)}
						<li>
							<span class="handle">{m.handle}</span>
							{#if role === 'OWNER' && m.user_id !== myId}
								<select aria-label={t('groups.roleOf', { handle: m.handle })} value={m.role}
									onchange={(e) => setRole(m.user_id, (e.currentTarget as HTMLSelectElement).value as GroupRole)}>
									{#each ['OWNER', 'MODERATOR', 'MEMBER'] as r}<option value={r}>{tOr(`groups.role.${r}`, r)}</option>{/each}
								</select>
							{:else}
								<span class="r">{t(`groups.role.${m.role}`)}</span>
							{/if}
							{#if m.user_id !== myId && (role === 'OWNER' || (role === 'MODERATOR' && m.role === 'MEMBER'))}
								<button class="linkish danger-link" onclick={() => remove(m.user_id, false)} title={t('groups.removeHint')}>{t('groups.remove')}</button>
							{/if}
						</li>
					{/each}
				</ul>
				{#if myId}<button class="linkish leave" onclick={() => remove(myId, true)}>{t('groups.leave')}</button>{/if}
			</section>
			{#if manages}<p class="small muted">{t('groups.moderationNote')}</p>{/if}
		</aside>
	</div>
{:else if !error}
	<Skeleton variant="header" />
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.crumb { display: inline-block; margin-bottom: 1rem; }
	.head h1 { margin: .2rem 0 .4rem; }
	.desc { max-width: 46rem; color: var(--ink-2); }
	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 20rem; gap: 2rem; margin-top: 1.5rem; }
	@media (max-width: 860px) { .layout { grid-template-columns: 1fr; } }
	.label { font-size: .75rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); margin: 0 0 .6rem; }
	fieldset { border: none; padding: 0; margin: .6rem 0 0; }
	.deb { margin-bottom: .7rem; }
	.deb h3 { margin: 0 0 .2rem; }
	.deb p { margin: .2rem 0; }
	.vis { font-weight: 600; color: var(--accent); }
	.vis.private { color: var(--warn); }
	.members { list-style: none; margin: 0; padding: 0; display: grid; gap: .45rem; }
	.members li { display: flex; align-items: center; gap: .5rem; }
	.members .handle { flex: 1; font-weight: 500; }
	.members select { width: auto; padding: .15rem .3rem; font-size: .82rem; }
	.r { font-size: .82rem; color: var(--ink-3); }
	.linkish { border: none; background: none; padding: 0; color: var(--accent); cursor: pointer; font-size: .85rem; }
	.danger-link { color: var(--attack); }
	.leave { margin-top: .8rem; color: var(--ink-3); }
	code { font-family: var(--mono); }
</style>
