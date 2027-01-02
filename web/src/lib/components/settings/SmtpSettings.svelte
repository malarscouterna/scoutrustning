<script lang="ts">
	import { createApiClient, ApiError, type GroupSettings } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { flash } from '#lib/settings.ts';

	interface Props {
		/** Settings as loaded; the form is reset when these change. */
		saved: GroupSettings | null;
		groupSettings: GroupSettings | null;
		userEmail: string;
		demo?: boolean;
	}

	let { saved, groupSettings = $bindable(), userEmail, demo }: Props = $props();

	const api = createApiClient();

	// Group notification settings
	let useGroupSmtp = $state(false);
	let settingsForm = $state({
		notification_email_from: '',
		notification_from_name: '',
		smtp_host: '',
		smtp_port: 587,
		smtp_tls: 'starttls',
		smtp_user: '',
		smtp_key: ''
	});
	let smtpTesting = $state(false);

	// Reset the SMTP form fields from stored group settings.
	function syncSmtpForm(gs: GroupSettings) {
		settingsForm.notification_email_from = gs.notification_email_from ?? '';
		settingsForm.notification_from_name = gs.notification_from_name ?? '';
		settingsForm.smtp_host = gs.smtp_host ?? '';
		settingsForm.smtp_port = gs.smtp_port ?? 587;
		settingsForm.smtp_tls = gs.smtp_tls ?? 'starttls';
		settingsForm.smtp_user = gs.smtp_user ?? '';
		settingsForm.smtp_key = '';
		useGroupSmtp = !!gs.smtp_host;
	}

	let settingsMessage = $state('');
	let settingsError = $state('');

	$effect(() => {
		if (saved) syncSmtpForm(saved);
	});

	// --- Group notification settings ---
	// Settings are only persisted when a test email is sent successfully:
	// the test endpoint saves the config, so a failed test leaves it untouched.
	async function applySmtpSettings() {
		smtpTesting = true;
		settingsMessage = '';
		settingsError = '';
		try {
			const payload: Parameters<typeof api.testSmtpSettings>[0] = {
				use_custom_smtp: useGroupSmtp,
				notification_email_from: useGroupSmtp ? settingsForm.notification_email_from : '',
				notification_from_name: useGroupSmtp ? settingsForm.notification_from_name : '',
				smtp_host: useGroupSmtp ? settingsForm.smtp_host : '',
				smtp_port: useGroupSmtp ? settingsForm.smtp_port : 587,
				smtp_tls: useGroupSmtp ? settingsForm.smtp_tls : 'starttls',
				smtp_user: useGroupSmtp ? settingsForm.smtp_user : '',
			};
			// A typed password replaces the stored one; otherwise the field is omitted
			// so the existing password is kept.
			if (settingsForm.smtp_key) {
				payload.smtp_key = settingsForm.smtp_key;
			}
			const updated = await api.testSmtpSettings(payload);
			groupSettings = updated;
			// Reset the form to the saved config (the test endpoint persists it on success).
			syncSmtpForm(updated);
			flash((v) => settingsMessage = v, m.page_profile_smtp_test_saved());
		} catch (e) {
			if (e instanceof ApiError && e.statusCode === 502) {
				settingsError = m.page_profile_smtp_test_failed({ error: e.message });
			} else {
				settingsError = translateError(e);
			}
		} finally {
			smtpTesting = false;
		}
	}
</script>

<!-- SMTP settings -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-2">{m.page_profile_notifications_heading()}</h3>
	<DemoLock demo={demo}>
	{#if settingsMessage}
	<div class="bg-green-50 border border-green-200 rounded p-2 mb-2 text-green-800 text-sm">{settingsMessage}</div>
	{/if}
	{#if settingsError}
	<div class="bg-red-50 border border-red-200 rounded p-2 mb-2 text-red-800 text-sm">{settingsError}</div>
	{/if}
	<div class="space-y-3">
		<!-- Read-only effective sender (applies to both system and custom SMTP) -->
		{#if groupSettings?.smtp_effective_source === 'none'}
			<p class="text-sm text-amber-700">{m.page_profile_smtp_none_configured()}</p>
		{:else}
			<p class="text-sm text-neutral-600">
				{m.page_profile_smtp_currently_using()}:
				<span class="font-medium">
					{#if groupSettings?.smtp_effective_source === 'custom'}
						{m.page_profile_smtp_source_custom()}{#if groupSettings?.smtp_host} ({groupSettings.smtp_host}){/if}
					{:else}
						{m.page_profile_smtp_source_system()}
					{/if}
				</span>
			</p>
			<p class="text-sm text-neutral-600 font-mono break-all">
				{#if groupSettings?.smtp_effective_from_name}
					{groupSettings.smtp_effective_from_name} &lt;{groupSettings?.smtp_effective_from}&gt;
				{:else}
					{groupSettings?.smtp_effective_from}
				{/if}
			</p>
		{/if}
		<p class="text-xs text-neutral-400">{m.page_profile_smtp_apply_hint()}</p>

		<label class="flex items-center gap-2 text-sm cursor-pointer">
			<input type="checkbox" bind:checked={useGroupSmtp} class="h-4 w-4 accent-blue-700" />
			{m.page_profile_smtp_use_group()}
		</label>

		{#if useGroupSmtp}
			<!-- Sender identity -->
			<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_email_from()}</span>
					<input type="email" bind:value={settingsForm.notification_email_from} placeholder="utrustning@example.com" class="border rounded px-2 py-1 text-sm w-full" />
				</label>
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_from_name()}</span>
					<input type="text" bind:value={settingsForm.notification_from_name} placeholder={groupSettings?.system_smtp_from_name ?? ''} class="border rounded px-2 py-1 text-sm w-full" />
				</label>
			</div>

			<!-- Server / port / TLS -->
			<div class="grid grid-cols-3 gap-2">
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_host()}</span>
					<input type="text" bind:value={settingsForm.smtp_host} placeholder="smtp.example.com" class="border rounded px-2 py-1 text-sm w-full min-w-0" />
				</label>
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_port()}</span>
					<input type="number" bind:value={settingsForm.smtp_port} min="1" max="65535" class="border rounded px-2 py-1 text-sm w-full min-w-0" />
				</label>
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_tls()}</span>
					<select bind:value={settingsForm.smtp_tls} class="border rounded px-2 py-1 text-sm w-full min-w-0">
						<option value="starttls">{m.page_profile_smtp_tls_starttls()}</option>
						<option value="tls">{m.page_profile_smtp_tls_tls()}</option>
					</select>
				</label>
			</div>

			<!-- Auth -->
			<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
				<label class="block min-w-0">
					<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_user()}</span>
					<input type="text" bind:value={settingsForm.smtp_user} placeholder="apikey" class="border rounded px-2 py-1 text-sm w-full" />
				</label>
				<div class="min-w-0">
					<label class="text-sm text-neutral-600 block mb-1" for="smtp-key">
						{m.page_profile_smtp_key()}
						{#if groupSettings?.smtp_key_set}
							<span class="text-neutral-400 ml-1">({groupSettings.smtp_key_masked})</span>
						{/if}
					</label>
					<input id="smtp-key" type="password" bind:value={settingsForm.smtp_key} placeholder={groupSettings?.smtp_key_set ? m.page_profile_leave_blank() : m.page_profile_smtp_enter()} class="border rounded px-2 py-1 text-sm w-full" />
				</div>
			</div>

			<p class="text-xs text-neutral-400">{m.page_profile_smtp_no_auth_hint()}</p>
		{/if}

		<div class="pt-2 border-t flex flex-wrap items-center gap-3">
			<button onclick={applySmtpSettings} disabled={smtpTesting} class="text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1 hover:bg-blue-100 disabled:opacity-50">
				{smtpTesting ? m.page_profile_notifs_send_test_sending() : m.page_profile_notifs_send_test()}
			</button>
			<span class="text-xs text-neutral-400">{userEmail}</span>
		</div>
	</div>
	</DemoLock>
</section>
