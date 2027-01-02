<script lang="ts">
	import { onMount } from 'svelte';
	import { createApiClient, type GroupSettings, type PerEventPrefs } from '#lib/api/client.ts';
	import GoogleChatSettings from '#lib/components/settings/GoogleChatSettings.svelte';
	import SmtpSettings from '#lib/components/settings/SmtpSettings.svelte';
	import type { PageData } from './$types';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { allBookingEvents, allIssueEvents, flash, managerOnlyKeys } from '#lib/settings.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	// Local copy of the server data, replaced by saves in the sections below.
	let groupSettings = $derived<GroupSettings | null>(data.groupSettings);

	// --- Group notification defaults ---
	// channels from group settings, fallback to ['email']
	let notifChannels = $derived(data.groupSettings?.notification_channels ?? ['email']);

	let groupNotifDefaults = $state<Record<string, PerEventPrefs>>({});
	let groupSysDefaults = $state<Record<string, PerEventPrefs>>({});
	let groupDefaultGruppkanalChannels = $state<string[]>([]);
	let groupNotifDefaultsMessage = $state('');
	let groupNotifDefaultsError = $state(false);

	async function loadGroupNotifDefaults() {
		try {
			const result = await api.getGroupNotificationDefaults();
			groupNotifDefaults = result.defaults ?? {};
			groupSysDefaults = result.system_defaults ?? {};
			groupDefaultGruppkanalChannels = result.default_gruppkanal_channels ?? [];
		} catch {}
	}

	async function saveGroupDefaults(patch: Partial<{ defaults: Record<string, PerEventPrefs>; default_gruppkanal_channels: string[] }>) {
		const payload = {
			defaults: patch.defaults ?? groupNotifDefaults,
			default_gruppkanal_channels: patch.default_gruppkanal_channels ?? groupDefaultGruppkanalChannels,
		};
		try {
			await api.updateGroupNotificationDefaults(payload);
			groupNotifDefaults = payload.defaults;
			groupDefaultGruppkanalChannels = payload.default_gruppkanal_channels;
			groupNotifDefaultsError = false;
			flash((v) => groupNotifDefaultsMessage = v, m.common_saved());
		} catch(e: any) {
			groupNotifDefaultsError = true;
			groupNotifDefaultsMessage = m.page_profile_error_prefix() + translateError(e);
		}
	}

	let forceDefaultsRunning = $state(false);
	async function forceNotificationDefaults() {
		if (!confirm(m.page_profile_notif_force_defaults_confirm_v2())) return;
		forceDefaultsRunning = true;
		try {
			const result = await api.forceGroupNotificationDefaults();

			flash((v) => groupNotifDefaultsMessage = v, m.page_profile_notif_force_defaults_done_v2({
				user_count: String(result.reset_user_count),
				team_count: String(result.reset_team_count)
			}));

			groupNotifDefaultsError = false;
		} catch (e: any) {
			groupNotifDefaultsError = true;
			groupNotifDefaultsMessage = m.page_profile_error_prefix() + translateError(e);
		} finally {
			forceDefaultsRunning = false;
		}
	}

	onMount(() => {
		loadGroupNotifDefaults();
	});
</script>

<SmtpSettings
	saved={data.groupSettings}
	bind:groupSettings
	userEmail={data.user?.email ?? ''}
	demo={data.demo}
/>

<GoogleChatSettings bind:groupSettings demo={data.demo} />

<!-- Group notification defaults -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_notif_defaults_heading()}</h3>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notif_defaults_help()}</p>
	{#if groupNotifDefaultsMessage}
		<p class="text-sm mb-2 {groupNotifDefaultsError ? 'text-red-600' : 'text-green-600'}">{groupNotifDefaultsMessage}</p>
	{/if}

	<!-- Default Gruppkanal composition -->
	<div class="mb-5">
		<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_group_defaults_gruppkanal_heading()}</h4>
		<p class="text-xs text-neutral-400 mb-2">{m.page_profile_group_defaults_gruppkanal_help()}</p>
		{#each notifChannels as ch}
			<label class="flex items-center gap-2 mb-1 cursor-pointer">
				<input
					type="checkbox"
					checked={groupDefaultGruppkanalChannels.includes(ch)}
					onchange={(e) => {
						const updated = e.currentTarget.checked
							? [...groupDefaultGruppkanalChannels, ch]
							: groupDefaultGruppkanalChannels.filter((c) => c !== ch);
						saveGroupDefaults({ default_gruppkanal_channels: updated });
					}}
					class="h-4 w-4 accent-blue-700"
				/>
				<span class="text-sm text-neutral-700">
					{ch === 'email' ? m.page_profile_teams_gruppkanal_channel_email() : m.page_profile_teams_gruppkanal_channel_gchat()}
				</span>
			</label>
		{/each}
	</div>

	<!-- Per-event defaults table -->
	<div class="mb-3">
		<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_notif_col_personal()}</h4>
		<p class="text-xs text-neutral-400">{m.page_profile_teams_notif_per_event_desc_with_channel()}</p>
	</div>
	<div class="overflow-x-auto">
		<table class="w-full text-sm border-collapse">
			<thead>
				<tr>
				<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
				<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_personal()}</th>
				<th class="text-center py-1 px-3 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_gruppkanal()}</th>
				</tr>
			</thead>
			<tbody>
				<tr>
				<td colspan="3" class="py-1.5 text-xs font-semibold text-neutral-500 uppercase tracking-wide">{m.page_profile_notifs_bookings_group()}</td>
				</tr>
				{#each allBookingEvents.filter((r) => !managerOnlyKeys.has(r.key)) as row}
					{@const ep = groupNotifDefaults[row.key]}
					{@const sysEp = groupSysDefaults[row.key]}
					{@const policy = ep?.personal_email_policy ?? ''}
					{@const grEnabled = ep?.gruppkanal}
					<tr class="border-t border-neutral-100">
						<td class="py-1.5 pr-3">{row.label()}</td>
						<td class="py-1.5 px-2">
							{#if row.key === 'booking_rejected'}
								<div class="text-center text-neutral-400">–</div>
							{:else}
							<div class="flex gap-1 justify-center">
						{#each [['always', m.page_profile_teams_notif_personal_always()], ['if_no_broadcast', m.page_profile_group_defaults_notif_personal_prefer_broadcast()], ['never', m.page_profile_teams_notif_personal_never()]] as [val, label]}
									<button
										onclick={() => saveGroupDefaults({
											defaults: {
												...groupNotifDefaults,
												[row.key]: {
													...groupNotifDefaults[row.key] ?? {},
													personal_email_policy: val as 'always' | 'if_no_broadcast' | 'never'
												}
											}
										})}
										class="px-2 py-0.5 text-xs rounded border {(policy || sysEp?.personal_email_policy || 'if_no_broadcast') === val
											? 'bg-blue-700 text-white border-blue-700'
											: 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
									>{label}</button>
								{/each}
							</div>
							{/if}
						</td>
						<td class="py-1.5 px-3 text-center">
							<input
								type="checkbox"
								checked={grEnabled ?? sysEp?.gruppkanal ?? true}
								onchange={(e) => saveGroupDefaults({
									defaults: {
										...groupNotifDefaults,
										[row.key]: {
											...groupNotifDefaults[row.key] ?? {},
											gruppkanal: e.currentTarget.checked
										}
									}
								})}
								class="h-4 w-4 accent-blue-700"
							/>
						</td>
					</tr>
				{/each}
				<tr>
				<td colspan="3" class="pt-3 pb-1.5 text-xs font-semibold text-neutral-500 uppercase tracking-wide">{m.page_profile_notif_defaults_section_manager()}</td>
				</tr>

				{#each [
					...allBookingEvents.filter((r) => managerOnlyKeys.has(r.key)),
					...allIssueEvents
				] as row}
					{@const ep = groupNotifDefaults[row.key]}
					{@const sysEp = groupSysDefaults[row.key]}
					{@const policy = ep?.personal_email_policy ?? ''}
					{@const grEnabled = ep?.gruppkanal}
					<tr class="border-t border-neutral-100">
						<td class="py-1.5 pr-3">{row.label()}</td>
						<td class="py-1.5 px-2">
							<div class="flex gap-1 justify-center">
						{#each [['always', m.page_profile_teams_notif_personal_always()], ['if_no_broadcast', m.page_profile_group_defaults_notif_personal_prefer_broadcast()], ['never', m.page_profile_teams_notif_personal_never()]] as [val, label]}
									<button
										onclick={() => saveGroupDefaults({
											defaults: {
												...groupNotifDefaults,
												[row.key]: {
													...groupNotifDefaults[row.key] ?? {},
													personal_email_policy: val as 'always' | 'if_no_broadcast' | 'never'
												}
											}
										})}
										class="px-2 py-0.5 text-xs rounded border {(policy || sysEp?.personal_email_policy || 'if_no_broadcast') === val
											? 'bg-blue-700 text-white border-blue-700'
											: 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
									>{label}</button>
								{/each}
							</div>
						</td>
						<td class="py-1.5 px-3 text-center">
							<input
								type="checkbox"
								checked={grEnabled ?? sysEp?.gruppkanal ?? true}
								onchange={(e) => saveGroupDefaults({
									defaults: {
										...groupNotifDefaults,
										[row.key]: {
											...groupNotifDefaults[row.key] ?? {},
											gruppkanal: e.currentTarget.checked
										}
									}
								})}
								class="h-4 w-4 accent-blue-700"
							/>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<div class="mt-4 pt-3 border-t flex flex-wrap items-center gap-3">
		<button
			onclick={forceNotificationDefaults}
			disabled={forceDefaultsRunning}
			class="text-sm text-orange-700 border border-orange-200 bg-orange-50 rounded px-3 py-1.5 hover:bg-orange-100 disabled:opacity-50"
		>{forceDefaultsRunning ? m.btn_saving() : m.page_profile_notif_force_defaults_btn()}</button>
		<span class="text-xs text-neutral-400">{m.page_profile_notif_force_defaults_help()}</span>
	</div>
</section>
