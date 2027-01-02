<script lang="ts">
	import { createApiClient, type GroupSettings } from '#lib/api/client.ts';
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
	async function connectGChat() {
		gchatConnecting = true;
		gchatError = '';
		try {
			await api.uploadGchatKey(gchatKeyJson, gchatAdminEmail);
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
		} catch { /* ignore */ }
	}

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

		<p class="text-sm text-neutral-500">
			{m.page_profile_gchat_per_team_hint()}
			<a href="/settings/group/teams" class="text-blue-700 underline ml-1">{m.page_profile_teams_heading()}</a>
		</p>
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
