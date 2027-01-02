<script lang="ts">
	import { invalidate } from '$app/navigation';
	import { createApiClient, type Team, type TeamNotifSettings } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import type { PageData } from './$types';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { accessAtLeast } from '#lib/user.ts';
	import { allBookingEvents, allIssueEvents, flash } from '#lib/settings.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	// Team management state
	let allTeams = $derived<Team[]>(data.teams);
	const accessLevels = ['view', 'book', 'trusted', 'manager'] as const;
	let editingTeamId = $state<string | null>(null);
	let editingTeamName = $state('');
	let selectedTeamId = $state<string | null>(null);
	let teamError = $state('');
	let showAddTeam = $state(false);
	let newTeam = $state({ name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' });

	function teamsByLevel(level: string) {
		return allTeams.filter((t) => t.access_level === level).sort((a, b) => {
			if (a.type !== b.type) return a.type === 'troop' ? -1 : 1;
			return a.name.localeCompare(b.name);
		});
	}

	async function changeTeamLevel(teamId: string, newLevel: string) {
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { access_level: newLevel });

			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
		} catch(e) {
			teamError = translateError(e);
		}
	}

	async function changeMembersCanBook(teamId: string, membersCanBook: boolean) {
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { members_can_book: membersCanBook });
			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
		} catch (e) { teamError = translateError(e); }
	}

	async function renameTeam(teamId: string) {
		if (!editingTeamName.trim()) return;
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { name: editingTeamName.trim() });
			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
			editingTeamId = null;
			// The user's own team names are shown elsewhere under /settings.
			await invalidate('app:user');
		} catch (e) { teamError = translateError(e); }
	}

	async function addTeam() {
		if (!newTeam.name.trim() || !newTeam.claim_id.trim()) return;
		teamError = '';
		try {
			const created = await api.createTeam({
				name: newTeam.name.trim(),
				type: newTeam.type,
				access_level: newTeam.access_level,
				claim_scope: newTeam.claim_scope,
				claim_id: newTeam.claim_id.trim()
			});
			allTeams = [...allTeams, created];
			newTeam = { name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' };
			showAddTeam = false;
		} catch (e) { teamError = translateError(e); }
	}

	async function deleteTeam(teamId: string, teamName: string) {
		if (!confirm(m.page_profile_delete_team_confirm({ teamName }))) return;
		teamError = '';
		try {
			await api.deleteTeam(teamId);
			allTeams = allTeams.filter((t) => t.id !== teamId);
			await invalidate('app:user');
		} catch(e) {
			teamError = translateError(e);
		}
	}

	// --- Team notification settings ---
	let teamNotifSettings = $state<TeamNotifSettings | null>(null);
	let teamNotifSaving = $state(false);
	let teamNotifMessage = $state('');
	let teamNotifError = $state(false);

	$effect(() => {
		if (selectedTeamId) {
			teamNotifSettings = null;

			api.getTeamNotificationSettings(selectedTeamId).then((s) => {
				teamNotifSettings = s;
			}).catch(() => {});
		} else {
			teamNotifSettings = null;
		}
	});

	async function saveTeamNotifSettings(patch: Partial<Pick<TeamNotifSettings, 'notification_email' | 'notification_prefs' | 'gruppkanal_channels'>>) {
		if (!selectedTeamId) return;
		teamNotifSaving = true;
		try {
			await api.updateTeamNotificationSettings(selectedTeamId, patch);
			teamNotifSettings = { ...teamNotifSettings!, ...patch };
			teamNotifError = false;
			flash((v) => teamNotifMessage = v, m.common_saved());
		} catch(e: any) {
			teamNotifError = true;
			teamNotifMessage = m.page_profile_error_prefix() + translateError(e);
		} finally {
			teamNotifSaving = false;
		}
	}
</script>

<!-- Teams -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_teams_heading()}</h3>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_teams_help()}</p>
	{#if teamError}
	<div class="bg-red-50 border border-red-200 rounded p-2 mb-2 text-red-800 text-sm">{teamError}</div>
	{/if}
	<div class="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-3">
		{#each accessLevels as level}
			{@const teams = teamsByLevel(level)}
			<div class="border rounded-lg">
			<div class="px-3 py-1.5 bg-neutral-50 rounded-t-lg border-b">
					<span class="text-sm font-medium">{msg(`team_access_${level}`) ?? level}</span>
					<span class="text-xs text-neutral-400 ml-1">({teams.length})</span>
				</div>
				<div class="p-1.5 space-y-0.5 min-h-[48px]">
					{#each teams as team, i (team.id)}
						{#if i > 0 && team.type !== teams[i - 1].type}
							<div class="border-t my-1"></div>
						{/if}
						<button
							onclick={() => selectedTeamId = selectedTeamId === team.id ? null : team.id}
							class="w-full text-left px-2 py-1 rounded text-sm flex items-center gap-1.5 hover:bg-neutral-50"
							class:bg-blue-50={selectedTeamId === team.id}
							class:ring-1={selectedTeamId === team.id}
							class:ring-blue-300={selectedTeamId === team.id}
						>
							<span class="truncate flex-1">{team.name}</span>
							<span class="text-[10px] text-neutral-400 shrink-0">{msg(`team_type_${team.type}`) ?? team.type}</span>
						</button>
					{/each}
					{#if teams.length === 0}
						<p class="text-xs text-neutral-400 italic px-2 py-1">{m.page_profile_teams_empty()}</p>
					{/if}
				</div>
			</div>
		{/each}
	</div>

	<!-- Selected team controls -->
	{#if selectedTeamId}
		{@const team = allTeams.find((t) => t.id === selectedTeamId)}
		{#if team}
		<div class="border rounded-lg p-3 mb-3 bg-blue-50/50 space-y-2">
				<div class="flex flex-wrap items-center gap-2">
					{#if editingTeamId === team.id}
						<input
							type="text"
							bind:value={editingTeamName}
						onkeydown={(e) => { if (e.key === 'Enter') renameTeam(team.id); if (e.key === 'Escape') editingTeamId = null; }}
							class="border rounded px-2 py-1 text-sm flex-1 min-w-[150px]"
						/>
					<button onclick={() => renameTeam(team.id)} class="text-sm text-blue-700 underline">{m.btn_save()}</button>
					<button onclick={() => editingTeamId = null} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
					{:else}
						<span class="font-medium text-sm">{team.name}</span>
						<span class="text-xs text-neutral-400">{msg(`team_type_${team.type}`) ?? team.type}</span>
						{#if team.claim_mappings?.length > 0}
						<span class="text-xs text-neutral-400">— {team.claim_mappings[0].claim_scope}:{team.claim_mappings[0].claim_id}</span>
						{/if}
					{/if}
				</div>
				{#if editingTeamId !== team.id}
					<div class="flex flex-wrap items-center gap-2">
						<label class="flex items-center gap-1.5 text-sm">
							<span class="text-neutral-600">{m.page_profile_access_level_label()}</span>
							<select
								value={team.access_level}
								onchange={(e) => changeTeamLevel(team.id, e.currentTarget.value)}
								class="border rounded px-2 py-1 text-sm"
								aria-label={m.page_profile_change_access_aria()}
							>
								{#each accessLevels as l}
									<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
								{/each}
							</select>
						</label>
						{#if team.type === 'troop' && accessAtLeast(team.access_level, 'book')}
							<label class="flex items-center gap-1.5 text-sm">
								<span class="text-neutral-600">{m.page_profile_who_can_book_label()}</span>
								<select
									value={team.members_can_book ? 'members' : 'leaders'}
									onchange={(e) => changeMembersCanBook(team.id, e.currentTarget.value === 'members')}
									class="border rounded px-2 py-1 text-sm"
								>
									<option value="leaders">{m.page_profile_who_can_book_leaders()}</option>
									<option value="members">{m.page_profile_who_can_book_members()}</option>
								</select>
							</label>
						{/if}
					<button onclick={() => { editingTeamId = team.id; editingTeamName = team.name; }} class="text-sm text-blue-700 underline">{m.page_profile_btn_rename()}</button>
					<button onclick={() => deleteTeam(team.id, team.name)} class="text-sm text-red-600 underline">{m.btn_delete()}</button>
					</div>
					{#if team.type === 'troop' && accessAtLeast(team.access_level, 'book')}
						<p class="text-xs text-neutral-500">{m.page_profile_who_can_book_help()}</p>
					{/if}
				{/if}

				<!-- Team notification settings -->
				{#if editingTeamId !== team.id}
					<div class="border-t pt-3 mt-1">
						<h4 class="text-sm font-medium mb-2">{m.page_profile_team_notif_heading()}</h4>
						<DemoLock demo={data.demo}>
						{#if teamNotifSettings}
							{#if teamNotifMessage}
							<p class="text-sm mb-2 {teamNotifError ? 'text-red-600' : 'text-green-600'}">{teamNotifMessage}</p>
							{/if}
							<div class="space-y-3">
								<label class="flex flex-col gap-0.5">
									<span class="text-xs text-neutral-500">{m.page_profile_team_notif_broadcast_email()}</span>
									<div class="flex gap-2">
										<input
											type="email"
											value={teamNotifSettings.notification_email}
										oninput={(e) => { teamNotifSettings = { ...teamNotifSettings!, notification_email: e.currentTarget.value }; }}
											placeholder="team@example.com"
											class="border rounded px-2 py-1 text-sm w-full max-w-sm"
										/>
										<button
											onclick={() => saveTeamNotifSettings({ notification_email: teamNotifSettings!.notification_email })}
											disabled={teamNotifSaving}
											class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
										>{m.btn_save()}</button>
									</div>
									<span class="text-xs text-neutral-400">{m.page_profile_team_notif_broadcast_email_help()}</span>
								</label>

								<div>
									<p class="text-xs text-neutral-500 mb-1.5">{m.page_profile_team_notif_prefs_help()}</p>
									<table class="w-full text-sm border-collapse">
										<thead>
											<tr>
											<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
											<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap text-xs">{m.page_profile_teams_notif_col_gruppkanal()}</th>
											</tr>
										</thead>
										<tbody>
											<tr>
											<td colspan="2" class="py-1 text-xs font-semibold text-neutral-400 uppercase tracking-wide">{m.page_profile_notifs_bookings_group()}</td>
											</tr>
											{#each allBookingEvents as row}
												<tr class="border-t border-neutral-100">
													<td class="py-1.5 pr-3 text-sm">{row.label()}</td>
													<td class="py-1.5 px-2 text-center">
														<input
															type="checkbox"
															checked={teamNotifSettings.notification_prefs[row.key]?.gruppkanal ?? true}
															onchange={(e) => {
																const prefs = { ...teamNotifSettings!.notification_prefs };
																prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
																saveTeamNotifSettings({ notification_prefs: prefs });
															}}
															class="h-4 w-4 accent-blue-700"
														/>
													</td>
												</tr>
											{/each}
											<tr>
											<td colspan="2" class="pt-2 pb-1 text-xs font-semibold text-neutral-400 uppercase tracking-wide">{m.page_profile_notifs_issues_group()}</td>
											</tr>
											{#each allIssueEvents as row}
												<tr class="border-t border-neutral-100">
													<td class="py-1.5 pr-3 text-sm">{row.label()}</td>
													<td class="py-1.5 px-2 text-center">
														<input
															type="checkbox"
															checked={teamNotifSettings.notification_prefs[row.key]?.gruppkanal ?? true}
															onchange={(e) => {
																const prefs = { ...teamNotifSettings!.notification_prefs };
																prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
																saveTeamNotifSettings({ notification_prefs: prefs });
															}}
															class="h-4 w-4 accent-blue-700"
														/>
													</td>
												</tr>
											{/each}
										</tbody>
									</table>
								</div>
							</div>
						{:else}
							<p class="text-xs text-neutral-400">{m.btn_loading()}</p>
						{/if}
						</DemoLock>
					</div>
				{/if}
			</div>
		{/if}
	{/if}

	{#if showAddTeam}
		<div class="border rounded-lg p-3 space-y-2 mb-2">
			<div class="flex flex-wrap gap-2">
				<label class="flex flex-col gap-0.5 flex-1 min-w-[150px]">
					<span class="text-xs text-neutral-500">{m.page_profile_team_name_label()}</span>
				<input type="text" bind:value={newTeam.name} placeholder={m.page_profile_team_name_placeholder()} class="border rounded px-2 py-1 text-sm" />
				</label>
				<label class="flex flex-col gap-0.5">
					<span class="text-xs text-neutral-500">{m.page_profile_team_type_label()}</span>
				<select bind:value={newTeam.type} class="border rounded px-2 py-1 text-sm">
						<option value="troop">{m.page_profile_team_type_troop()}</option>
						<option value="role">{m.page_profile_team_type_role()}</option>
					</select>
				</label>
				<label class="flex flex-col gap-0.5">
					<span class="text-xs text-neutral-500">Åtkomstnivå</span>
				<select bind:value={newTeam.access_level} class="border rounded px-2 py-1 text-sm">
						{#each accessLevels as l}
							<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
						{/each}
					</select>
				</label>
			</div>
			<div class="flex flex-wrap gap-2">
				<label class="flex flex-col gap-0.5">
					<span class="text-xs text-neutral-500">{m.page_profile_scoutnet_id()}</span>
				<select bind:value={newTeam.claim_scope} class="border rounded px-2 py-1 text-sm">
						<option value="troop">{m.page_profile_team_type_troop()}</option>
						<option value="group">{m.page_profile_team_type_group_role()}</option>
					</select>
				</label>
				<label class="flex flex-col gap-0.5 flex-1 min-w-[100px]">
				<span class="text-xs text-neutral-500">{newTeam.claim_scope === 'troop' ? m.page_profile_troop_id() : m.page_profile_role_name()} <span class="text-neutral-400">{m.page_profile_from_scoutnet()}</span></span>
				<input type="text" bind:value={newTeam.claim_id} required placeholder={newTeam.claim_scope === 'troop' ? 'T.ex. 17443' : 'T.ex. it_manager'} class="border rounded px-2 py-1 text-sm" />
				</label>
			</div>
			<p class="text-xs text-neutral-400">{m.page_profile_scoutnet_id_help()}</p>
			<div class="flex gap-2">
			<button onclick={addTeam} class="text-sm bg-blue-700 text-white px-3 py-1 rounded">{m.btn_add()}</button>
			<button onclick={() => showAddTeam = false} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
			</div>
		</div>
	{:else}
	<button onclick={() => showAddTeam = true} class="text-sm text-blue-700 underline">{m.page_profile_btn_add_team()}</button>
	{/if}
</section>
