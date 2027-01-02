<script lang="ts">
	import { untrack } from 'svelte';
	import { goto, invalidate } from '$app/navigation';
	import { page } from '$app/state';
	import { createApiClient, type TeamNotifSettings } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import type { PageData } from './$types';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { roleTeams as roleTeamsOf, teamTabEvents } from '#lib/settings.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	let roleTeams = $derived(roleTeamsOf(data.user));

	// The selected team lives in the URL; a missing or unknown id means the first team.
	let selectedUserTeamId = $derived.by(() => {
		const requested = page.url.searchParams.get('team');
		return (roleTeams.find((t) => t.team_id === requested) ?? roleTeams[0])?.team_id ?? null;
	});

	$effect(() => {
		const teamId = selectedUserTeamId;
		if (!teamId) return;
		untrack(() => {
			selectUserTeam(teamId, roleTeams.find((t) => t.team_id === teamId)!.team_name);
		});
	});

	let userTeamSettings = $state<TeamNotifSettings | null>(null);
	let userTeamSettingsLoading = $state(false);
	let userTeamSettingsError = $state('');
	let userTeamNameEdit = $state('');
	let userTeamNameSaving = $state(false);
	let userTeamNameMessage = $state('');
	let userTeamNotifSaving = $state(false);

	async function selectUserTeam(teamId: string, teamName: string) {
		userTeamNameEdit = teamName;
		userTeamSettings = null;
		userTeamSettingsError = '';
		userTeamSettingsLoading = true;
		memberEmailEditing = false;
		memberEmailPending = '';
		memberGchatEditing = false;
		memberGchatPending = '';
		memberGchatStatus = null;
		memberGchatError = '';
		memberGchatLoaded = false;
		memberGchatConfigured = false;
		memberGchatSpaces = [];
		try {
			userTeamSettings = await api.getTeamNotificationSettings(teamId);
			if (data.groupSettings?.gchat_configured && !memberGchatLoaded) {
				try {
					memberGchatSpaces = await api.listGchatSpaces();
					memberGchatConfigured = true;
				} catch { /* gchat not accessible */ }
				memberGchatLoaded = true;
			}
		} catch {
			userTeamSettingsError = 'Kunde inte ladda avdelningsinställningar.';
		} finally {
			userTeamSettingsLoading = false;
		}
	}

	async function saveUserTeamName() {
		if (!selectedUserTeamId || !userTeamNameEdit.trim()) return;
		userTeamNameSaving = true;
		userTeamNameMessage = '';
		try {
			await api.updateTeamName(selectedUserTeamId, userTeamNameEdit.trim());
			userTeamNameMessage = 'Sparat!';
			// The team pills come from the user, so reload it. A rename can reorder the
			// teams: pin the selection in the URL first.
			if (!page.url.searchParams.has('team')) {
				await goto(`/settings/team?team=${selectedUserTeamId}`, { replace: true, reset: false });
			}
			await invalidate('app:user');
			setTimeout(() => userTeamNameMessage = '', 3000);
		} catch (e) {
			userTeamNameMessage = translateError(e);
		} finally {
			userTeamNameSaving = false;
		}
	}

	async function saveUserTeamNotifSettings(patch: Parameters<typeof api.updateTeamNotificationSettings>[1]) {
		if (!selectedUserTeamId) return;
		userTeamNotifSaving = true;
		try {
			await api.updateTeamNotificationSettings(selectedUserTeamId, patch);
			userTeamSettings = await api.getTeamNotificationSettings(selectedUserTeamId);
		} catch { /* ignore */ } finally {
			userTeamNotifSaving = false;
		}
	}

	let memberEmailEditing = $state(false);
	let memberEmailPending = $state('');
	let memberEmailSaving = $state(false);

	let memberGchatSpaces = $state<import('#lib/api/client.ts').GChatSpace[]>([]);
	let memberGchatLoaded = $state(false);
	let memberGchatConfigured = $state(false);
	let memberGchatEditing = $state(false);
	let memberGchatPending = $state('');
	let memberGchatSaving = $state(false);
	let memberGchatStatus = $state<'success' | 'error' | null>(null);
	let memberGchatError = $state('');

	async function openMemberGchatEditor(initialPending = '') {
		memberGchatEditing = true;
		memberGchatPending = initialPending;
		memberGchatStatus = null;
		memberGchatError = '';
		if (memberGchatLoaded) return;
		try {
			memberGchatSpaces = await api.listGchatSpaces();
			memberGchatConfigured = true;
		} catch { /* gchat not configured for this group */ }
		memberGchatLoaded = true;
	}

	async function linkMemberGchatSpace() {
		if (!selectedUserTeamId) return;
		memberGchatSaving = true;
		memberGchatStatus = null;
		memberGchatError = '';
		try {
			if (memberGchatPending) {
				await api.setTeamGchatSpace(selectedUserTeamId, memberGchatPending);
			} else {
				await api.clearTeamGchatSpace(selectedUserTeamId);
			}
			userTeamSettings = await api.getTeamNotificationSettings(selectedUserTeamId);
			memberGchatStatus = 'success';
			memberGchatPending = '';
			memberGchatEditing = false;
		} catch (e) {
			memberGchatStatus = 'error';
			memberGchatError = e instanceof Error ? e.message : String(e);
		} finally {
			memberGchatSaving = false;
		}
	}
</script>

{#if roleTeams.length === 0}
	<p class="text-sm text-neutral-500">{m.page_profile_teams_no_teams()}</p>
{:else}
	<!-- Team picker -->
	<div class="flex flex-wrap gap-2 mb-6">
		{#each roleTeams as membership}
			<a
				href="/settings/team?team={membership.team_id}"
				data-sveltekit-reset="false"
				aria-current={selectedUserTeamId === membership.team_id ? 'page' : undefined}
			class="px-3 py-1.5 text-sm rounded-full border {selectedUserTeamId === membership.team_id ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-700 border-neutral-300 hover:border-blue-400'}"
			>
				{membership.team_name}
			<span class="ml-1 opacity-60 text-xs">{membership.team_type === 'troop' ? m.team_type_troop() : m.team_type_role()}</span>
			</a>
		{/each}
	</div>

	{#if selectedUserTeamId}
		{@const selectedMembership = roleTeams.find((t) => t.team_id === selectedUserTeamId)}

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
						bind:value={userTeamNameEdit}
						class="border rounded px-2 py-1 text-sm w-full max-w-xs"
					/>
					<button
						onclick={saveUserTeamName}
						disabled={userTeamNameSaving}
						class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
				>{userTeamNameSaving ? m.btn_saving() : m.btn_save()}</button>
					{#if userTeamNameMessage}
						<span class="text-sm text-green-600">{userTeamNameMessage}</span>
					{/if}
				</div>
			</div>

			<!-- Notification settings -->
			<div class="p-4">
				<DemoLock demo={data.demo}>
				<div class="flex items-center justify-between mb-3">
					<h3 class="text-sm font-semibold text-neutral-700">{m.page_profile_teams_notif_heading()}</h3>
					<button
						onclick={() => saveUserTeamNotifSettings({ notification_prefs: {}, gruppkanal_channels: null })}
						class="text-xs text-neutral-400 hover:text-red-600"
					>{m.page_profile_teams_notif_reset()}</button>
				</div>

				{#if userTeamSettingsLoading}
					<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
				{:else if userTeamSettingsError}
					<p class="text-sm text-red-600">{userTeamSettingsError}</p>
				{:else if userTeamSettings}
					{@const effectiveGruppkanal = userTeamSettings.gruppkanal_channels ?? userTeamSettings.default_gruppkanal_channels}
					{@const hasGroupEmail = !!userTeamSettings.notification_email}
					{@const hasGChat = !!userTeamSettings.gchat_space_id}
					{@const availableChannels = [
						...hasGroupEmail ? ['email'] : [],
						...hasGChat ? ['gchat'] : []
					]}

					<!-- Gruppkanal composition -->
					<div class="mb-5">
						<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_gruppkanal_heading()}</h4>
						<p class="text-xs text-neutral-400 mb-3">{m.page_profile_teams_gruppkanal_help()}</p>

						{#if availableChannels.length === 0}
							<p class="text-sm text-neutral-400 italic">{m.page_profile_teams_gruppkanal_no_channels()}</p>
						{:else}
							{#each availableChannels as ch}
								{@const checked = effectiveGruppkanal.includes(ch)}
							<label class="flex items-center gap-2 mb-1 cursor-pointer">
									<input
										type="checkbox"
										checked={checked}
										onchange={(e) => {
											const current = userTeamSettings!.gruppkanal_channels ?? [...userTeamSettings!.default_gruppkanal_channels];
											const updated = e.currentTarget.checked ? [...current, ch] : current.filter((c) => c !== ch);

											saveUserTeamNotifSettings({ gruppkanal_channels: updated });
										}}
										class="h-4 w-4 accent-blue-700"
									/>
									<span class="text-sm text-neutral-700">
									{ch === 'email' ? m.page_profile_teams_gruppkanal_channel_email() : m.page_profile_teams_gruppkanal_channel_gchat()}
										{#if ch === 'email' && userTeamSettings.notification_email}
											<span class="text-neutral-400 text-xs ml-1">({userTeamSettings.notification_email})</span>
										{/if}
									</span>
								</label>
							{/each}
						{/if}
					</div>

					<!-- Per-event table: context-aware personal email toggle + Gruppkanal checkbox -->
					{@const tabEvents = teamTabEvents(selectedMembership?.access_level ?? 'book')}
					{@const showGruppkanalCol = effectiveGruppkanal.some((ch) => availableChannels.includes(ch))}
					<div class="mb-3">
						<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_notif_col_personal()}</h4>
					<p class="text-xs text-neutral-400">{showGruppkanalCol ? m.page_profile_teams_notif_per_event_desc_with_channel() : m.page_profile_teams_notif_per_event_desc_no_channel()}</p>
					</div>
					<table class="w-full text-sm border-collapse">
						<thead>
							<tr>
							<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
							<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_personal()}</th>
								{#if showGruppkanalCol}
								<th class="text-center py-1 px-3 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_gruppkanal()}</th>
								{/if}
							</tr>
						</thead>
						<tbody>
							{#each tabEvents as row}
								{@const ep = userTeamSettings.notification_prefs?.[row.key]}
								{@const policy = ep?.personal_email_policy ?? ''}
								{@const grEnabled = ep?.gruppkanal ?? null}
								<tr class="border-t border-neutral-100">
									<td class="py-2 pr-3">{row.label()}</td>
									<!-- Personal email: off → "never"; on without Gruppkanal → omit (default sends); on with Gruppkanal → "always" -->
									<td class="py-2 px-2 text-center">
										{#if row.key === 'booking_rejected'}
											<span class="text-neutral-400">–</span>
										{:else}
											<input
											type="checkbox"
											checked={showGruppkanalCol ? policy === 'always' : policy !== 'never'}
											onchange={(e) => {
												const prefs = { ...userTeamSettings!.notification_prefs };
												if (e.currentTarget.checked) {
													if (showGruppkanalCol) {
														prefs[row.key] = { ...prefs[row.key] ?? {}, personal_email_policy: 'always' };
													} else {
														const { personal_email_policy: _, ...rest } = prefs[row.key] ?? {};
														prefs[row.key] = Object.keys(rest).length ? rest : undefined as any;
													}
												} else {
													if (showGruppkanalCol) {
														const { personal_email_policy: _, ...rest } = prefs[row.key] ?? {};
														prefs[row.key] = Object.keys(rest).length ? rest : undefined as any;
													} else {
														prefs[row.key] = { ...prefs[row.key] ?? {}, personal_email_policy: 'never' };
													}
												}
												saveUserTeamNotifSettings({ notification_prefs: prefs });
											}}
											class="h-4 w-4 accent-blue-700"
										/>
										{/if}
									</td>
									<!-- Gruppkanal checkbox: only when channels available -->
									{#if showGruppkanalCol}
										<td class="py-2 px-3 text-center">
											<input
												type="checkbox"
												checked={grEnabled ?? true}
												onchange={(e) => {
													const prefs = { ...userTeamSettings!.notification_prefs };
													prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
													saveUserTeamNotifSettings({ notification_prefs: prefs });
												}}
												class="h-4 w-4 accent-blue-700"
											/>
										</td>
									{/if}
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
				</DemoLock>
			</div>

			<!-- Integrations -->
			<div class="p-4">
			<h3 class="text-sm font-semibold text-neutral-700 mb-2">{m.page_profile_teams_integrations_heading()}</h3>
				{#if userTeamSettings}
					<div class="text-sm text-neutral-600 space-y-2">
						<div>
							<span class="text-neutral-400 block mb-1">{m.page_profile_teams_notif_email_edit_label()}:</span>
							{#if memberEmailEditing}
								<div class="flex gap-2 items-center">
									<input
										type="email"
										bind:value={memberEmailPending}
										placeholder="avdelning@example.com"
										class="border rounded px-2 py-1 text-sm flex-1 max-w-xs"
									/>
									<button
										onclick={async () => {
											memberEmailSaving = true;
											await saveUserTeamNotifSettings({ notification_email: memberEmailPending });
											memberEmailEditing = false;
											memberEmailSaving = false;
										}}
										disabled={memberEmailSaving}
										class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
									>{m.btn_save()}</button>
								<button onclick={() => memberEmailEditing = false} class="text-xs text-neutral-500 hover:underline">{m.btn_cancel()}</button>
								</div>
							{:else}
								<span>{userTeamSettings.notification_email || '–'}</span>
								<button
								onclick={() => { memberEmailPending = userTeamSettings?.notification_email ?? ''; memberEmailEditing = true; }}
									disabled={data.demo}
									class="text-xs text-blue-700 ml-2 hover:underline disabled:opacity-40 disabled:cursor-not-allowed"
								>{m.btn_edit()}</button>
							{/if}
						</div>
						<div>
							<span class="text-neutral-400 block mb-1">{m.page_profile_teams_gchat_space_label()}:</span>
							{#if !memberGchatEditing}
								<!-- Read-only view — immediate, no loading -->
								{#if userTeamSettings.gchat_space_id}
									{@const spaceId = userTeamSettings.gchat_space_id}
									{@const linkedSpace = memberGchatSpaces.find((s) => s.name === spaceId)}
									{@const spaceRawId = spaceId.replace(/^spaces\//, '')}
									{#if linkedSpace}
									<a href="https://mail.google.com/mail/u/0/#chat/space/{spaceRawId}" target="_blank" rel="noopener noreferrer" class="text-sm font-medium text-blue-700 hover:underline">{linkedSpace.displayName}</a>
										<p class="text-xs text-neutral-400">{spaceId}</p>
									{:else}
										<p class="text-sm font-medium">{spaceId}</p>
									{/if}
								<button onclick={() => openMemberGchatEditor(spaceId)} disabled={data.demo} class="text-xs text-blue-700 mt-1 hover:underline disabled:opacity-40 disabled:cursor-not-allowed">{m.page_profile_gchat_change_space()}</button>
								{:else}
									<p class="text-sm text-neutral-500">{m.page_profile_teams_gchat_space_none()}</p>
								<button onclick={() => openMemberGchatEditor()} disabled={data.demo} class="text-xs text-blue-700 mt-1 hover:underline disabled:opacity-40 disabled:cursor-not-allowed">{m.page_profile_gchat_link_btn()}</button>
								{/if}
							{:else}
								<!-- Editor — loads spaces lazily -->
								{#if !memberGchatLoaded}
									<p class="text-xs text-neutral-400">{m.btn_loading()}</p>
								{:else if !memberGchatConfigured}
									<p class="text-xs text-neutral-400 mt-1">{m.page_profile_teams_gchat_space_self_help()}</p>
								<button onclick={() => memberGchatEditing = false} class="text-xs text-neutral-500 mt-1 hover:underline">{m.btn_cancel()}</button>
								{:else}
									{@const connectedSpace = memberGchatSpaces.find((s) => s.name === userTeamSettings?.gchat_space_id)}
									{#if connectedSpace && memberGchatPending === userTeamSettings?.gchat_space_id}
										<!-- Show friendly name once spaces loaded -->
									{/if}
									<div class="flex items-center gap-2">
									<select bind:value={memberGchatPending} disabled={memberGchatSaving} class="border rounded px-2 py-1 text-sm flex-1 max-w-xs disabled:opacity-50">
											<option value="">{m.page_profile_gchat_space_none_option()}</option>

											{#if memberGchatSpaces.some((s) => s.bot_is_member)}
												<optgroup
													label={m.page_profile_gchat_space_group_bot_member()}
												>
													{#each memberGchatSpaces.filter((s) => s.bot_is_member) as space}
														<option value={space.name}>{space.displayName}</option>
													{/each}
												</optgroup>
											{/if}

											{#if memberGchatSpaces.some((s) => s.can_auto_add && !s.bot_is_member)}
												<optgroup
													label={m.page_profile_gchat_space_group_auto_add()}
												>
													{#each memberGchatSpaces.filter((s) => s.can_auto_add && !s.bot_is_member) as space}
														<option value={space.name}>{space.displayName}</option>
													{/each}
												</optgroup>
											{/if}
										</select>

										<button
											onclick={linkMemberGchatSpace}
											disabled={memberGchatSaving || memberGchatPending === (userTeamSettings?.gchat_space_id ?? '')}
											class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
										>{m.page_profile_gchat_link_btn()}</button>

										<button
											onclick={() => {
												memberGchatEditing = false;
												memberGchatPending = '';
											}}
											class="text-xs text-neutral-500 hover:underline"
										>{m.btn_cancel()}</button>
									</div>
									<p class="text-xs text-neutral-400 mt-2">{m.page_profile_teams_gchat_space_self_help()}</p>
								{/if}
								{#if memberGchatStatus === 'error'}
								<p class="text-xs text-red-600 mt-1">{memberGchatError || m.page_profile_gchat_link_error()}</p>
								{/if}
							{/if}
						</div>
					</div>
				{/if}
			</div>

		</div>
	{/if}
{/if}
