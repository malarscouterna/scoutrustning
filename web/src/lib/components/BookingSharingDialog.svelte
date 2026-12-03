<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		createApiClient,
		type BookingShare,
		type SharePermission
	} from '#lib/api/client.ts';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { msg } from '#lib/msg.ts';
	import { translateError } from '#lib/errors.ts';

	interface Props {
		bookingId: string;
		open: boolean;
		shares: BookingShare[];
		/** Called with the updated list after every successful add or removal. */
		onSharesChange: (shares: BookingShare[]) => void;
		/** Display name of the booking's owner (team, external borrower, or creator). */
		ownerLabel: string;
		/** True for a personal booking (no team and no external borrower). */
		isPersonal?: boolean;
		primaryTeamId?: string | null;
	}

	let {
		bookingId,
		open = $bindable(),
		shares,
		onSharesChange,
		ownerLabel,
		isPersonal = false,
		primaryTeamId = null
	}: Props = $props();

	const api = createApiClient();

	let target = $state<'person' | 'team'>('person');
	let permission = $state<SharePermission>('edit');
	let error = $state('');
	let saving = $state(false);
	let removingId = $state('');

	let userSearch = $state('');
	let userResults = $state<{ id: string; name: string; picture: string | null }[]>([]);
	let userSearching = $state(false);
	let selectedUser = $state<{ id: string; name: string; picture: string | null } | null>(null);
	let userSearchTimer: ReturnType<typeof setTimeout> | null = null;
	let userSearchSeq = 0;

	let teams = $state<{ id: string; name: string; type: string }[]>([]);
	let teamsLoaded = false;
	let selectedTeamId = $state('');

	// Focus handling: move focus into the dialog when it opens and hand it back
	// to whatever opened it on close. No full trap - initial focus is enough.
	let dialogEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	$effect(() => {
		if (!open) return;
		const el = dialogEl;
		if (!el) return;
		restoreFocusEl =
			document.activeElement instanceof HTMLElement ? document.activeElement : null;
		el.focus();
	});

	onDestroy(() => {
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	});

	let addableTeams = $derived(teams.filter((t) => t.id !== primaryTeamId));
	let canAdd = $derived(target === 'person' ? selectedUser !== null : selectedTeamId !== '');

	// Load the group's teams once, lazily when the team picker is first needed.
	async function loadTeams() {
		if (teamsLoaded) return;
		teamsLoaded = true;
		try {
			const result = await api.listTeams();
			teams = result.map((t) => ({ id: t.id, name: t.name, type: t.type }));
		} catch {
			teamsLoaded = false;
		}
	}

	// Debounced user search. Results are discarded when the query changes
	// mid-request (sequence guard) and when a user is already picked.
	function onUserSearchInput() {
		if (userSearchTimer) clearTimeout(userSearchTimer);
		const q = userSearch.trim();
		if (q === '' || selectedUser !== null) {
			userResults = [];
			userSearching = false;
			return;
		}
		const seq = ++userSearchSeq;
		userSearchTimer = setTimeout(async () => {
			userSearching = true;
			try {
				const results = await api.searchUsers(q);
				if (seq === userSearchSeq) userResults = results;
			} catch {
				if (seq === userSearchSeq) userResults = [];
			} finally {
				if (seq === userSearchSeq) userSearching = false;
			}
		}, 250);
	}

	onDestroy(() => {
		if (userSearchTimer) clearTimeout(userSearchTimer);
	});

	function selectUser(user: { id: string; name: string; picture: string | null }) {
		userSearchSeq++;
		selectedUser = user;
		userSearch = user.name;
		userResults = [];
	}

	function setTarget(next: 'person' | 'team') {
		userSearchSeq++;
		target = next;
		error = '';
		selectedUser = null;
		selectedTeamId = '';
		userSearch = '';
		userResults = [];
		if (next === 'team') void loadTeams();
	}

	function shareName(share: BookingShare): string {
		return share.user_id ? share.name : share.team_name ?? share.name;
	}

	async function addShare() {
		error = '';
		const userId = target === 'person' ? selectedUser?.id : undefined;
		const teamId = target === 'team' ? selectedTeamId : undefined;
		if (!userId && !teamId) return;
		saving = true;
		try {
			const updated = await api.addBookingShare(bookingId, {
				...(userId ? { user_id: userId } : { team_id: teamId }),
				permission
			});
			onSharesChange(updated);
			selectedUser = null;
			selectedTeamId = '';
			userSearch = '';
			userResults = [];
			permission = 'edit';
		} catch (e) {
			error = translateError(e);
		} finally {
			saving = false;
		}
	}

	async function removeShare(share: BookingShare) {
		if (!confirm(m.page_booking_share_confirm_remove({ name: shareName(share) }))) return;
		error = '';
		removingId = share.id;
		try {
			const updated = await api.removeBookingShare(bookingId, share.id);
			onSharesChange(updated);
		} catch (e) {
			error = translateError(e);
		} finally {
			removingId = '';
		}
	}

	function close() {
		open = false;
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && open) close();
	}
</script>

<svelte:window onkeydown={onKeydown} />

{#if open}
	<button
		type="button"
		class="fixed inset-0 z-40 bg-black/60 print:hidden"
		aria-label={m.btn_close()}
		onclick={close}
	></button>

	<div class="fixed inset-0 z-50 flex items-center justify-center p-4 pointer-events-none print:hidden">
		<div
			class="bg-white rounded-2xl shadow-xl w-full max-w-lg max-h-[calc(100dvh-2rem)] overflow-y-auto p-6 space-y-5 pointer-events-auto"
			role="dialog"
			aria-modal="true"
			aria-labelledby="booking-sharing-heading"
			tabindex="-1"
			bind:this={dialogEl}
		>
			<div class="flex items-start justify-between gap-2">
				<div>
					<h2 id="booking-sharing-heading" class="font-semibold text-base">
						{m.page_booking_share_dialog_title()}
					</h2>
					<p class="text-sm text-neutral-500 mt-1">
						{isPersonal
							? m.page_booking_share_intro_personal()
							: m.page_booking_share_intro({ owner: ownerLabel })}
					</p>
				</div>
				<button
					type="button"
					onclick={close}
					aria-label={m.btn_close()}
					class="text-neutral-400 hover:text-neutral-700 shrink-0 text-lg leading-none"
				>×</button>
			</div>

			{#if error}
				<p class="text-sm text-red-600">{error}</p>
			{/if}

			<div>
				<p class="text-xs font-medium text-neutral-500 mb-1">
					{m.page_booking_share_current_heading()}
				</p>
				{#if shares.length === 0}
					<p class="text-sm text-neutral-500">{m.page_booking_share_empty()}</p>
				{:else}
					<ul class="space-y-2">
						{#each shares as share (share.id)}
							<li class="flex flex-wrap items-center justify-between gap-2">
								<div class="flex flex-wrap items-center gap-2 min-w-0">
									{#if share.user_id}
										<UserAvatar name={share.name} picture={share.picture} size={24} />
										<span class="text-sm truncate">{share.name}</span>
									{:else}
										<span class="text-sm">{share.team_name ?? share.name}</span>
										{#if share.team_type}
											<span class="text-xs bg-neutral-100 text-neutral-600 px-1.5 py-0.5 rounded">
												{msg('team_type_' + share.team_type) ?? share.team_type}
											</span>
										{/if}
									{/if}
									<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">
										{msg('page_booking_share_permission_' + share.permission) ?? share.permission}
									</span>
								</div>
								<button
									type="button"
									onclick={() => removeShare(share)}
									disabled={removingId === share.id}
									aria-label={m.page_booking_share_btn_remove_aria({ name: shareName(share) })}
									class="text-sm text-red-600 underline disabled:opacity-50"
								>{m.page_booking_share_btn_remove()}</button>
							</li>
						{/each}
					</ul>
				{/if}
			</div>

			<div class="border-t pt-4 space-y-3">
				<p class="text-xs font-medium text-neutral-500">{m.page_booking_share_add_heading()}</p>

				<div>
					<span class="block text-xs font-medium text-neutral-500 mb-1">
						{m.page_booking_share_target_label()}
					</span>
					<div class="flex gap-2">
						<button
							type="button"
							onclick={() => setTarget('person')}
							aria-pressed={target === 'person'}
							class="px-3 py-1.5 rounded text-sm {target === 'person' ? 'bg-blue-700 text-white' : 'bg-neutral-100'}"
						>{m.page_booking_share_target_person()}</button>
						<button
							type="button"
							onclick={() => setTarget('team')}
							aria-pressed={target === 'team'}
							class="px-3 py-1.5 rounded text-sm {target === 'team' ? 'bg-blue-700 text-white' : 'bg-neutral-100'}"
						>{m.page_booking_share_target_team()}</button>
					</div>
					<p class="text-xs text-neutral-500 mt-1">{m.page_booking_share_target_hint()}</p>
				</div>

				{#if target === 'person'}
					{#if selectedUser}
						<div class="flex items-center gap-2 border rounded px-3 py-2 bg-neutral-50">
							<UserAvatar name={selectedUser.name} picture={selectedUser.picture} size={24} />
							<span class="text-sm flex-1 min-w-0 truncate">{selectedUser.name}</span>
							<button
								type="button"
								onclick={() => (selectedUser = null)}
								class="text-neutral-400 hover:text-neutral-700 text-lg leading-none"
								aria-label={m.btn_close()}
							>×</button>
						</div>
					{:else}
						<div class="relative">
							<label for="share-user-search" class="sr-only">
								{m.page_booking_share_search_placeholder()}
							</label>
							<input
								id="share-user-search"
								type="search"
								bind:value={userSearch}
								oninput={onUserSearchInput}
								onblur={() => {
									if (userSearchTimer) clearTimeout(userSearchTimer);
									setTimeout(() => {
										userResults = [];
									}, 150);
								}}
								placeholder={m.page_booking_share_search_placeholder()}
								class="w-full border rounded px-3 py-2 text-sm"
								autocomplete="off"
							/>
							{#if userSearching}
								<span class="absolute right-3 top-2 text-xs text-neutral-400">{m.btn_loading()}</span>
							{/if}
							{#if userResults.length > 0}
								<ul class="absolute z-10 w-full bg-white border rounded shadow-lg mt-1 max-h-60 overflow-y-auto">
									{#each userResults as user (user.id)}
										<li>
											<button
												type="button"
												onmousedown={() => selectUser(user)}
												class="w-full text-left px-3 py-2 text-sm hover:bg-neutral-50 flex items-center gap-2"
											>
												<UserAvatar name={user.name} picture={user.picture} size={24} />
												<span>{user.name}</span>
											</button>
										</li>
									{/each}
								</ul>
							{:else if !userSearching && userSearch.trim() !== ''}
								<p class="text-xs text-neutral-500 mt-1">{m.page_booking_share_search_empty()}</p>
							{/if}
						</div>
					{/if}
				{:else}
					<label for="share-team-select" class="sr-only">{m.page_booking_share_select_team()}</label>
					<select
						id="share-team-select"
						bind:value={selectedTeamId}
						class="w-full border rounded px-3 py-2 text-sm"
					>
						<option value="">{m.page_booking_share_select_team()}</option>
						{#each addableTeams as team (team.id)}
							<option value={team.id}>
								{team.name} ({msg('team_type_' + team.type) ?? team.type})
							</option>
						{/each}
					</select>
				{/if}

				<div>
					<label for="share-permission-select" class="block text-xs font-medium text-neutral-500 mb-1">
						{m.page_booking_share_permission_label()}
					</label>
					<select
						id="share-permission-select"
						bind:value={permission}
						class="w-full border rounded px-3 py-2 text-sm"
					>
						<option value="edit">{m.page_booking_share_permission_edit()}</option>
						<option value="view">{m.page_booking_share_permission_view()}</option>
					</select>
				</div>

				<button
					type="button"
					onclick={addShare}
					disabled={saving || !canAdd}
					class="bg-blue-700 text-white px-4 py-2 rounded text-sm disabled:opacity-50"
				>{saving ? m.btn_saving() : m.page_booking_share_btn_add()}</button>
			</div>
		</div>
	</div>
{/if}
