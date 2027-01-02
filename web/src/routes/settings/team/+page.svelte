<script lang="ts">
	import { untrack } from 'svelte';
	import { goto, invalidate } from '$app/navigation';
	import { page } from '$app/state';
	import { createApiClient } from '#lib/api/client.ts';
	import TeamSettings from '#lib/components/settings/TeamSettings.svelte';
	import WhoCanBook from '#lib/components/settings/WhoCanBook.svelte';
	import type { PageData } from './$types';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { roleTeams as roleTeamsOf } from '#lib/settings.ts';
	import { accessAtLeast } from '#lib/user.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	let roleTeams = $derived(roleTeamsOf(data.user));

	// The selected team lives in the URL; a missing or unknown id means the first team.
	let selected = $derived(
		roleTeams.find((t) => t.team_id === page.url.searchParams.get('team')) ?? roleTeams[0]
	);
	let selectedId = $derived(selected?.team_id);

	let nameEdit = $state('');
	let nameSaving = $state(false);
	let nameStatus = $state<{ text: string; error: boolean } | null>(null);

	$effect(() => {
		if (!selectedId) return;
		untrack(() => {
			nameEdit = selected.team_name;
			nameStatus = null;
			bookingError = '';
		});
	});

	let bookingError = $state('');

	async function saveMembersCanBook(teamId: string, membersCanBook: boolean) {
		bookingError = '';
		try {
			await api.setTeamMembersCanBook(teamId, membersCanBook);
		} catch (e) {
			if (teamId === selectedId) bookingError = translateError(e);
			return false;
		}
		await invalidate('app:user');
		return true;
	}

	async function saveName() {
		const teamId = selectedId;
		if (!teamId || !nameEdit.trim()) return;
		nameSaving = true;
		nameStatus = null;
		try {
			await api.updateTeamName(teamId, nameEdit.trim());
			// The team pills come from the user, so reload it. A rename can reorder the
			// teams: pin the selection in the URL first.
			if (!page.url.searchParams.has('team')) {
				await goto(`/settings/team?team=${teamId}`, { replace: true, reset: false });
			}
			await invalidate('app:user');
			if (teamId === selectedId) nameStatus = { text: m.common_saved(), error: false };
			setTimeout(() => (nameStatus = null), 3000);
		} catch (e) {
			if (teamId === selectedId) nameStatus = { text: translateError(e), error: true };
		} finally {
			nameSaving = false;
		}
	}
</script>

<!-- Team picker -->
<div class="flex flex-wrap gap-2 mb-6">
	{#each roleTeams as membership (membership.team_id)}
		<a
			href="/settings/team?team={membership.team_id}"
			data-sveltekit-reset="false"
			aria-current={selectedId === membership.team_id ? 'page' : undefined}
			class="px-3 py-1.5 text-sm rounded-full border {selectedId === membership.team_id ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-700 border-neutral-300 hover:border-blue-400'}"
		>
			{membership.team_name}
			<span class="ml-1 opacity-60 text-xs">{membership.team_type === 'troop' ? m.team_type_troop() : m.team_type_role()}</span>
		</a>
	{/each}
</div>

{#if selected}
	<div class="border rounded-lg divide-y">
		<!-- Team name -->
		<div class="p-4">
			<label class="block" for="user-team-name">
				<span class="text-sm font-medium text-neutral-700 block mb-1">{m.page_profile_team_name_label()}</span>
			</label>
			<div class="flex gap-2 items-center">
				<input
					id="user-team-name"
					type="text"
					bind:value={nameEdit}
					class="border rounded px-2 py-1 text-sm w-full max-w-xs"
				/>
				<button
					onclick={saveName}
					disabled={nameSaving}
					class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
				>{nameSaving ? m.btn_saving() : m.btn_save()}</button>
				{#if nameStatus}
					<span class="text-sm {nameStatus.error ? 'text-red-600' : 'text-green-700'}">{nameStatus.text}</span>
				{/if}
			</div>
		</div>

		{#if selected.team_type === 'troop' && accessAtLeast(selected.access_level, 'book')}
			{@const teamId = selected.team_id}
			<div class="p-4">
				{#key teamId}
					<WhoCanBook
						membersCanBook={!!selected.members_can_book}
						onchoose={(value) => saveMembersCanBook(teamId, value)}
					/>
				{/key}
				<p class="text-xs text-neutral-500 mt-1">{m.page_profile_who_can_book_help()}</p>
				{#if bookingError}
					<p class="text-sm text-red-600 mt-1" role="alert">{bookingError}</p>
				{/if}
			</div>
		{/if}

		<div class="p-4">
			<TeamSettings
				team={{ id: selected.team_id, type: selected.team_type, access_level: selected.access_level }}
				demo={data.demo}
			/>
		</div>
	</div>
{/if}
