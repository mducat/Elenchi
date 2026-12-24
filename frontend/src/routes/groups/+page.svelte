<script lang="ts">
	// Groups: classrooms, teams, associations. They run their own debates — public, or
	// private to members — and moderate them.
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t, tOr } from '$lib/i18n.svelte';
	import type { Group } from '$lib/types';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let groups = $state<Group[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let name = $state('');
	let description = $state('');
	let code = $state('');

	$effect(() => {
		if (!session.handle) return;
		loaded = false;
		api.myGroups()
			.then((g) => (groups = g))
			.catch((e) => (error = errorMessage(e)))
			.finally(() => (loaded = true));
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const g = await api.createGroup({ name, description });
			goto(`/groups/${g.id}`);
		} catch (err) {
			error = errorMessage(err);
		}
	}
	async function join(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const g = await api.joinGroup(code.trim());
			goto(`/groups/${g.id}`);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<svelte:head><title>{t('groups.title')} · Elenchi</title></svelte:head>

<h1>{t('groups.title')}</h1>
<p class="muted intro">{t('groups.intro')}</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if !session.handle && session.mode === 'unknown'}
	<Skeleton variant="cards" count={2} />
{:else if !session.handle}
	<p class="muted">{t('groups.signIn')}</p>
{:else}
	<div class="grid2">
		<section aria-labelledby="mine-h">
			<h2 id="mine-h">{t('groups.mine')}</h2>
			{#if !loaded}
				<Skeleton variant="cards" count={2} />
			{:else}
				{#each groups as g (g.id)}
					<article class="card group">
						<h3><a href={`/groups/${g.id}`}>{g.name}</a></h3>
						{#if g.description}<p class="small">{g.description}</p>{/if}
						<p class="small muted">
							<span class="role">{tOr(`groups.role.${g.my_role}`, g.my_role ?? '')}</span>
							· {t('groups.members', { n: g.member_count })} · {t('groups.debates', { n: g.debate_count })}
						</p>
					</article>
				{:else}
					<p class="muted">{t('groups.none')}</p>
				{/each}
			{/if}
		</section>
		<section class="stack">
			<form class="card stack" onsubmit={create}>
				<h2>{t('groups.create')}</h2>
				<div><label for="gn">{t('groups.name')}</label><input id="gn" bind:value={name} required minlength="2" maxlength="120" placeholder={t('groups.namePh')} /></div>
				<div><label for="gd">{t('groups.description')}</label><textarea id="gd" bind:value={description} rows="2" maxlength="2000"></textarea></div>
				<button class="primary" type="submit">{t('groups.createBtn')}</button>
			</form>
			<form class="card stack" onsubmit={join}>
				<h2>{t('groups.join')}</h2>
				<p class="small muted">{t('groups.joinIntro')}</p>
				<div class="row">
					<input aria-label={t('groups.code')} bind:value={code} required minlength="6" placeholder={t('groups.codePh')} style="flex:1" />
					<button type="submit">{t('groups.joinBtn')}</button>
				</div>
			</form>
		</section>
	</div>
{/if}

<style>
	.intro { max-width: 46rem; }
	.group h3 { margin: 0 0 .3rem; }
	.group p { margin: .2rem 0; }
	.role { font-weight: 600; color: var(--accent); }
</style>
