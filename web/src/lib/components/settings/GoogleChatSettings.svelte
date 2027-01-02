<script lang="ts">
	import { createApiClient, type GChatSpace, type GroupSettings } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		groupSettings: GroupSettings | null;
		demo?: boolean;
	}

	let { groupSettings = $bindable(), demo }: Props = $props();

	const api = createApiClient();

	// --- GChat group settings state ---
	let gchatKeyJson = $state('');
	let gchatAdminEmail = $state('');
	let gchatConnecting = $state(false);
	let gchatError = $state('');
	let gchatSpaces = $state<GChatSpace[]>([]);
	let gchatTeamMapperOpen = $state(false);
	let gchatTeams = $state<{ id: string; name: string; gchat_space_id: string }[]>([]);
	let gchatTeamSaving = $state<Record<string, boolean>>({});
	let gchatTeamPending = $state<Record<string, string>>({});
	let gchatTeamStatus = $state<Record<string, 'success' | 'error'>>({});
	let gchatTeamError = $state<Record<string, string>>({});

	async function connectGChat() {
		gchatConnecting = true;
		gchatError = '';
		try {
			const result = await api.uploadGchatKey(gchatKeyJson, gchatAdminEmail);
			gchatSpaces = result.spaces;
			gchatKeyJson = '';
			gchatAdminEmail = '';
			groupSettings = await api.getGroupSettings();
		} catch (e) {
			const detail = (e as { message?: string })?.message;
			gchatError = detail ? `${m.page_profile_gchat_error_connect()} (${detail})` : m.page_profile_gchat_error_connect();
		} finally {
			gchatConnecting = false;
		}
	}

	async function disconnectGChat() {
		if (!confirm(m.page_profile_gchat_disconnect_confirm())) return;
		try {
			await api.deleteGchatKey();
			groupSettings = await api.getGroupSettings();
			gchatSpaces = [];
			gchatTeamMapperOpen = false;
		} catch { /* ignore */ }
	}

	async function loadGchatSpaces() {
		try {
			gchatSpaces = await api.listGchatSpaces();
		} catch { /* ignore */ }
	}

	async function loadGchatTeams() {
		try {
			const teams = await api.listTeams();
			gchatTeams = teams.map((t) => ({
				id: t.id,
				name: t.name,
				gchat_space_id: t.gchat_space_id ?? ''
			}));
		} catch (e) { console.error('loadGchatTeams failed', e); }
	}

	async function linkGchatTeamSpace(teamId: string) {
		const spaceId = gchatTeamPending[teamId] ?? gchatTeams.find((t) => t.id === teamId)?.gchat_space_id ?? '';
		gchatTeamSaving = { ...gchatTeamSaving, [teamId]: true };
		gchatTeamStatus = { ...gchatTeamStatus, [teamId]: undefined as any };
		gchatTeamError = { ...gchatTeamError, [teamId]: '' };
		try {
			if (spaceId) {
				await api.setTeamGchatSpace(teamId, spaceId);
			} else {
				await api.clearTeamGchatSpace(teamId);
			}
			await loadGchatTeams();
			gchatTeamStatus = { ...gchatTeamStatus, [teamId]: 'success' };
		} catch (e) {
			gchatTeamStatus = { ...gchatTeamStatus, [teamId]: 'error' };
			gchatTeamError = { ...gchatTeamError, [teamId]: e instanceof Error ? e.message : String(e) };
		} finally {
			gchatTeamSaving = { ...gchatTeamSaving, [teamId]: false };
		}
	}

	$effect(() => {
		if (groupSettings?.gchat_configured && gchatTeamMapperOpen && gchatTeams.length === 0) {
			loadGchatSpaces();
			loadGchatTeams();
		}
	});
</script>

<!-- Google Chat integration -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-3">{m.page_profile_gchat_heading()}</h3>
	<DemoLock demo={demo}>
	{#if groupSettings?.gchat_configured}
		<div class="flex items-center gap-3 mb-4">
			<span class="text-sm text-green-700 font-medium">{m.page_profile_gchat_connected_status()}</span>
			<span class="text-sm text-neutral-500">{m.page_profile_gchat_admin_email_label()}: {groupSettings.gchat_admin_email}</span>
			<button
				onclick={disconnectGChat}
				class="ml-auto text-sm text-red-600 border border-red-200 rounded px-3 py-1 hover:bg-red-50"
			>{m.page_profile_gchat_disconnect()}</button>
		</div>

		<!-- Team-space mapper (collapsible) -->
		<div class="border rounded">
			<button
				onclick={() => { gchatTeamMapperOpen = !gchatTeamMapperOpen; }}
				class="w-full flex items-center justify-between px-3 py-2 text-sm font-medium text-neutral-700 hover:bg-neutral-50"
			>
				{m.page_profile_gchat_team_mapper_heading()}
				<span class="text-neutral-400">{gchatTeamMapperOpen ? '▲' : '▼'}</span>
			</button>
			{#if gchatTeamMapperOpen}
				<div class="border-t p-3">
					{#if gchatTeams.length === 0}
						<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
					{:else}
						<table class="w-full text-sm">
							<thead>
								<tr>
									<th class="text-left py-1 pr-3 font-normal text-neutral-500">{m.page_profile_gchat_team_column()}</th>
									<th class="text-left py-1 font-normal text-neutral-500">{m.page_profile_gchat_space_column()}</th>
									<th></th>
								</tr>
							</thead>
							<tbody>
								{#each gchatTeams as gt}
									{@const pending = gchatTeamPending[gt.id] ?? gt.gchat_space_id}
									<tr class="border-t border-neutral-100">
										<td class="py-1.5 pr-3">{gt.name}</td>
										<td class="py-1.5 pr-2">
											<select
												value={pending}
											onchange={(e) => { gchatTeamPending = { ...gchatTeamPending, [gt.id]: e.currentTarget.value }; gchatTeamStatus = { ...gchatTeamStatus, [gt.id]: undefined as any }; }}
												disabled={gchatTeamSaving[gt.id]}
												class="border rounded px-2 py-1 text-sm w-full max-w-xs disabled:opacity-50"
											>
												<option value="">{m.page_profile_gchat_space_none_option()}</option>

												{#if gchatSpaces.some((s) => s.bot_is_member)}
													<optgroup
														label={m.page_profile_gchat_space_group_bot_member()}
													>
														{#each gchatSpaces.filter((s) => s.bot_is_member) as space}
															<option value={space.name}>{space.displayName}</option>
														{/each}
													</optgroup>
												{/if}

												{#if gchatSpaces.some((s) => s.can_auto_add && !s.bot_is_member)}
													<optgroup
														label={m.page_profile_gchat_space_group_auto_add()}
													>
														{#each gchatSpaces.filter((s) => s.can_auto_add && !s.bot_is_member) as space}
															<option value={space.name}>{space.displayName}</option>
														{/each}
													</optgroup>
												{/if}
											</select>
										</td>
										<td class="py-1.5 whitespace-nowrap">
											<button
												onclick={() => linkGchatTeamSpace(gt.id)}
												disabled={gchatTeamSaving[gt.id]}
												class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
											>{m.page_profile_gchat_link_btn()}</button>
											{#if gchatTeamStatus[gt.id] === 'success'}
												<span class="ml-2 text-sm text-green-700">{m.page_profile_gchat_link_success()}</span>
											{:else if gchatTeamStatus[gt.id] === 'error'}
											<span class="ml-2 text-sm text-red-600">{gchatTeamError[gt.id] || m.page_profile_gchat_link_error()}</span>
											{/if}
										</td>
									</tr>
								{/each}
							</tbody>
						</table>
						<p class="text-xs text-neutral-400 mt-3">{m.page_profile_gchat_manual_add_hint()}</p>
					{/if}
				</div>
			{/if}
		</div>
	{:else}
		<p class="text-sm text-neutral-500 mb-3">
			{m.page_profile_gchat_paste_hint()}
			<a href="/docs/gchat" target="_blank" class="text-blue-700 underline ml-1">{m.page_profile_gchat_setup_guide()}</a>
		</p>
		<label class="block mb-3" for="gchat-key-json">
			<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_gchat_paste_label()}</span>
			<textarea
				id="gchat-key-json"
				bind:value={gchatKeyJson}
				rows={3}
				class="border rounded px-2 py-1 text-sm w-full font-mono"
				placeholder='{"{"}  "type": "service_account", ...'
			></textarea>
		</label>
		<label class="block mb-3" for="gchat-admin-email">
			<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_gchat_admin_email_label()}</span>
			<input
				id="gchat-admin-email"
				type="email"
				bind:value={gchatAdminEmail}
				class="border rounded px-2 py-1 text-sm w-full"
				placeholder="admin@yourgroup.se"
			/>
		</label>
		{#if gchatError}
			<p class="text-sm text-red-600 mb-2">{gchatError}</p>
		{/if}
		<button
			onclick={connectGChat}
			disabled={gchatConnecting || !gchatKeyJson.trim() || !gchatAdminEmail.trim()}
			class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50"
		>{gchatConnecting ? m.page_profile_gchat_connecting() : m.page_profile_gchat_connect()}</button>
	{/if}
	</DemoLock>
</section>
