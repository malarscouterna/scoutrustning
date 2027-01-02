<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import * as m from '#lib/paraglide/messages.js';
	import { canManagePackages, isManager } from '#lib/user.ts';
	import { roleTeams } from '#lib/settings.ts';

	let { data, children } = $props();
	let user = $derived(data.user);

	// The tabs lead back to the team and the group page that were open last.
	let teamHref = $state('/settings/team');
	let groupHref = $state('/settings/group');

	afterNavigate(() => {
		const { pathname, search } = page.url;
		if (pathname === '/settings/team') teamHref = pathname + search;
		else if (isActive('/settings/group')) groupHref = pathname;
	});

	function isActive(href: string): boolean {
		return page.url.pathname === href || page.url.pathname.startsWith(`${href}/`);
	}
</script>

{#if !user}
	<div class="max-w-5xl mx-auto px-4 py-8">
		<p class="text-neutral-500">{m.btn_loading()}</p>
	</div>
{:else}
	<div class="max-w-5xl mx-auto px-4 py-8">
		<h1 class="text-xl font-bold mb-1">{user.name}</h1>
		<p class="text-sm text-neutral-500 mb-4">{user.email}</p>

		<!-- Tabs -->
		<nav class="flex gap-2 mb-6 border-b">
			<a
				href="/settings/profile"
				aria-current={isActive('/settings/profile') ? 'page' : undefined}
				class="px-3 py-2 text-sm -mb-px {isActive('/settings/profile') ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
			>{m.page_profile_tab_profile()}</a>
			{#if roleTeams(user).length > 0}
				<a
					href={teamHref}
					aria-current={isActive('/settings/team') ? 'page' : undefined}
					class="px-3 py-2 text-sm -mb-px {isActive('/settings/team') ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.page_profile_tab_teams()}</a>
			{/if}
			{#if isManager(user)}
				<a
					href={groupHref}
					aria-current={isActive('/settings/group') ? 'page' : undefined}
					class="px-3 py-2 text-sm -mb-px {isActive('/settings/group') ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.page_profile_tab_group()}</a>
			{/if}
			{#if canManagePackages(user)}
				<a
					href="/settings/kit"
					aria-current={isActive('/settings/kit') ? 'page' : undefined}
					class="px-3 py-2 text-sm -mb-px {isActive('/settings/kit') ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.package_tab()}</a>
			{/if}
		</nav>

		{@render children()}
	</div>
{/if}
