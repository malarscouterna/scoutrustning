<script lang="ts">
	import { createApiClient, type NotificationPrefs } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { isManager, type User } from '#lib/user.ts';
	import { managerOnlyKeys, personalEvents, roleTeams, teamEvents } from '#lib/settings.ts';

	interface Props {
		user: User;
		demo?: boolean;
		prefs: NotificationPrefs | null;
		canBeAssignedIssue: boolean;
	}

	let { user, demo, prefs, canBeAssignedIssue }: Props = $props();

	const api = createApiClient();

	let notifPrefs = $derived<NotificationPrefs | null>(prefs);

	let notifEmailOverride = $state(false);
	let notifEmailInput = $state('');
	let notifEmailSaving = $state(false);
	let notifEmailMessage = $state<'sent' | 'cleared' | 'error' | null>(null);
	$effect(() => {
		const override = user.notification_email ?? null;
		notifEmailOverride = override !== null;
		notifEmailInput = override ?? '';
	});


	function notifEnabled(key: string, _ch: string): boolean {
		return (notifPrefs?.[key]?.policy ?? 'always') !== 'never';
	}

	// Three-column radio for team/role events. The middle button ("Föredra gemensam")
	// is the default: no own choice, follow what the team or role has set (usually a
	// shared notice, personal email only without a shared channel). "Alltid" and
	// "Aldrig" change only the personal email; shared notices are not affected.
	// A stored if_no_broadcast is shown as the middle button too.
	function teamEventRadio(key: string): 'always' | 'follow' | 'never' {
		const pref = notifPrefs?.[key];
		if (pref?.source !== 'user' || pref.policy === 'if_no_broadcast') return 'follow';
		return pref.policy;
	}

	// The team/role rows are collapsed until asked for: most keep the default.
	let teamNotifsOpen = $state(false);
	let visibleTeamEvents = $derived(teamEvents.filter((r) => !managerOnlyKeys.has(r.key) || isManager(user)));
	let teamOverrides = $derived(visibleTeamEvents.filter((r) => teamEventRadio(r.key) !== 'follow').length);

	async function saveNotifEmail() {
		notifEmailSaving = true;
		notifEmailMessage = null;
		try {
			const email = notifEmailOverride ? notifEmailInput.trim() : null;
			const result = await api.setNotificationEmail(email);
			notifEmailMessage = result.cleared ? 'cleared' : 'sent';
		} catch {
			notifEmailMessage = 'error';
		} finally {
			notifEmailSaving = false;
		}
	}

	async function toggleNotif(key: string, _ch: string, value: boolean) {
		try {
			await api.updateNotificationPrefs({ [key]: { personal_email_policy: value ? 'always' : 'never' } });
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ }
	}

	async function setTeamEventRadio(key: string, value: 'always' | 'follow' | 'never') {
		try {
			// null removes the override, so the team, group or system default applies.
			await api.updateNotificationPrefs({
				[key]: value === 'follow' ? null : { personal_email_policy: value }
			});
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ }
	}

	let notifRestoring = $state(false);
	async function restoreNotifDefaults() {
		notifRestoring = true;
		try {
			await api.resetNotificationPrefs();
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ } finally {
			notifRestoring = false;
		}
	}
</script>

<!-- Notification preferences -->
{#if notifPrefs}
	<section class="mb-6 border rounded-lg p-4">
		<h2 class="font-medium mb-4">{m.page_profile_notifs_heading()}</h2>

		<!-- Notification email override -->
		<DemoLock demo={demo}>
		<div class="mb-5 pb-5 border-b border-neutral-100">
			<p class="text-sm text-neutral-600 mb-1">
				<span class="font-medium">{m.page_profile_notifs_email_label()}:</span>
				<span class="ml-1 text-neutral-500">{user.email}</span>
			</p>
	<label class="flex items-center gap-2 text-sm text-neutral-700 mb-2 cursor-pointer">
		<input type="checkbox" bind:checked={notifEmailOverride} onchange={() => { notifEmailMessage = null; if (!notifEmailOverride) notifEmailInput = ''; }} class="h-4 w-4 accent-blue-700" />
				{m.page_profile_notifs_email_override_checkbox()}
			</label>
			{#if notifEmailOverride}
				<div class="flex items-center gap-2 mt-1">
					<input
						type="email"
						bind:value={notifEmailInput}
						class="border rounded px-2 py-1 text-sm w-64"
						placeholder="din@epost.se"
					/>
		<button onclick={saveNotifEmail} disabled={notifEmailSaving || !notifEmailInput.trim()} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
			{notifEmailSaving ? m.page_profile_notifs_email_saving() : m.page_profile_notifs_email_save_btn()}
					</button>
				</div>
			{:else if notifEmailOverride === false && notifEmailMessage === null}
				<!-- nothing when unchecked and no message -->
			{/if}
			{#if !notifEmailOverride && user.notification_email}
	<button onclick={saveNotifEmail} disabled={notifEmailSaving} class="text-xs text-neutral-500 hover:underline mt-1">
		{notifEmailSaving ? m.page_profile_notifs_email_saving() : '↩ ' + m.page_profile_notifs_email_cleared()}
				</button>
			{/if}
			{#if notifEmailMessage === 'sent'}
				<p class="text-sm text-green-700 mt-1">{m.page_profile_notifs_email_sent()}</p>
			{:else if notifEmailMessage === 'cleared'}
				<p class="text-sm text-green-700 mt-1">{m.page_profile_notifs_email_cleared()}</p>
			{:else if notifEmailMessage === 'error'}
				<p class="text-sm text-red-600 mt-1">{m.page_profile_notifs_email_error()}</p>
			{/if}
		</div>
		</DemoLock>
		<!-- Personal events: simple on/off -->
<h3 class="text-sm font-semibold text-neutral-600 mb-2">{m.page_profile_notifs_personal_heading()}</h3>
		<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notifs_personal_help()}</p>
		<table class="w-full text-sm border-collapse mb-6">
			<thead>
				<tr>
			<th class="text-left pb-1 pr-3 font-normal text-xs text-neutral-400 w-full"></th>
			<th class="pb-1 px-3 font-normal text-xs text-neutral-400 whitespace-nowrap text-center">{m.page_profile_notifs_channel_email()}</th>
				</tr>
			</thead>
			<tbody>
				{#each personalEvents as row}
					{#if row.key !== 'issue_assigned_to_me' || canBeAssignedIssue}
						<tr class="border-t border-neutral-100">
							<td class="py-1.5 pr-3 w-full">
								<span>{row.label()}</span>
								{#if row.locked}
					<span class="text-xs text-neutral-400 ml-1" title={m.page_profile_notifs_assigned_locked()}>🔒</span>
								{/if}
							</td>
							<td class="py-1.5 px-3 text-center">
								{#if row.locked}
					<input type="checkbox" checked disabled class="h-4 w-4 accent-blue-700 opacity-50 cursor-not-allowed" />
								{:else}
									<input
										type="checkbox"
										checked={notifEnabled(row.key, 'email')}
										onchange={(e) => toggleNotif(row.key, 'email', e.currentTarget.checked)}
										class="h-4 w-4 accent-blue-700"
									/>
								{/if}
							</td>
						</tr>
					{/if}
				{/each}
			</tbody>
		</table>

		<!-- Team/role events: three-column radio -->
		<div class="flex items-center justify-between gap-3 mb-1">
			<h3 class="text-sm font-semibold text-neutral-600">{m.page_profile_notifs_team_heading()}</h3>
			<button
				type="button"
				onclick={() => (teamNotifsOpen = !teamNotifsOpen)}
				aria-expanded={teamNotifsOpen}
				aria-controls="team-notifs-panel"
				class="shrink-0 text-xs text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5"
			>{m.page_profile_notifs_customize()} <span aria-hidden="true">{teamNotifsOpen ? '▴' : '▾'}</span></button>
		</div>
		<p class="text-xs text-neutral-500">
			{#if teamOverrides === 0}
				{m.page_profile_notifs_team_summary_default()}
			{:else if teamOverrides === 1}
				{m.page_profile_notifs_team_summary_own_one({ count: String(teamOverrides) })}
			{:else}
				{m.page_profile_notifs_team_summary_own_many({ count: String(teamOverrides) })}
			{/if}
		</p>
		<div id="team-notifs-panel" class="mt-3" hidden={!teamNotifsOpen}>
			<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notifs_team_help()}</p>
			<div>
				{#each visibleTeamEvents as row}
					<div class="border-t border-neutral-100 py-2 flex flex-col sm:flex-row sm:items-center gap-1.5 sm:gap-0">
						<span class="text-sm flex-1 pr-3">{row.label()}</span>
						<div class="flex gap-1">
							{#each [
								['always', m.page_profile_notifs_always_short()],
								['follow', m.page_profile_notifs_follow_short()],
								['never', m.page_profile_notifs_no_email_short()],
							] as [val, label]}
								<button
									type="button"
									aria-pressed={teamEventRadio(row.key) === val}
									onclick={() => setTeamEventRadio(row.key, val as 'always' | 'follow' | 'never')}
									class="px-2 py-0.5 text-xs rounded border whitespace-nowrap {teamEventRadio(row.key) === val ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
								>{label}</button>
							{/each}
						</div>
					</div>
				{/each}
			</div>
			<div class="mt-3 flex flex-wrap items-center justify-between gap-3">
				{#if teamOverrides > 0}
					<button type="button" onclick={restoreNotifDefaults} disabled={notifRestoring} class="text-sm text-neutral-500 underline disabled:opacity-50">
						{m.page_profile_notifs_restore()}
					</button>
				{/if}
				{#if roleTeams(user).length > 0}
					<a href="/settings/team" class="text-xs text-blue-700 underline">{m.page_profile_notifs_manage_teams_link()}</a>
				{/if}
			</div>
		</div>
	</section>
{/if}
