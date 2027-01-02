<script lang="ts">
	import { page } from '$app/state';
	import * as m from '#lib/paraglide/messages.js';

	let { data, children } = $props();

	let hasActiveFailures = $derived(data.brokenLinks.some((l) => !l.acknowledged));

	const pages = [
		{ href: '/settings/group', label: m.page_settings_group_general },
		{ href: '/settings/group/teams', label: m.page_profile_teams_heading },
		{ href: '/settings/group/equipment', label: m.page_browse_heading },
		{ href: '/settings/group/notifications', label: m.page_profile_notifs_heading }
	];
</script>

<nav class="flex flex-wrap gap-2 mb-6">
	{#each pages as item (item.href)}
		<a
			href={item.href}
			aria-current={page.url.pathname === item.href ? 'page' : undefined}
			class="px-3 py-1.5 text-sm rounded-full border {page.url.pathname === item.href ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-700 border-neutral-300 hover:border-blue-400'}"
		>
			{item.label()}
			{#if item.href === '/settings/group/equipment' && hasActiveFailures}
				<span class="inline-block w-2 h-2 ml-1 rounded-full bg-red-600" role="img" aria-label={m.page_profile_links_section()} title={m.page_profile_links_section()}></span>
			{/if}
		</a>
	{/each}
</nav>

{@render children()}
