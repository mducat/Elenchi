<script lang="ts">
	import '@fontsource-variable/geist';
	import '../app.css';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { session, setHandle, loadSession, loginHref, logout } from '$lib/session.svelte';
	import { i18n, t, setLocale, LOCALES, type Locale } from '$lib/i18n.svelte';
	import NotificationBell from '$lib/components/NotificationBell.svelte';
	import { theme, toggleTheme } from '$lib/theme.svelte';
	import { installPendingFeedback } from '$lib/pending';
	import { hue } from '$lib/avatar';
	let { children } = $props();
	let draft = $state(session.handle);
	const loginProblem = $derived(page.url.searchParams.get('login'));

	// Navigation: the main sections, the active one highlighted.
	const links = $derived([
		{ href: '/', label: t('nav.debates') },
		{ href: '/discover', label: t('discover.nav') },
		{ href: '/ideas', label: t('nav.ideas') },
		{ href: '/dictionary', label: t('nav.dictionary') },
		...(session.handle ? [{ href: '/groups', label: t('groups.title') }] : []),
		...(session.user?.capabilities?.moderate ? [{ href: '/moderation', label: t('mod.title') }] : [])
	]);
	const isActive = (href: string) =>
		href === '/' ? page.url.pathname === '/' || page.url.pathname.startsWith('/debates') || page.url.pathname.startsWith('/statements')
			: page.url.pathname.startsWith(href);
	let menuOpen = $state(false);
	// Search: Ctrl/⌘+K focuses the box from anywhere.
	let searchDraft = $state('');
	let searchInput = $state<HTMLInputElement | null>(null);
	const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
	$effect(() => {
		const onKey = (e: KeyboardEvent) => {
			if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
				e.preventDefault();
				if (searchInput && searchInput.offsetParent) searchInput.focus();
				else goto('/search');
			}
		};
		document.addEventListener('keydown', onKey);
		return () => document.removeEventListener('keydown', onKey);
	});
	let accountOpen = $state(false);
	let accountRoot = $state<HTMLElement | null>(null);
	$effect(() => {
		if (!accountOpen) return;
		const outside = (e: PointerEvent) => accountRoot && !accountRoot.contains(e.target as Node) && (accountOpen = false);
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (accountOpen = false);
		document.addEventListener('pointerdown', outside, true);
		document.addEventListener('keydown', esc);
		return () => {
			document.removeEventListener('pointerdown', outside, true);
			document.removeEventListener('keydown', esc);
		};
	});

	async function changeLocale(select: HTMLSelectElement) {
		await setLocale(select.value as Locale).catch(() => {});
		select.value = i18n.locale; // its texts could not be fetched
	}

	// Pressed buttons show a spinner until the request they started is answered.
	$effect(() => installPendingFeedback());
	$effect(() => {
		loadSession().then(() => (draft = session.handle));
	});
	$effect(() => {
		document.documentElement.lang = i18n.locale;
	});
</script>

<header class="top">
	<nav class="bar" aria-label={t('nav.main')}>
		<a href="/" class="brand" title={t('layout.tagline')}>
			<svg class="mark" viewBox="0 0 32 32" aria-hidden="true">
				<rect width="32" height="32" rx="9" />
				<path d="M9 22.5 16 9.5l7 13" /><circle cx="9" cy="22.5" r="2.6" /><circle cx="16" cy="9.5" r="2.6" /><circle cx="23" cy="22.5" r="2.6" />
			</svg>
			<span class="word">Elenchi</span>
		</a>

		<ul class="links" class:open={menuOpen} id="main-links">
			{#each links as l (l.href)}
				<li><a href={l.href} class:active={isActive(l.href)} aria-current={isActive(l.href) ? 'page' : undefined}
					onclick={() => (menuOpen = false)}>{l.label}</a></li>
			{/each}
		</ul>

		<form class="search" role="search" onsubmit={(e) => { e.preventDefault(); if (searchDraft.trim()) goto(`/search?q=${encodeURIComponent(searchDraft.trim())}`); }}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
			<input bind:this={searchInput} bind:value={searchDraft} type="search" placeholder={t('search.short')} aria-label={t('search.title')} />
			<kbd aria-hidden="true">{isMac ? '⌘' : 'Ctrl'} K</kbd>
		</form>

		<div class="tools">
			<a class="search-icon" href="/search" aria-label={t('search.title')}>
				<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
			</a>
			<div class="lang">
				<!-- The list has the whole names; the bar only has room for the code. -->
				<select aria-label={t('layout.languageSwitch')} value={i18n.locale} onchange={(e) => changeLocale(e.currentTarget)}>
					{#each LOCALES as l (l.code)}<option value={l.code} lang={l.code}>{l.name}</option>{/each}
				</select>
				<span aria-hidden="true">{i18n.locale.toUpperCase()}<svg class="chev" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6" /></svg></span>
			</div>
			<button class="theme" title={t(theme.dark ? 'layout.light' : 'layout.dark')} onclick={toggleTheme}>
				<svg viewBox="0 0 24 24" aria-hidden="true">{#if theme.dark}<circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />{:else}<path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z" />{/if}</svg>
				<!-- A moderator's extra link takes the room of the name. -->
				<span class:visually-hidden={links.length > 4}>{t(theme.dark ? 'layout.light' : 'layout.dark')}</span>
			</button>
			<NotificationBell />

			{#if session.mode === 'oidc' && !session.user}
				<a class="btn signin" href={loginHref()} data-sveltekit-reload>{t('layout.signIn')}</a>
			{:else if session.mode !== 'unknown'}
				<div class="account" bind:this={accountRoot}>
					<button class="who" aria-haspopup="menu" aria-expanded={accountOpen} onclick={() => (accountOpen = !accountOpen)}
						title={session.handle || t('nav.chooseHandle')}>
						{#if session.handle}
							<span class="avatar" aria-hidden="true" style:--hue={hue(session.handle)}>{session.handle.slice(0, 1).toUpperCase()}</span>
							<span class="name">{session.handle}</span>
						{:else}
							<span class="avatar empty" aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="12" cy="8" r="4" /><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6" /></svg></span>
							<span class="name">{t('nav.chooseHandle')}</span>
						{/if}
						{#if session.mode === 'dev'}<span class="dev" title={t('layout.devTitle')}>dev</span>{/if}
						<svg class="chev" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
					</button>
					{#if accountOpen}
						<div class="menu" role="menu">
							{#if session.mode === 'dev'}
								<form class="identity" onsubmit={(e) => { e.preventDefault(); setHandle(draft); accountOpen = false; }}>
									<label for="handle">{t('layout.actingAs')}</label>
									<div class="row">
										<input id="handle" bind:value={draft} placeholder={t('layout.handlePlaceholder')} pattern="[a-z0-9][a-z0-9_-]{'{1,31}'}" />
										<button type="submit">{t('layout.switch')}</button>
									</div>
									<p class="hint">{t('layout.devTitle')}</p>
								</form>
							{:else if session.user}
								<p class="signed">{t('layout.signedIn')} · <strong>{session.user.handle}</strong></p>
							{/if}
							{#if session.handle}
								<a role="menuitem" href={`/users/${session.handle}`} onclick={() => (accountOpen = false)}>{t('profile.mine')}</a>
								<a role="menuitem" href="/accepted" onclick={() => (accountOpen = false)}>{t('accept.title')}</a>
								<a role="menuitem" href="/groups" onclick={() => (accountOpen = false)}>{t('nav.myGroups')}</a>
								<a role="menuitem" href="/llm" onclick={() => (accountOpen = false)}>{t('llm.keys')}</a>
								<a role="menuitem" href="/settings" onclick={() => (accountOpen = false)}>{t('settings.title')}</a>
							{/if}
							{#if session.mode === 'oidc' && session.user}
								<button role="menuitem" class="out" onclick={logout}>{t('layout.signOut')}</button>
							{/if}
						</div>
					{/if}
				</div>
			{:else}
				<span class="who-sk sk" aria-hidden="true"></span>
			{/if}

			<button class="burger" aria-expanded={menuOpen} aria-controls="main-links" aria-label={t('nav.menu')} onclick={() => (menuOpen = !menuOpen)}>
				<svg viewBox="0 0 24 24" aria-hidden="true">{#if menuOpen}<path d="M6 6l12 12M18 6 6 18" />{:else}<path d="M4 7h16M4 12h16M4 17h16" />{/if}</svg>
			</button>
		</div>
	</nav>
</header>

<main class="wrap">
	{#if session.stale}
		<p class="notice small" role="alert">{t(session.stale === 'api' ? 'layout.oldApi' : 'layout.oldPage')}
			{#if session.stale === 'page'}<button onclick={() => location.reload()}>{t('layout.reload')}</button>{/if}</p>
	{/if}
	{#if loginProblem === 'failed'}
		<p class="notice small" role="alert">{t('layout.loginFailed')}</p>
	{:else if loginProblem === 'unavailable'}
		<p class="notice small" role="alert">{t('layout.loginUnavailable')}</p>
	{/if}
	{#if session.mode === 'dev' && !session.handle}
		<p class="notice small">{t('layout.readOnlyDev')}</p>
	{:else if session.mode === 'oidc' && !session.user}
		<p class="notice small">{t('layout.guest')} <a href={loginHref()} data-sveltekit-reload>{t('layout.signInToContribute')}</a></p>
	{/if}
	{@render children()}
</main>

<style>
	.top {
		position: sticky; top: 0; z-index: 15;
		background: color-mix(in srgb, var(--paper) 86%, transparent);
		backdrop-filter: saturate(1.4) blur(12px); -webkit-backdrop-filter: saturate(1.4) blur(12px);
		border-bottom: 1px solid color-mix(in srgb, var(--rule) 80%, transparent);
	}
	.bar { max-width: 1200px; margin: 0 auto; padding: 0 16px; height: 60px; display: flex; align-items: center; gap: 1.5rem; }

	.brand { display: inline-flex; align-items: center; gap: .55rem; text-decoration: none; color: var(--ink); flex: none; }
	.mark { width: 30px; height: 30px; }
	.mark rect { fill: var(--ink); }
	.mark path { fill: none; stroke: var(--paper); stroke-width: 2; stroke-linejoin: round; opacity: .55; }
	.mark circle { fill: var(--paper); }
	.word { font-size: 1.35rem; font-weight: 800; letter-spacing: -.02em; }

	.links { display: flex; align-items: center; gap: .25rem; list-style: none; margin: 0; padding: 0; }
	.search {
		flex: 1; max-width: 22rem; margin-left: auto; display: flex; align-items: center; gap: .45rem; height: 36px; padding: 0 .6rem;
		border-radius: 10px; background: color-mix(in srgb, var(--ink) 5%, transparent); border: 1px solid transparent; container-type: inline-size;
	}
	@container (max-width: 9rem) { .search kbd { display: none; } } /* where the names of the pages are long */
	.search:focus-within { background: var(--surface); border-color: var(--accent); box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 15%, transparent); }
	.search svg, .search-icon svg { width: 17px; height: 17px; flex: none; fill: none; stroke: var(--ink-3); stroke-width: 2; stroke-linecap: round; }
	.search input { flex: 1; min-width: 0; border: none; outline: none; background: transparent; padding: 0; font-size: .9rem; box-shadow: none; }
	.search input:focus-visible { outline: none; }
	.search kbd { flex: none; white-space: nowrap; font-family: var(--sans); font-size: .68rem; color: var(--ink-3); border: 1px solid var(--rule); border-radius: 5px; padding: 0 .3rem; background: var(--surface); }
	.search-icon { display: none; width: 38px; height: 38px; place-items: center; border-radius: 10px; }
	.links a {
		display: block; padding: .4rem .8rem; border-radius: 999px; text-decoration: none;
		font-size: .92rem; font-weight: 550; color: var(--ink-2); transition: background .15s, color .15s;
	}
	.links a:hover { background: color-mix(in srgb, var(--ink) 6%, transparent); color: var(--ink); }
	.links a.active { color: var(--ink); font-weight: 700; text-decoration: underline; text-decoration-thickness: 3px; text-underline-offset: 7px; }

	.tools { display: flex; align-items: center; gap: .5rem; }
	.lang { position: relative; display: inline-flex; border-radius: 10px; background: color-mix(in srgb, var(--ink) 6%, transparent); }
	.lang:hover { background: color-mix(in srgb, var(--ink) 11%, transparent); }
	.lang:focus-within { outline: 3px solid var(--accent); outline-offset: 2px; }
	.lang select { position: absolute; inset: 0; width: 100%; height: 100%; min-height: 0; padding: 0; opacity: 0; cursor: pointer; }
	.lang span { display: inline-flex; align-items: center; gap: .15rem; height: 38px; padding: 0 .4rem 0 .6rem; font-size: .8rem; font-weight: 700; letter-spacing: .03em; color: var(--ink); pointer-events: none; }
	.lang .chev { display: block; }

	.theme { display: inline-flex; align-items: center; gap: .45rem; height: 38px; padding: 0 .8rem; border-color: var(--field); background: transparent; font-weight: 600; white-space: nowrap; }
	.theme svg { width: 18px; height: 18px; flex: none; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }

	.signin { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); border-radius: 999px; padding: .4rem 1rem; font-weight: 600; text-decoration: none; }

	.account { position: relative; }
	.who {
		display: inline-flex; align-items: center; gap: .45rem; height: 38px; padding: 0 .55rem 0 .25rem;
		border: 1px solid var(--rule); border-radius: 999px; background: var(--surface); font-size: .88rem; font-weight: 600; color: var(--ink);
	}
	.who-sk { width: 9rem; height: 38px; border-radius: 999px; }
	.who:hover { border-color: color-mix(in srgb, var(--accent) 45%, var(--rule)); }
	.avatar {
		width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; font-size: .82rem; font-weight: 700;
		background: hsl(var(--hue) 55% 88%); color: hsl(var(--hue) 50% 28%);
	}
	:global(:root[data-theme='dark']) .avatar { background: hsl(var(--hue) 35% 28%); color: hsl(var(--hue) 60% 85%); }
	.avatar.empty { background: color-mix(in srgb, var(--ink) 8%, transparent); color: var(--ink-3); }
	.avatar svg { width: 17px; height: 17px; fill: none; stroke: currentColor; stroke-width: 1.8; }
	.name { max-width: 9rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.dev { font-size: .62rem; font-weight: 800; text-transform: uppercase; letter-spacing: .06em; padding: .05rem .35rem; border-radius: 4px;
		background: color-mix(in srgb, var(--warn) 16%, transparent); color: var(--warn); }
	.chev { width: 15px; height: 15px; fill: none; stroke: var(--ink-3); stroke-width: 2; }

	.menu {
		position: absolute; right: 0; top: calc(100% + 8px); z-index: 40; width: 17rem; padding: .5rem;
		background: var(--surface); border: 1px solid var(--rule); border-radius: 12px; box-shadow: 0 8px 30px rgb(0 0 0 / .14);
		display: grid; gap: .15rem;
	}
	.menu > a, .menu > button { display: block; width: 100%; text-align: left; padding: .5rem .6rem; border: none; border-radius: 8px;
		background: none; color: var(--ink); text-decoration: none; font-size: .9rem; }
	.menu > a:hover, .menu > button:hover { background: color-mix(in srgb, var(--accent) 8%, transparent); }
	.menu .out { color: var(--attack); }
	.identity { padding: .35rem .4rem .6rem; border-bottom: 1px solid var(--rule); margin-bottom: .25rem; }
	.identity label { display: block; font-size: .72rem; font-weight: 700; text-transform: uppercase; letter-spacing: .05em; color: var(--ink-3); margin-bottom: .35rem; }
	.identity .row { flex-wrap: nowrap; gap: .4rem; }
	.identity input { flex: 1; min-width: 0; }
	.hint { margin: .45rem 0 0; font-size: .75rem; color: var(--ink-3); }
	.signed { margin: .3rem .6rem .5rem; font-size: .85rem; color: var(--ink-3); }

	.burger { display: none; width: 38px; height: 38px; padding: 0; border: none; border-radius: 10px; background: transparent; place-items: center; color: var(--ink); }
	.burger svg { width: 22px; height: 22px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; }

	/* Only the icon where there is no room; the name stays for screen readers. */
	@media (max-width: 1180px) {
		.theme { width: 38px; padding: 0; justify-content: center; border-color: transparent; }
		.theme span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
		.search kbd { display: none; }
		.name { max-width: 5rem; }
	}
	@media (max-width: 1100px) {
		.name, .chev { display: none; }
		.who { padding: 0 .25rem; }
		.who-sk { width: 38px; }
	}
	@media (max-width: 1000px) {
		.bar { gap: .75rem; }
		.burger { display: grid; }
		.search { display: none; }
		.search-icon { display: grid; }
		.tools { margin-left: auto; }
		.links {
			display: none; position: absolute; left: 0; right: 0; top: 60px; flex-direction: column; align-items: stretch; gap: .15rem;
			padding: .6rem 16px 1rem; background: var(--surface); border-bottom: 1px solid var(--rule); box-shadow: 0 10px 24px rgb(0 0 0 / .08);
		}
		.links.open { display: flex; }
		.links a { border-radius: 10px; padding: .65rem .8rem; font-size: 1rem; }
	}
	@media (max-width: 440px) {
		.word, .dev { display: none; }
		.bar { gap: .5rem; }
		.tools { gap: .3rem; }
	}
	@media (max-width: 370px) { .search-icon { display: none; } .bar { gap: .25rem; } .tools { gap: .15rem; } }
</style>
