<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { page } from '$app/state';
	import { createApiClient, type TeamMember, type TeamOverview } from '#lib/api/client.ts';
	import SheetDialog from '#lib/components/SheetDialog.svelte';
	import TeamSettings from '#lib/components/settings/TeamSettings.svelte';
	import WhoCanBook from '#lib/components/settings/WhoCanBook.svelte';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import UserInfoCard from '#lib/components/UserInfoCard.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { msg } from '#lib/msg.ts';
	import { translateError } from '#lib/errors.ts';
	import { accessLevels, confirmOwnAccess } from '#lib/settings.ts';
	import { accessAtLeast } from '#lib/user.ts';

	interface Props {
		team: TeamOverview;
		demo?: boolean;
		/** `rights` when the change may affect what the current user may do or sees. */
		onchanged: (rights: boolean) => void;
		ondelete: () => void;
		onclose: () => void;
	}

	let { team, demo, onchanged, ondelete, onclose }: Props = $props();

	const api = createApiClient();

	let error = $state('');
	let editingName = $state(false);
	let nameDraft = $state('');
	let renameButton = $state<HTMLButtonElement | null>(null);

	let members = $state<TeamMember[] | null>(null);
	let membersError = $state(false);
	let selectedMember = $state<string | null>(null);
	let memberCardOpen = $state(false);

	let mapping = $derived(team.claim_mappings[0]);
	let canLetMembersBook = $derived(team.type === 'troop' && accessAtLeast(team.access_level, 'book'));

	onMount(async () => {
		try {
			members = await api.listTeamMembers(team.id);
		} catch {
			membersError = true;
		}
	});

	async function update(patch: Parameters<typeof api.updateTeam>[1]): Promise<boolean> {
		error = '';
		if (patch.access_level && !confirmOwnAccess(page.data.user, team, patch.access_level)) return false;
		try {
			await api.updateTeam(team.id, patch);
		} catch (e) {
			error = translateError(e);
			return false;
		}
		onchanged(true);
		return true;
	}

	// A refused choice is put back in the select.
	async function choose(select: HTMLSelectElement, patch: Parameters<typeof update>[0], previous: string) {
		if (!(await update(patch))) select.value = previous;
	}

	function startRename() {
		nameDraft = team.name;
		editingName = true;
	}

	async function endRename() {
		editingName = false;
		await tick();
		renameButton?.focus();
	}

	async function rename() {
		if (!nameDraft.trim()) return;
		if (await update({ name: nameDraft.trim() })) await endRename();
	}

	async function remove() {
		if (!confirm(m.page_profile_delete_team_confirm({ teamName: team.name }))) return;
		error = '';
		try {
			await api.deleteTeam(team.id);
		} catch (e) {
			error = translateError(e);
			return;
		}
		ondelete();
	}

	function openMember(id: string) {
		selectedMember = id;
		memberCardOpen = true;
	}
</script>

<SheetDialog
	title={team.name}
	size="large"
	onClose={onclose}
	onCloseStacked={memberCardOpen ? () => (memberCardOpen = false) : undefined}
>
	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{error}</div>
	{/if}

	<div class="space-y-3">
		<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-neutral-500">
			<span>{msg(`team_type_${team.type}`)}</span>
			{#if mapping}
				<span class="break-all">{m.page_profile_scoutnet_id()}: {mapping.claim_scope}:{mapping.claim_id}</span>
			{/if}
		</div>

		{#if editingName}
			<form
				class="flex flex-wrap items-center gap-2"
				onsubmit={(e) => {
					e.preventDefault();
					rename();
				}}
			>
				<input
					type="text"
					bind:value={nameDraft}
					{@attach (el) => el.focus()}
					aria-label={m.page_profile_team_name_label()}
					onkeydown={(e) => {
						if (e.key !== 'Escape') return;
						// Cancels the rename, not the dialog.
						e.stopPropagation();
						endRename();
					}}
					class="border rounded px-2 py-1 text-sm flex-1 min-w-[150px] max-w-xs"
				/>
				<button type="submit" class="text-sm text-blue-700 underline">{m.btn_save()}</button>
				<button type="button" onclick={endRename} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
			</form>
		{:else}
			<div class="flex flex-wrap gap-3">
				<button type="button" bind:this={renameButton} onclick={startRename} class="text-sm text-blue-700 underline">{m.page_profile_btn_rename()}</button>
				<button type="button" onclick={remove} class="text-sm text-red-600 underline">{m.btn_delete()}</button>
			</div>
		{/if}

		<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
			<label class="flex items-center gap-1.5 text-sm min-w-0 max-w-full">
				<span class="text-neutral-600">{m.page_profile_access_level_label()}</span>
				<select
					value={team.access_level}
					onchange={(e) => choose(e.currentTarget, { access_level: e.currentTarget.value }, team.access_level)}
					class="border rounded px-2 py-1 text-sm min-w-0"
					aria-label={m.page_profile_change_access_aria()}
				>
					{#each accessLevels as level (level)}
						<option value={level}>{msg(`team_access_${level}`)}</option>
					{/each}
				</select>
			</label>
			{#if canLetMembersBook}
				<WhoCanBook
					membersCanBook={team.members_can_book}
					onchoose={(value) => update({ members_can_book: value })}
				/>
			{/if}
		</div>
		{#if canLetMembersBook}
			<p class="text-xs text-neutral-500">{m.page_profile_who_can_book_help()}</p>
		{/if}
	</div>

	<div class="border-t pt-3">
		<TeamSettings
			{team}
			{demo}
			onsaved={() => onchanged(false)}
			failures={{ email: team.email.failure, gchat: team.gchat.failure }}
		/>
	</div>

	<div class="border-t pt-3">
		<h4 class="text-sm font-semibold text-neutral-700 mb-1">
			{m.team_members_heading({ count: String(members?.length ?? team.member_count) })}
		</h4>
		<p class="text-xs text-neutral-500 mb-2">{m.team_members_hint()}</p>
		{#if membersError}
			<p class="text-sm text-red-600" role="alert">{m.team_members_load_error()}</p>
		{:else if !members}
			<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
		{:else if members.length === 0}
			<p class="text-sm text-neutral-500">{m.contact_managers_no_members()}</p>
		{:else}
			<ul class="grid grid-cols-1 sm:grid-cols-2 gap-x-4">
				{#each members as member (member.id)}
					<li class="min-w-0">
						<button
							type="button"
							onclick={(e) => {
								// Safari does not focus a clicked button; the card returns focus here.
								e.currentTarget.focus();
								openMember(member.id);
							}}
							class="w-full flex items-center gap-2 rounded px-1 py-1.5 text-left hover:bg-neutral-50"
						>
							<UserAvatar name={member.name} picture={member.picture} size={28} />
							<span class="text-sm truncate">{member.name}</span>
							{#if member.member_only}
								<span class="text-xs bg-neutral-100 text-neutral-600 rounded px-1.5 py-0.5 shrink-0">{m.team_member_scout()}</span>
							{/if}
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</SheetDialog>

{#if selectedMember}
	<UserInfoCard bind:open={memberCardOpen} userId={selectedMember} />
{/if}
