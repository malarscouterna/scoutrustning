<script lang="ts">
	import { createApiClient } from '#lib/api/client.ts';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import MyImages from '#lib/components/settings/MyImages.svelte';
	import NotificationPrefs from '#lib/components/settings/NotificationPrefs.svelte';
	import type { PageData } from './$types';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { switchGroup } from '#lib/activeGroup.ts';
	import { orgTypeLabel } from '#lib/org.ts';
	import type { TeamMembership } from '#lib/user.ts';

	let { data }: { data: PageData } = $props();
	let user = $derived(data.user);
	const api = createApiClient();

	let teamsByAccess = $derived(
		(user?.teams ?? []).reduce((acc: Record<string, TeamMembership[]>, t) => {
			(acc[t.access_level] ??= []).push(t);
			return acc;
		}, {} as Record<string, TeamMembership[]>)
	);

	const roleRank: Record<string, number> = { view: 0, book: 1, trusted: 2, manager: 3 };
	let canBeAssignedIssue = $derived(
		roleRank[user?.max_access ?? 'view'] >= roleRank[data.groupSettings?.issue_resolve_role ?? 'manager']
	);

	// --- User language preference ---
	let userLanguage = $state<string>('sv');
	$effect(() => { userLanguage = data.user?.language ?? 'sv'; });
	let languageSaving = $state(false);
	let languageMessage = $state('');

	let groupLanguage = $derived(data.groupSettings?.default_language ?? 'sv');

	// --- Account removal ---
	let removeConfirming = $state(false);
	let removing = $state(false);
	let removeError = $state('');

	let signoutForm = $state<HTMLFormElement | undefined>();

	async function removeAccount() {
		removing = true;
		removeError = '';
		try {
			await api.removeAccount();
			signoutForm?.submit();
		} catch (e: any) {
			removeError = m.page_profile_remove_error();
			removing = false;
		}
	}

	async function saveLanguage() {
		languageSaving = true;
		languageMessage = '';
		try {
			await api.updateLanguage(userLanguage);
			// Set cookie immediately client-side so the next page load activates the language in one step.
			document.cookie = `paraglide_lang=${userLanguage}; path=/; max-age=${60 * 60 * 24 * 365}; samesite=lax`;
			location.reload();
		} catch (e: any) {
			languageMessage = m.page_profile_error_prefix() + translateError(e);
			languageSaving = false;
		}
	}
</script>

{#if user}
	<section class="mb-6 border rounded-lg p-4">
		<h2 class="font-medium mb-3">{m.page_profile_permissions_heading()}</h2>

		{#if user.teams?.length === 0}
			<p class="text-sm text-neutral-500">{m.page_profile_no_teams()}</p>
		{:else}
			<div class="space-y-3">
				{#each Object.entries(teamsByAccess) as [level, teams]}
					<div class="bg-neutral-50 rounded-lg px-4 py-3">
						<div class="font-medium text-sm">{msg(`team_access_${level}`) ?? level}</div>
						<div class="text-xs text-neutral-500 mb-2">{msg(`team_access_${level}_description`) ?? ''}</div>
						<div class="flex flex-wrap gap-2">
							{#each teams as team}
							<span class="text-xs bg-white text-neutral-700 px-2 py-1 rounded shadow-sm">
									{team.team_name}

									<span class="text-neutral-400">
										{team.team_type === 'troop' ? m.team_type_troop() : m.team_type_role()}{team.member_only ? ` · ${m.team_member_scout()}` : ''}
									</span>
								</span>
							{/each}
						</div>
					</div>
				{/each}
			</div>
		{/if}
	</section>

	{#if (user?.groups?.length ?? 0) > 1}
		<section class="mb-6 border rounded-lg p-4">
			<h2 class="font-medium mb-3">{m.user_info_card_groups_heading()}</h2>
			<ul class="space-y-1">
				{#each user!.groups as group}
					<li>
						<button
							type="button"
							disabled={group.id === user!.group_id}
							onclick={() => switchGroup(group.id)}
							class="w-full flex items-center justify-between gap-2 rounded px-2 py-1 text-sm text-left {group.id === user!.group_id ? 'bg-blue-50 font-medium' : 'hover:bg-neutral-50'}"
						>
						<span>{group.name} <span class="text-neutral-400 text-xs">{orgTypeLabel(group.type)}</span></span>
							{#if group.id === user!.group_id}
								<span class="text-neutral-500 text-xs">{m.user_info_card_current_group_badge()}</span>
							{/if}
						</button>
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	<section class="mb-6 border rounded-lg p-4">
		<h2 class="font-medium mb-3">{m.page_profile_settings_heading()}</h2>
		<div class="flex items-center gap-3">
		<label class="text-sm text-neutral-700" for="user-language">{m.page_profile_language_label()}</label>
		<select id="user-language" bind:value={userLanguage} class="border rounded px-2 py-1 text-sm">
			<option value="sv">Svenska{groupLanguage !== 'sv' ? '' : ` ${m.page_profile_language_group_default()}`}</option>
			<option value="en">English{groupLanguage !== 'en' ? '' : ` ${m.page_profile_language_group_default()}`}</option>
			</select>
		<button onclick={saveLanguage} disabled={languageSaving} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
			{languageSaving ? m.btn_saving() : m.btn_save()}
		</button>
		{#if languageMessage}<span class="text-sm text-green-600">{languageMessage}</span>{/if}
		</div>
		<p class="text-xs text-neutral-400 mt-2">{m.page_profile_language_hint()}</p>
	</section>

	<NotificationPrefs
		{user}
		demo={data.demo}
		prefs={data.notificationPrefs}
		{canBeAssignedIssue}
	/>

	<MyImages />

		<form method="POST" action="/auth/signout" class="mt-4">
		<button type="submit" class="text-sm text-red-600 hover:underline">{m.page_profile_btn_logout()}</button>
		</form>

	<form method="POST" action="/auth/signout" bind:this={signoutForm} class="hidden"></form>

		<section class="mt-8 border border-red-200 rounded-lg p-4">
			<h2 class="font-medium mb-1 text-red-700">{m.page_profile_danger_zone_heading()}</h2>
		<p class="text-sm text-neutral-600 mb-3">
			{m.page_profile_danger_zone_description()}
		</p>
		<DemoLock demo={data.demo}>
		{#if removeError}<p class="text-sm text-red-600 mb-2">{removeError}</p>{/if}
			{#if !removeConfirming}
				<button
					type="button"
					onclick={() => removeConfirming = true}
					class="text-sm text-red-600 hover:underline"
				>{m.page_profile_btn_remove_account()}</button>
			{:else}
				<div class="flex items-center gap-3">
					<button
						type="button"
						onclick={removeAccount}
						disabled={removing}
						class="text-sm bg-red-600 text-white px-3 py-1 rounded disabled:opacity-50"
					>{m.page_profile_btn_remove_confirm()}</button>
					<button
						type="button"
						onclick={() => removeConfirming = false}
						class="text-sm text-neutral-500 hover:underline"
					>{m.btn_cancel()}</button>
				</div>
			{/if}
		</DemoLock>
		</section>
{/if}
