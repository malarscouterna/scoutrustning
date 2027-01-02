<script lang="ts">
	// Notification settings of one team: its shared channels and the choices per
	// event. Used by both the team page and the group's team administration.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import {
		ApiError,
		createApiClient,
		type GChatSpace,
		type PerEventPrefs,
		type TeamChannelState,
		type TeamNotifSettings
	} from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { teamTabEvents } from '#lib/settings.ts';
	import { isManager } from '#lib/user.ts';

	interface Props {
		team: { id: string; type: string; access_level: string };
		demo?: boolean;
		onsaved?: () => void;
		/** Channels whose latest delivery failed. */
		failures?: Partial<Record<'email' | 'gchat', TeamChannelState['failure']>>;
	}

	let { team, demo, onsaved, failures }: Props = $props();

	const api = createApiClient();

	type Channel = 'email' | 'gchat';
	type Area = 'channels' | Channel | 'events';

	// Everything that belongs to the shown team. It is replaced as a whole when the
	// team changes, so late responses only reach the discarded object.
	type TeamState = {
		id: string;
		settings: TeamNotifSettings | null;
		loadError: string;
		chat: 'loading' | 'ready' | 'unconfigured' | 'error';
		chatError: string;
		spaces: GChatSpace[];
		editing: Channel | null;
		emailDraft: string;
		spaceDraft: string;
		eventsOpen: boolean;
		saving: boolean;
		status: { area: Area; text: string; error: boolean } | null;
	};

	function emptyState(id: string): TeamState {
		return {
			id,
			settings: null,
			loadError: '',
			chat: 'loading',
			chatError: '',
			spaces: [],
			editing: null,
			emailDraft: '',
			spaceDraft: '',
			eventsOpen: false,
			saving: false,
			status: null
		};
	}

	let s = $state<TeamState>(emptyState(''));

	let teamId = $derived(team.id);
	$effect(() => {
		const id = teamId;
		untrack(() => {
			s = emptyState(id);
			loadSettings(s);
			loadSpaces(s);
		});
	});

	async function loadSettings(state: TeamState) {
		try {
			state.settings = await api.getTeamNotificationSettings(state.id);
		} catch {
			state.loadError = m.team_settings_load_error();
		}
	}

	// Leaders cannot read the group settings, so whether Google Chat is set up is
	// found out by listing the spaces.
	async function loadSpaces(state: TeamState) {
		try {
			state.spaces = (await api.listGchatSpaces()).sort((a, b) =>
				a.displayName.localeCompare(b.displayName, 'sv')
			);
			state.chat = 'ready';
		} catch (e) {
			if (e instanceof ApiError && e.statusCode === 400) {
				state.chat = 'unconfigured';
			} else {
				state.chat = 'error';
				state.chatError = translateError(e);
			}
		}
	}

	function errorText(e: unknown, area: Area): string {
		// A failed link explains how to add the bot by hand, so show it as is.
		if (area === 'gchat' && e instanceof ApiError && e.statusCode === 502) return e.message;
		return translateError(e);
	}

	async function save(
		area: Area,
		request: (id: string) => Promise<unknown>,
		optimistic: Partial<TeamNotifSettings> = {},
		done: string = m.common_saved()
	) {
		const state = s;
		const previous = state.settings;
		if (!previous) return;
		state.saving = true;
		state.status = null;
		// Shown at once; put back on failure, which also resets the checkbox.
		state.settings = { ...previous, ...optimistic };
		try {
			await request(state.id);
		} catch (e) {
			state.settings = previous;
			state.status = { area, text: errorText(e, area), error: true };
			state.saving = false;
			return;
		}
		onsaved?.();
		state.editing = null;
		try {
			// The API may have changed more than was sent, e.g. turned a channel on.
			state.settings = await api.getTeamNotificationSettings(state.id);
			const status = { area, text: done, error: false };
			state.status = status;
			setTimeout(() => {
				if (state.status?.text === status.text && !state.status.error) state.status = null;
			}, 4000);
		} catch (e) {
			state.status = { area, text: translateError(e), error: true };
		} finally {
			state.saving = false;
		}
	}

	function update(
		area: Area,
		patch: Parameters<typeof api.updateTeamNotificationSettings>[1]
	) {
		return save(area, (id) => api.updateTeamNotificationSettings(id, patch), patch);
	}

	let settings = $derived(s.settings);
	let effectiveChannels = $derived(
		settings?.gruppkanal_channels ?? settings?.default_gruppkanal_channels ?? []
	);
	let connected = $derived<Record<Channel, boolean>>({
		email: !!settings?.notification_email,
		gchat: !!settings?.gchat_space_id
	});
	// Whether any shared channel is in use, which changes what a personal email means.
	let usesShared = $derived(
		effectiveChannels.some((ch) => (ch === 'email' || ch === 'gchat') && connected[ch])
	);
	let events = $derived(teamTabEvents(team.access_level));
	let overrides = $derived(
		events.filter((r) => Object.keys(settings?.notification_prefs?.[r.key] ?? {}).length > 0).length
	);
	let linkedSpace = $derived(s.spaces.find((sp) => sp.name === settings?.gchat_space_id));
	let botSpaces = $derived(s.spaces.filter((sp) => sp.bot_is_member));
	let addableSpaces = $derived(s.spaces.filter((sp) => sp.can_auto_add && !sp.bot_is_member));

	let timeLocale = $derived(page.data.user?.language === 'en' ? 'en-GB' : 'sv-SE');

	function formatTime(iso: string): string {
		return new Date(iso).toLocaleString(timeLocale, {
			dateStyle: 'medium',
			timeStyle: 'short',
			timeZone: 'Europe/Stockholm'
		});
	}

	function toggleChannel(channel: Channel, used: boolean) {
		const current = effectiveChannels.filter((ch) => ch !== channel);
		update('channels', { gruppkanal_channels: used ? [...current, channel] : current });
	}

	function openEmailEditor() {
		s.emailDraft = settings?.notification_email ?? '';
		s.editing = 'email';
		s.status = null;
	}

	function openSpaceEditor() {
		s.spaceDraft = settings?.gchat_space_id ?? '';
		s.editing = 'gchat';
		s.status = null;
	}

	function linkSpace() {
		const spaceId = s.spaceDraft;
		if (!spaceId) return unlinkSpace();
		save('gchat', (id) => api.setTeamGchatSpace(id, spaceId), {}, m.page_profile_gchat_link_success());
	}

	function unlinkSpace() {
		save('gchat', (id) => api.clearTeamGchatSpace(id));
	}

	function setPref(key: string, change: PerEventPrefs, drop?: keyof PerEventPrefs) {
		const prefs = { ...settings?.notification_prefs };
		const pref = { ...prefs[key], ...change };
		if (drop) delete pref[drop];
		if (Object.keys(pref).length) prefs[key] = pref;
		else delete prefs[key];
		update('events', { notification_prefs: prefs });
	}

	// With a shared channel the default is no personal email, so checking stores
	// "always". Without one the default is an email, so unchecking stores "never".
	function setPersonal(key: string, checked: boolean) {
		if (checked === usesShared) {
			setPref(key, { personal_email_policy: checked ? 'always' : 'never' });
		} else {
			setPref(key, {}, 'personal_email_policy');
		}
	}

	const linkClass = 'text-sm text-blue-700 hover:underline disabled:opacity-40';
	const primaryClass = 'text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50';
</script>

{#snippet statusLine(area: Area)}
	{#if s.status?.area === area}
		<p class="text-sm mt-2 {s.status.error ? 'text-red-600' : 'text-green-700'}" role={s.status.error ? 'alert' : 'status'}>
			{s.status.text}
		</p>
	{/if}
{/snippet}

{#snippet channelHeader(channel: Channel, name: string)}
	<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 mb-1">
		<span class="text-sm font-medium text-neutral-700">{name}</span>
		<label class="flex items-center gap-2 text-sm {connected[channel] ? 'text-neutral-700 cursor-pointer' : 'text-neutral-400'}">
			<input
				type="checkbox"
				checked={connected[channel] && effectiveChannels.includes(channel)}
				disabled={!connected[channel]}
				onchange={(e) => toggleChannel(channel, e.currentTarget.checked)}
				aria-label={m.team_settings_use_channel_aria({ channel: name })}
				class="h-4 w-4 accent-blue-700"
			/>
			{m.team_settings_use_channel()}
		</label>
	</div>
{/snippet}

{#snippet failureNote(channel: Channel)}
	{@const failure = failures?.[channel]}
	{#if failure && connected[channel]}
		<div class="mb-2 rounded border border-red-200 bg-red-50 px-2 py-1 text-red-800">
			<p class="text-sm font-medium">{m.team_channel_failed_at({ time: formatTime(failure.at) })}</p>
			<p class="text-xs break-words">{failure.error}</p>
		</div>
	{/if}
{/snippet}

{#if s.loadError}
	<p class="text-sm text-red-600" role="alert">{s.loadError}</p>
{:else if !settings}
	<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
{:else}
	<DemoLock {demo}>
		<fieldset disabled={s.saving} class="border-0 p-0 m-0 min-w-0">
			<h4 class="text-sm font-semibold text-neutral-700 mb-1">{m.page_profile_teams_gruppkanal_heading()}</h4>
			<p class="text-xs text-neutral-500 mb-2">{m.page_profile_teams_gruppkanal_help()}</p>
			{#if !connected.email && !connected.gchat}
				<p class="text-sm text-neutral-500 italic mb-2">{m.page_profile_teams_gruppkanal_no_channels()}</p>
			{/if}

			<ul class="border rounded-lg divide-y bg-white">
				<li class="p-3">
					{@render channelHeader('email', m.page_profile_teams_gruppkanal_channel_email())}
					{@render failureNote('email')}
					{#if s.editing === 'email'}
						<form
							class="flex flex-wrap items-center gap-2"
							onsubmit={(e) => {
								e.preventDefault();
								update('email', { notification_email: s.emailDraft.trim() });
							}}
						>
							<input
								type="email"
								bind:value={s.emailDraft}
								aria-label={m.page_profile_teams_notif_email_edit_label()}
								placeholder="avdelning@example.com"
								class="border rounded px-2 py-1 text-sm w-full max-w-xs"
							/>
							<button type="submit" class={primaryClass}>{m.btn_save()}</button>
							<button type="button" onclick={() => (s.editing = null)} class="text-sm text-neutral-500 hover:underline">{m.btn_cancel()}</button>
						</form>
						<p class="text-xs text-neutral-400 mt-1">{m.page_profile_team_notif_broadcast_email_help()}</p>
					{:else}
						<p class="text-sm break-all {connected.email ? 'text-neutral-600' : 'text-neutral-400'}">
							{settings.notification_email || m.team_settings_no_email()}
						</p>
						<div class="flex gap-3 mt-1">
							<button type="button" onclick={openEmailEditor} class={linkClass}>
								{connected.email ? m.btn_edit() : m.btn_add()}
							</button>
							{#if connected.email}
								<button type="button" onclick={() => update('email', { notification_email: '' })} class="text-sm text-red-600 hover:underline disabled:opacity-40">
									{m.page_profile_gchat_disconnect()}
								</button>
							{/if}
						</div>
					{/if}
					{@render statusLine('email')}
				</li>

				<li class="p-3">
					{@render channelHeader('gchat', m.page_profile_teams_gruppkanal_channel_gchat())}
					{@render failureNote('gchat')}
					{#if settings.gchat_space_id}
						{#if linkedSpace}
							<a
								href="https://mail.google.com/mail/u/0/#chat/space/{settings.gchat_space_id.replace(/^spaces\//, '')}"
								target="_blank"
								rel="noopener noreferrer"
								class="text-sm font-medium text-blue-700 hover:underline break-words"
							>{linkedSpace.displayName}</a>
							<p class="text-xs text-neutral-400 break-all">{settings.gchat_space_id}</p>
						{:else}
							<p class="text-sm text-neutral-600 break-all">{settings.gchat_space_id}</p>
						{/if}
					{:else if s.chat !== 'unconfigured'}
						<p class="text-sm text-neutral-400">{m.page_profile_teams_gchat_space_none()}</p>
					{/if}

					{#if s.chat === 'loading'}
						<p class="text-xs text-neutral-400 mt-1">{m.btn_loading()}</p>
					{:else if s.chat === 'error'}
						<p class="text-sm text-red-600 mt-1" role="alert">{s.chatError}</p>
					{:else if s.chat === 'unconfigured'}
						<p class="text-sm text-neutral-500">
							{m.team_settings_gchat_not_configured()}
							{#if isManager(page.data.user)}
								<a href="/settings/group/notifications" class="text-blue-700 underline">{m.page_profile_gchat_connect()}</a>
							{/if}
						</p>
					{/if}

					{#if s.editing === 'gchat'}
						<div class="flex flex-wrap items-center gap-2 mt-2">
							<select
								bind:value={s.spaceDraft}
								aria-label={m.page_profile_teams_gruppkanal_channel_gchat()}
								class="border rounded px-2 py-1 text-sm w-full max-w-xs min-w-0"
							>
								<option value="">{m.page_profile_gchat_space_none_option()}</option>
								{#if botSpaces.length > 0}
									<optgroup label={m.page_profile_gchat_space_group_bot_member()}>
										{#each botSpaces as space (space.name)}
											<option value={space.name}>{space.displayName}</option>
										{/each}
									</optgroup>
								{/if}
								{#if addableSpaces.length > 0}
									<optgroup label={m.page_profile_gchat_space_group_auto_add()}>
										{#each addableSpaces as space (space.name)}
											<option value={space.name}>{space.displayName}</option>
										{/each}
									</optgroup>
								{/if}
							</select>
							<button type="button" onclick={linkSpace} disabled={s.spaceDraft === settings.gchat_space_id} class={primaryClass}>
								{m.page_profile_gchat_link_btn()}
							</button>
							<button type="button" onclick={() => (s.editing = null)} class="text-sm text-neutral-500 hover:underline">{m.btn_cancel()}</button>
						</div>
						<p class="text-xs text-neutral-400 mt-2">{m.page_profile_teams_gchat_space_self_help()}</p>
					{:else if s.chat === 'ready' || settings.gchat_space_id}
						<div class="flex gap-3 mt-1">
							{#if s.chat === 'ready'}
								<button type="button" onclick={openSpaceEditor} class={linkClass}>
									{connected.gchat ? m.page_profile_gchat_change_space() : m.page_profile_gchat_link_btn()}
								</button>
							{/if}
							{#if settings.gchat_space_id}
								<button type="button" onclick={unlinkSpace} class="text-sm text-red-600 hover:underline disabled:opacity-40">
									{m.page_profile_gchat_disconnect()}
								</button>
							{/if}
						</div>
					{/if}
					{@render statusLine('gchat')}
				</li>
			</ul>
			{@render statusLine('channels')}
		</fieldset>
	</DemoLock>

	<div class="mt-5">
		<div class="flex items-center justify-between gap-3 mb-1">
			<h4 class="text-sm font-semibold text-neutral-700">{m.team_settings_events_heading()}</h4>
			<button
				type="button"
				onclick={() => (s.eventsOpen = !s.eventsOpen)}
				aria-expanded={s.eventsOpen}
				aria-controls="team-events-panel"
				class="shrink-0 text-xs text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5"
			>{m.page_profile_notifs_customize()} <span aria-hidden="true">{s.eventsOpen ? '▴' : '▾'}</span></button>
		</div>
		<p class="text-xs text-neutral-500">
			{#if overrides === 0}
				{m.team_settings_summary_default()}
			{:else if overrides === 1}
				{m.team_settings_summary_own_one({ count: String(overrides) })}
			{:else}
				{m.team_settings_summary_own_many({ count: String(overrides) })}
			{/if}
		</p>
		<div id="team-events-panel" class="mt-3" hidden={!s.eventsOpen}>
			<fieldset disabled={demo || s.saving} class="border-0 p-0 m-0 min-w-0">
				<p class="text-xs text-neutral-500 mb-2">
					{usesShared ? m.page_profile_teams_notif_per_event_desc_with_channel() : m.page_profile_teams_notif_per_event_desc_no_channel()}
				</p>
				<table class="w-full table-fixed text-sm border-collapse">
					<thead>
						<tr class="text-xs text-neutral-500">
							<th class="py-1 pr-2 font-normal"></th>
							<th class="w-[4.5rem] sm:w-28 text-center text-[0.75rem] py-1 px-0.5 font-normal align-bottom">{m.page_profile_teams_notif_col_personal()}</th>
							{#if usesShared}
								<th class="w-[4.5rem] sm:w-28 text-center text-[0.75rem] py-1 px-0.5 font-normal align-bottom">{m.page_profile_teams_notif_col_gruppkanal()}</th>
							{/if}
						</tr>
					</thead>
					<tbody>
						{#each events as row (row.key)}
							{@const pref = settings.notification_prefs?.[row.key]}
							<tr class="border-t border-neutral-100">
								<td class="py-2 pr-2 break-words hyphens-auto">{row.label()}</td>
								<td class="py-2 px-1 text-center">
									{#if row.key === 'booking_rejected'}
										<span class="text-neutral-400">–</span>
									{:else}
										<input
											type="checkbox"
											checked={usesShared ? pref?.personal_email_policy === 'always' : pref?.personal_email_policy !== 'never'}
											onchange={(e) => setPersonal(row.key, e.currentTarget.checked)}
											aria-label="{row.label()}: {m.page_profile_teams_notif_col_personal()}"
											class="h-4 w-4 accent-blue-700"
										/>
									{/if}
								</td>
								{#if usesShared}
									<td class="py-2 px-1 text-center">
										<input
											type="checkbox"
											checked={pref?.gruppkanal ?? true}
											onchange={(e) => setPref(row.key, { gruppkanal: e.currentTarget.checked })}
											aria-label="{row.label()}: {m.page_profile_teams_notif_col_gruppkanal()}"
											class="h-4 w-4 accent-blue-700"
										/>
									</td>
								{/if}
							</tr>
						{/each}
					</tbody>
				</table>
				{#if overrides > 0}
					<button
						type="button"
						onclick={() => update('events', { notification_prefs: {} })}
						class="mt-3 text-sm text-neutral-500 underline disabled:opacity-50"
					>{m.page_profile_notifs_restore()}</button>
				{/if}
				{@render statusLine('events')}
			</fieldset>
		</div>
	</div>
{/if}
