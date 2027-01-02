<script lang="ts">
	import { createApiClient, type GroupSettings } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import type { PageData } from './$types';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { flash } from '#lib/settings.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	// Local copy of the server data, replaced by the saves below.
	let groupSettings = $derived<GroupSettings | null>(data.groupSettings);

	// Permission settings
	let permissionConfig = $derived([
		{ key: 'image_upload_role', label: m.page_profile_perm_upload_images(), min: 'view' },
		{ key: 'article_edit_role', label: m.page_profile_perm_edit_articles(), min: 'book' },
		{ key: 'issue_resolve_role', label: m.page_profile_perm_manage_issues(), min: 'book' },
		{ key: 'manager_notes_role', label: m.page_profile_perm_internal_notes(), min: 'trusted' },
		{ key: 'personal_booking_role', label: m.page_profile_perm_personal_booking(), min: 'view' },
		{ key: 'package_manage_role', label: m.package_manage_role_label(), min: 'book' },
	] as const);
	let defaultAccessConfig = $derived([
		{ key: 'default_access_unknown', label: m.page_profile_default_unknown() },
		{ key: 'default_access_troop', label: m.page_profile_default_new_troops() },
		{ key: 'default_access_role', label: m.page_profile_default_new_roles() },
	] as const);
	let permForm = $state<Record<string, string>>({});
	let permSaving = $state(false);

	// Auto-archive timeouts (0 disables). Own section/save button, not folded into permForm,
	// since 0 is a meaningful value here and these are numbers rather than access-level strings.
	let draftArchiveDays = $state(3);
	let rejectedArchiveDays = $state(7);
	let archiveSaving = $state(false);
	let archiveMessage = $state('');
	let archiveError = $state(false);
	$effect(() => {
		if (data.groupSettings) {
			draftArchiveDays = data.groupSettings.draft_archive_days ?? 3;
			rejectedArchiveDays = data.groupSettings.rejected_archive_days ?? 7;
		}
	});

	async function saveArchiveSettings() {
		archiveSaving = true;
		archiveMessage = '';
		archiveError = false;
		try {
			groupSettings = await api.updateGroupSettings({
				draft_archive_days: draftArchiveDays,
				rejected_archive_days: rejectedArchiveDays,
			});
			flash((v) => archiveMessage = v, m.common_saved());
		} catch(e: any) {
			archiveError = true;
			archiveMessage = m.page_profile_error_prefix() + translateError(e);
		}
		archiveSaving = false;
	}
	let permMessage = $state('');
	let permError = $state(false);

	$effect(() => {
		if (data.groupSettings) {
			const gs = data.groupSettings;
			permForm = {
				booking_role: gs.booking_role ?? 'book',
				image_upload_role: gs.image_upload_role ?? 'book',
				article_edit_role: gs.article_edit_role ?? 'manager',
				issue_resolve_role: gs.issue_resolve_role ?? 'manager',
				manager_notes_role: gs.manager_notes_role ?? 'manager',
				personal_booking_role: gs.personal_booking_role ?? 'book',
				package_manage_role: gs.package_manage_role ?? 'trusted',
				default_access_unknown: gs.default_access_unknown ?? 'view',
				default_access_troop: gs.default_access_troop ?? 'book',
				default_access_role: gs.default_access_role ?? 'book',
				default_approval_level: gs.default_approval_level ?? 'none',
			};
		}
	});

	async function savePermissions() {
		permSaving = true;
		permMessage = '';
		permError = false;
		try {
			await api.updateGroupSettings(permForm as any);
			permMessage = m.common_saved();
			setTimeout(() => permMessage = '', 3000);
		} catch (e: any) {
			permError = true;
			permMessage = m.page_profile_error_prefix() + translateError(e);
		}
		permSaving = false;
	}

	function allowedLevels(min: string): string[] {
		const all = ['view', 'book', 'trusted', 'manager'];
		const idx = all.indexOf(min);
		return idx >= 0 ? all.slice(idx) : all;
	}

	// --- Group logo ---
	let logoUploading = $state(false);
	let logoError = $state('');

	async function handleLogoSelect(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		logoUploading = true;
		logoError = '';
		try {
			const result = await api.uploadGroupLogo(file);
			if (groupSettings) groupSettings = { ...groupSettings, logo_url: result.logo_url };
		} catch (e: any) {
			logoError = translateError(e);
		}
		logoUploading = false;
	}

	async function removeLogo() {
		if (!confirm(m.page_profile_logo_delete_confirm())) return;
		logoUploading = true;
		logoError = '';
		try {
			await api.deleteGroupLogo();
			if (groupSettings) groupSettings = { ...groupSettings, logo_url: '' };
		} catch (e: any) {
			logoError = translateError(e);
		}
		logoUploading = false;
	}

	let logoSquareUploading = $state(false);
	let logoSquareError = $state('');

	async function handleLogoSquareSelect(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		logoSquareUploading = true;
		logoSquareError = '';
		try {
			const result = await api.uploadGroupLogoSquare(file);
			if (groupSettings) groupSettings = { ...groupSettings, logo_square_url: result.logo_square_url };
		} catch (e: any) {
			logoSquareError = translateError(e);
		}
		logoSquareUploading = false;
	}

	async function removeLogoSquare() {
		if (!confirm(m.page_profile_logo_square_delete_confirm())) return;
		logoSquareUploading = true;
		logoSquareError = '';
		try {
			await api.deleteGroupLogoSquare();
			if (groupSettings) groupSettings = { ...groupSettings, logo_square_url: '' };
		} catch (e: any) {
			logoSquareError = translateError(e);
		}
		logoSquareUploading = false;
	}

	// --- Group language preference ---
	let groupLanguage = $state<string>('sv');
	let groupLanguageMessage = $state('');
	$effect(() => {
		if (data.groupSettings) groupLanguage = data.groupSettings.default_language ?? 'sv';
	});

	async function saveGroupLanguage() {
		try {
			groupSettings = await api.updateGroupSettings({ default_language: groupLanguage });
			flash((v) => groupLanguageMessage = v, m.common_saved());
		} catch(e: any) {
			groupLanguageMessage = m.page_profile_error_prefix() + translateError(e);
		}
	}
</script>

<!-- Platform/system contact (deployment ADMIN_EMAIL) -->
{#if groupSettings?.admin_email}
	<section class="mb-6 border rounded-lg p-4">
		<h3 class="font-medium mb-1">{m.page_settings_admin_contact_heading()}</h3>
		<p class="text-xs text-neutral-500 mb-2">{m.page_settings_admin_contact_desc()}</p>
		<a href="mailto:{groupSettings.admin_email}" class="text-sm text-blue-700 hover:underline break-all">{groupSettings.admin_email}</a>
	</section>
{/if}

<!-- Permissions -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_access_section()}</h3>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_access_help()}</p>
<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
		{#each permissionConfig as perm}
		<label class="flex items-center justify-between gap-2 text-sm">
				<span>{perm.label}</span>
			<select bind:value={permForm[perm.key]} class="border rounded px-2 py-1 text-sm w-32">
					{#each allowedLevels(perm.min) as l}
						<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
					{/each}
				</select>
			</label>
		{/each}
	</div>

	<h4 class="text-sm font-medium mt-4 mb-2">{m.page_profile_default_levels_heading()}</h4>
	<p class="text-xs text-neutral-500 mb-2">{m.page_profile_default_levels_help()}</p>
<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
		{#each defaultAccessConfig as cfg}
		<label class="flex items-center justify-between gap-2 text-sm">
				<span>{cfg.label}</span>
			<select bind:value={permForm[cfg.key]} class="border rounded px-2 py-1 text-sm w-32">
					{#each ['view', 'book', 'trusted', 'manager'] as l}
						<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
					{/each}
				</select>
			</label>
		{/each}
	<label class="flex items-center justify-between gap-2 text-sm">
			<span>{m.page_profile_default_approval()}</span>
		<select bind:value={permForm['default_approval_level']} class="border rounded px-2 py-1 text-sm w-32">
				<option value="none">{m.article_approval_none()}</option>
				<option value="low">{m.article_approval_low()}</option>
				<option value="high">{m.article_approval_high()}</option>
			</select>
		</label>
	</div>

	<div class="flex items-center gap-3">
	<button onclick={savePermissions} disabled={permSaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">
		{permSaving ? m.btn_saving() : m.page_profile_btn_save_permissions()}
		</button>
		{#if permMessage}
		<span class="text-sm {permError ? 'text-red-600' : 'text-green-600'}">{permMessage}</span>
		{/if}
	</div>
</section>

<!-- Auto-archive timeouts -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_archive_section()}</h3>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_archive_help()}</p>
<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
	<label class="flex items-center justify-between gap-2 text-sm">
			<span>{m.page_profile_archive_draft_days()}</span>
		<input type="number" min="0" bind:value={draftArchiveDays} class="border rounded px-2 py-1 text-sm w-20" />
		</label>
	<label class="flex items-center justify-between gap-2 text-sm">
			<span>{m.page_profile_archive_rejected_days()}</span>
		<input type="number" min="0" bind:value={rejectedArchiveDays} class="border rounded px-2 py-1 text-sm w-20" />
		</label>
	</div>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_archive_zero_hint()}</p>
	<div class="flex items-center gap-3">
	<button onclick={saveArchiveSettings} disabled={archiveSaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">
		{archiveSaving ? m.btn_saving() : m.btn_save()}
	</button>
		{#if archiveMessage}
		<span class="text-sm {archiveError ? 'text-red-600' : 'text-green-600'}">{archiveMessage}</span>
		{/if}
	</div>
</section>

<!-- Logo -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_logo_heading()}</h3>
	<DemoLock demo={data.demo}>
	<p class="text-xs text-neutral-500 mb-3">{m.page_profile_logo_help()}</p>
	<div class="flex items-center gap-4">
		{#if groupSettings?.logo_url}
		<img src={groupSettings.logo_url} alt={m.page_profile_logo_heading()} class="h-16 max-w-[16rem] object-contain border rounded bg-white px-2" />
		{:else}
		<div class="h-16 w-40 border rounded bg-neutral-50 flex items-center justify-center text-neutral-300 text-xs">{m.page_profile_logo_none()}</div>
		{/if}
		<div class="flex flex-col gap-2">
			<div class="flex items-center gap-2">
			<input type="file" accept="image/*" onchange={handleLogoSelect} disabled={logoUploading} class="text-sm file:mr-2 file:px-3 file:py-1 file:rounded file:border file:border-neutral-300 file:bg-white file:text-sm file:text-neutral-700 file:cursor-pointer hover:file:bg-neutral-50" />
				{#if logoUploading}
					<span class="text-sm text-neutral-400">{m.page_profile_logo_uploading()}</span>
				{/if}
			</div>
			{#if groupSettings?.logo_url}
			<button onclick={removeLogo} disabled={logoUploading} class="text-sm text-red-600 hover:underline text-left disabled:opacity-50">
				{m.page_profile_logo_btn_remove()}
			</button>
			{/if}
		</div>
	</div>
	{#if logoError}
		<p class="text-xs text-red-600 mt-2">{logoError}</p>
	{/if}

	<div class="border-t mt-4 pt-4">
		<h4 class="text-sm font-medium mb-1">{m.page_profile_logo_square_heading()}</h4>
		<p class="text-xs text-neutral-500 mb-3">{m.page_profile_logo_square_help()}</p>
		<div class="flex items-center gap-4">
			{#if groupSettings?.logo_square_url}
			<img src={groupSettings.logo_square_url} alt={m.page_profile_logo_square_heading()} class="h-16 max-w-[8rem] object-contain border rounded bg-white px-2" />
			{:else}
			<div class="h-16 w-24 border rounded bg-neutral-50 flex items-center justify-center text-neutral-300 text-xs">{m.page_profile_logo_none()}</div>
			{/if}
			<div class="flex flex-col gap-2">
				<div class="flex items-center gap-2">
				<input type="file" accept="image/*" onchange={handleLogoSquareSelect} disabled={logoSquareUploading} class="text-sm file:mr-2 file:px-3 file:py-1 file:rounded file:border file:border-neutral-300 file:bg-white file:text-sm file:text-neutral-700 file:cursor-pointer hover:file:bg-neutral-50" />
					{#if logoSquareUploading}
						<span class="text-sm text-neutral-400">{m.page_profile_logo_uploading()}</span>
					{/if}
				</div>
				{#if groupSettings?.logo_square_url}
				<button onclick={removeLogoSquare} disabled={logoSquareUploading} class="text-sm text-red-600 hover:underline text-left disabled:opacity-50">
					{m.page_profile_logo_btn_remove()}
				</button>
				{/if}
			</div>
		</div>
		{#if logoSquareError}
			<p class="text-xs text-red-600 mt-2">{logoSquareError}</p>
		{/if}
	</div>
	</DemoLock>
</section>

<!-- Group language -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-2">{m.page_profile_language_label()}</h3>
	<div class="flex items-center gap-3">
	<label class="text-sm text-neutral-700" for="group-language">{m.page_profile_group_language_label()}</label>
	<select id="group-language" bind:value={groupLanguage} class="border rounded px-2 py-1 text-sm">
			<option value="sv">Svenska</option>
			<option value="en">English</option>
		</select>
	<button onclick={saveGroupLanguage} class="text-sm bg-blue-700 text-white px-3 py-1 rounded">{m.btn_save()}</button>
	{#if groupLanguageMessage}<span class="text-sm text-green-600">{groupLanguageMessage}</span>{/if}
	</div>
</section>

<!-- Custom notification domain -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-2">{m.page_profile_domain_heading()}</h3>
	<p class="text-sm text-neutral-600 mb-3">{m.page_profile_domain_help()}</p>
	{#if !groupSettings?.base_url_status || groupSettings.base_url_status === 'unset'}
		<p class="text-sm text-neutral-500 break-all">
			{#if groupSettings?.base_url_effective}
				{m.page_profile_domain_none({ url: groupSettings.base_url_effective })}
			{:else}
				{m.page_profile_domain_none_unset()}
			{/if}
		</p>
	{:else}
		<div class="space-y-2">
			<div class="flex flex-wrap items-center gap-2">
				<span class="text-sm font-mono break-all">{groupSettings.base_url}</span>
				{#if groupSettings.base_url_status === 'pending'}
					<span class="text-xs font-medium px-2 py-0.5 rounded bg-amber-100 text-amber-800">{m.page_profile_domain_status_pending()}</span>
				{:else if groupSettings.base_url_status === 'active'}
					<span class="text-xs font-medium px-2 py-0.5 rounded bg-green-100 text-green-800">{m.page_profile_domain_status_active()}</span>
				{:else if groupSettings.base_url_status === 'failing'}
					<span class="text-xs font-medium px-2 py-0.5 rounded bg-red-100 text-red-800">{m.page_profile_domain_status_failing()}</span>
				{/if}
			</div>
			{#if groupSettings.base_url_effective !== groupSettings.base_url || groupSettings.base_url_status !== 'active'}
				<p class="text-sm text-neutral-600 break-all">
					{m.page_profile_domain_effective({ url: groupSettings.base_url_effective })}
				</p>
			{/if}
			{#if groupSettings.base_url_checked_at}
				<p class="text-sm text-neutral-500">
					{m.page_profile_domain_last_checked({ time: new Date(groupSettings.base_url_checked_at).toLocaleString() })}
				</p>
			{/if}
			{#if groupSettings.base_url_last_error}
				<p class="text-sm text-red-600 break-all">
					{m.page_profile_domain_last_error({ error: groupSettings.base_url_last_error })}
				</p>
			{/if}
		</div>
	{/if}
</section>
