<script lang="ts">
	import { createApiClient, type Booking, type BookingItem, type BookingParticipant, type BookingParticipantRole } from '#lib/api/client.ts';
	import BookingItemsList from '#lib/components/BookingItemsList.svelte';
	import BookingPrintList from '#lib/components/BookingPrintList.svelte';
	import PickupChecklist from '#lib/components/PickupChecklist.svelte';
	import ReturnChecklist from '#lib/components/ReturnChecklist.svelte';
	import AddItemSheet from '#lib/components/AddItemSheet.svelte';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import UserBadge from '#lib/components/UserBadge.svelte';
	import BookingCommentThread from '#lib/components/BookingCommentThread.svelte';
	import CopyBookingModal from '#lib/components/CopyBookingModal.svelte';
	import { isManager as checkManager, canBook } from '#lib/user.ts';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import type { PageData } from './$types';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onDestroy } from 'svelte';
	import { msg } from '#lib/msg.ts';
	import { bookingStatusColors } from '#lib/styles.ts';
	import { displayBookingStatus } from '#lib/bookings.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';

	let { data }: { data: PageData } = $props();

	const api = createApiClient();

	// svelte-ignore state_referenced_locally
	let booking = $state(data.booking);
	// svelte-ignore state_referenced_locally
	let items = $state(data.items);
	// svelte-ignore state_referenced_locally
	let autoApproves = $state(data.auto_approves);
	// svelte-ignore state_referenced_locally
	let archiveDeadline = $state(data.archive_deadline);
	// svelte-ignore state_referenced_locally
	let blockedItems = $state(data.blocked_items);
	// svelte-ignore state_referenced_locally
	let participants = $state(data.participants);
	let error = $state('');
	let message = $state('');

	$effect(() => {
		booking = data.booking;
		items = data.items;
		autoApproves = data.auto_approves;
		archiveDeadline = data.archive_deadline;
		blockedItems = data.blocked_items;
		participants = data.participants;
	});

	// Role gating for collaborative bookings: managers can add/remove participants
	// and cancel; editors can change contents and run pickup/return; viewers are
	// read-only but may still comment.
	let canManage = $derived(data.can_manage_participants);
	let canEdit = $derived(data.caller_role !== 'viewer' && data.caller_role !== '');

	// Countdown tick for the archive-deadline banner - updated every 30s, not every
	// second, since the display only shows minute-level granularity.
	let nowTick = $state(Date.now());
	let countdownTimer: ReturnType<typeof setInterval> | null = null;
	$effect(() => {
		countdownTimer = setInterval(() => nowTick = Date.now(), 30_000);
		return () => { if (countdownTimer) clearInterval(countdownTimer); };
	});

	function formatCountdown(msLeft: number): string {
		const totalMinutes = Math.max(0, Math.floor(msLeft / 60_000));
		const days = Math.floor(totalMinutes / (24 * 60));
		const hours = Math.floor(totalMinutes % (24 * 60) / 60);
		const minutes = totalMinutes % 60;
		if (days > 0) {
			return m.page_booking_archive_countdown_days({ days: String(days), hours: String(hours) });
		}
		return m.page_booking_archive_countdown_hours({ hours: String(hours), minutes: String(minutes) });
	}

	$effect(() => {
		const urlMsg = page.url.searchParams.get('msg');
		if (urlMsg) {
			message = urlMsg;
			history.replaceState({}, '', page.url.pathname);
			setTimeout(() => message = '', 4000);
		}
	});

	let reloading = false;

	async function reload(): Promise<BookingItem[]> {
		reloading = true;
		try {
			const result = await api.getBooking(booking.id);
			items = result.items;
			autoApproves = result.auto_approves;
			archiveDeadline = result.archive_deadline;
			blockedItems = result.blocked_items;
			return result.items;
		} finally {
			reloading = false;
		}
	}

	let pollTimer: ReturnType<typeof setInterval> | null = null;

	function startPolling() {
		stopPolling();
		pollTimer = setInterval(async () => {
				if (reloading) return;
				try {
					const result = await api.getBooking(booking.id);
					items = result.items;
					autoApproves = result.auto_approves;
					archiveDeadline = result.archive_deadline;
					blockedItems = result.blocked_items;
					if (result.booking.status !== booking.status) {
						booking = result.booking;
					}
				} catch {
					/* ignore poll errors */
				}
			},
			10_000
		);
	}

	function stopPolling() {
		if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
	}

	$effect(() => {
		const active = !['returned', 'cancelled', 'rejected'].includes(booking.status);
		if (active) startPolling(); else stopPolling();
	});

	onDestroy(stopPolling);

	let editable = $derived(
		canEdit && ['draft', 'submitted', 'approved', 'confirmed', 'rejected'].includes(booking.status)
	);

	let cancellable = $derived(
		canManage && ['draft', 'submitted', 'approved', 'confirmed', 'rejected'].includes(booking.status)
	);

	let anyPickedUp = $derived(items.some((i) => i.pickup_status === 'picked_up' || i.pickup_status === 'swapped'));
	let allPickedUp = $derived(items.length > 0 && items.every((i) => i.pickup_status));
	let displayStatus = $derived(displayBookingStatus(booking, allPickedUp));
	let printStatusLabel = $derived(msg(`booking_status_${displayStatus}`) ?? displayStatus);
	let dateLocale = $derived(data.user?.language === 'en' ? 'en-GB' : 'sv-SE');
	let blockedDateFormatter = $derived(
		new Intl.DateTimeFormat(dateLocale, { dateStyle: 'medium', timeZone: 'Europe/Stockholm' })
	);
	let anyReturnStarted = $derived(items.some((i) => i.return_status && i.return_status !== 'pending'));

	let pickupMode = $state(false);
	let finishingPickup = $state(false);
	let returnMode = $state(false);
	let showAddItemSheet = $state(false);

	// Auto-resume return mode if a return was already started
	$effect(() => {
		if (anyReturnStarted && booking.status === 'picked_up') {
			returnMode = true;
		}
	});

	async function submitBooking() {
		error = '';
		try {
			booking = await api.submitBooking(booking.id, submitMessage || undefined, forceApproval || undefined);
			message = booking.status === 'confirmed' ? m.page_booking_confirmed() : m.page_booking_submitted();
			submitMessage = '';
			forceApproval = false;
			setTimeout(() => message = '', 4000);
			eventsRefreshKey++;
		} catch (e) {
			error = translateError(e);
		}
	}

	async function cancelBooking() {
		if (!confirm(m.common_confirm())) return;
		error = '';
		try {
			await api.cancelBooking(booking.id);
			if (booking.status === 'draft') {
				window.location.href = '/bookings';
			} else {
				booking = { ...booking, status: 'cancelled' };
			}
		} catch (e) {
			error = translateError(e);
		}
	}

	async function startPickup() {
		error = '';
		const cartId = cart.id;
		if (cartId && cartId !== booking.id) {
			if (!confirm(m.page_booking_confirm_clear_cart())) return;
			cart.clear();
		}
		try {
			booking = await api.pickupBooking(booking.id);
			pickupMode = true;
			message = m.page_booking_pickup_started();
			setTimeout(() => message = '', 4000);
		} catch (e) {
			error = translateError(e);
		}
	}

	async function finishPickup() {
		if (!confirm(m.page_booking_confirm_finish_pickup())) return;
		error = '';
		finishingPickup = true;
		try {
			await api.finishPickup(booking.id);
			await reload();
			pickupMode = false;
			message = m.page_booking_pickup_finished();
			setTimeout(() => message = '', 4000);
		} catch (e) {
			error = translateError(e);
		} finally {
			finishingPickup = false;
		}
	}

	function handleBookingReturned() {
		booking = { ...booking, status: 'returned' };
		returnMode = false;
		message = m.page_booking_all_returned();
		setTimeout(() => message = '', 4000);
	}

	async function reopenBooking() {
		error = '';
		try {
			booking = { ...booking, status: 'picked_up' };
			returnMode = true;
			message = m.page_booking_reopened();
			setTimeout(() => message = '', 4000);
		} catch (e) {
			error = translateError(e);
		}
	}

	let approvalMessage = $state('');
	let submitMessage = $state('');
	let forceApproval = $state(false);
	let isManager = $derived(checkManager(data.user));
	let eventsRefreshKey = $state(0);
	let showCopyModal = $state(false);

	function handleCopied(newBookingId: string) {
		showCopyModal = false;
		goto(`/bookings/${newBookingId}?msg=${encodeURIComponent(m.copy_booking_success())}`);
	}

	let anyItemRequiresApproval = $derived(items.some((i) => i.approval_level !== 'none'));
	$effect(() => {
		if (anyItemRequiresApproval) forceApproval = true;
	});
	let needsReview = $derived(forceApproval || !autoApproves);

	async function approveBooking() {
		error = '';
		try {
			booking = await api.approveBooking(booking.id, approvalMessage);
			message = m.page_booking_confirmed();
			approvalMessage = '';
			setTimeout(() => message = '', 4000);
			eventsRefreshKey++;
		} catch (e) {
			error = translateError(e);
		}
	}

	async function rejectBooking() {
		error = '';
		try {
			booking = await api.rejectBooking(booking.id, approvalMessage);
			message = m.page_booking_rejected();
			approvalMessage = '';
			setTimeout(() => message = '', 4000);
			eventsRefreshKey++;
		} catch (e) {
			error = translateError(e);
		}
	}

	// --- Participants (collaborative bookings) ---

	let showAddParticipant = $state(false);
	let participantTarget = $state<'person' | 'team'>('person');
	let participantRole = $state<BookingParticipantRole>('editor');
	let participantError = $state('');
	let participantSaving = $state(false);
	let participantRemovingId = $state('');

	let userSearch = $state('');
	let userResults = $state<{ id: string; name: string; picture: string | null }[]>([]);
	let userSearching = $state(false);
	let selectedUser = $state<{ id: string; name: string; picture: string | null } | null>(null);
	let userSearchTimer: ReturnType<typeof setTimeout> | null = null;
	let userSearchSeq = 0;

	let groupTeams = $state<{ id: string; name: string; type: string }[]>([]);
	let teamsLoaded = false;
	let selectedTeamId = $state('');

	let addableTeams = $derived(groupTeams.filter((t) => t.id !== booking.used_by_team_id));
	let canAddParticipant = $derived(
		participantTarget === 'person' ? selectedUser !== null : selectedTeamId !== ''
	);

	// Debounced user search for the person picker. Results are discarded when the
	// query changes mid-request (sequence guard) and when a user is already picked.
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

	async function toggleAddParticipant() {
		showAddParticipant = !showAddParticipant;
		participantError = '';
		if (showAddParticipant && !teamsLoaded) {
			teamsLoaded = true;
			try {
				groupTeams = (await api.listTeams()).map((t) => ({ id: t.id, name: t.name, type: t.type }));
			} catch {
				/* ignore - the team picker stays empty */
			}
		}
	}

	function selectParticipantUser(user: { id: string; name: string; picture: string | null }) {
		userSearchSeq++;
		selectedUser = user;
		userSearch = user.name;
		userResults = [];
	}

	function setParticipantTarget(target: 'person' | 'team') {
		userSearchSeq++;
		participantTarget = target;
		participantError = '';
		selectedUser = null;
		selectedTeamId = '';
		userSearch = '';
		userResults = [];
	}

	async function addParticipant() {
		participantError = '';
		const userId = participantTarget === 'person' ? selectedUser?.id : undefined;
		const teamId = participantTarget === 'team' ? selectedTeamId : undefined;
		if (!userId && !teamId) return;
		participantSaving = true;
		try {
			participants = await api.addBookingParticipant(booking.id, {
				...(userId ? { user_id: userId } : { team_id: teamId }),
				role: participantRole
			});
			selectedUser = null;
			selectedTeamId = '';
			userSearch = '';
			userResults = [];
			participantRole = 'editor';
		} catch (e) {
			participantError = translateError(e);
		} finally {
			participantSaving = false;
		}
	}

	async function removeParticipant(participant: BookingParticipant) {
		if (!confirm(m.page_booking_participant_confirm_remove({ name: participant.name }))) return;
		participantError = '';
		participantRemovingId = participant.id;
		try {
			participants = await api.removeBookingParticipant(booking.id, participant.id);
		} catch (e) {
			participantError = translateError(e);
		} finally {
			participantRemovingId = '';
		}
	}
</script>

<div class="max-w-4xl mx-auto p-4 print:hidden" class:pb-24={pickupMode || returnMode}>
	{#if message}
		<div class="bg-green-50 border border-green-200 rounded p-3 mt-4 text-green-800 text-sm">{message}</div>
	{/if}

	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-3 mt-4 text-red-800 text-sm">{error}</div>
	{/if}

	{#if !pickupMode && !returnMode}
		<div class="mt-4 mb-6">
			<div class="flex items-center gap-3 mb-2">
				<h1 class="text-heading-sm font-bold">
					{booking.start_date} — {booking.end_date}
				</h1>
				<span class="text-sm px-2 py-0.5 rounded {bookingStatusColors[displayStatus] ?? 'bg-neutral-100'}">
					{msg(`booking_status_${displayStatus}`) ?? displayStatus}
				</span>
			</div>
			{#if booking.title}
				<p class="text-neutral-600 mb-2">{booking.title}</p>
			{/if}
			<p class="text-sm text-neutral-500 mb-3">
				{#if booking.team_name}
					{m.page_booking_for_label()} <span class="font-medium text-blue-700">{booking.team_name}</span>
				{:else if booking.used_by_external}
					{m.page_booking_for_label()} {booking.used_by_external}
				{/if}
			</p>

			{#if booking.creator_name}
				<div class="flex items-center gap-2 text-sm text-neutral-500 mb-3">
					<span>{m.page_booking_created_by_label()}</span>
					<UserBadge userId={booking.created_by} name={booking.creator_name} picture={booking.creator_picture} contextBookingId={booking.id} size={18} />
				</div>
			{/if}

			<!-- Auto-archive countdown: draft-with-items or rejected-awaiting-resubmission,
			     per group settings (docs/implementation/pre-release.md "Booking auto-archive setting").
			     Urgency increases (amber → red) under 24h left; hidden once the deadline
			     has passed (a poll will pick up the resulting cancelled status shortly). -->
			{#if archiveDeadline && (booking.status === 'draft' || booking.status === 'rejected')}
				{@const msLeft = new Date(archiveDeadline).getTime() - nowTick}
				{#if msLeft > 0}
					<div class="border rounded p-3 mb-4 text-sm {msLeft < 24 * 3600_000 ? 'bg-red-50 border-red-300 text-red-900' : 'bg-amber-50 border-amber-300 text-amber-900'}">
						<p class="font-medium mb-1">{formatCountdown(msLeft)}</p>
						<p>{booking.status === 'draft' ? m.page_booking_archive_hint_draft() : m.page_booking_archive_hint_rejected()}</p>
					</div>
				{/if}
			{/if}

			<!-- Blocked items: this booking's own items still waiting on an exact unit
			     another booking hasn't returned (docs/implementation/delayed-return-swap.md). Clears
			     once auto-swap resolves it or the holder returns the item. -->
			{#if blockedItems.length > 0}
				<div class="border rounded p-3 mb-4 text-sm bg-amber-50 border-amber-300 text-amber-900 space-y-2">
					<p class="font-medium">{m.page_booking_blocked_items_heading()}</p>
					{#each blockedItems as blocked (blocked.booking_item_id)}
						<div class="flex items-center gap-2 flex-wrap">
							<span>{m.page_booking_blocked_item_row({ name: blocked.common_name || blocked.commercial_name })}</span>
							<UserBadge userId={blocked.holder_user_id} name={blocked.holder_name ?? ''} picture={blocked.holder_picture} contextBookingId={blocked.holder_booking_id} size={18} />
							{#if blocked.expected_return_date}
								<span>{m.page_booking_blocked_expected_return({ date: blockedDateFormatter.format(new Date(blocked.expected_return_date)) })}</span>
							{/if}
						</div>
					{/each}
				</div>
			{/if}

			<!-- Section 1: booking details -->
			<div class="flex flex-wrap items-center gap-2 mb-4">
				{#if editable}
					<a href="/book?id={booking.id}" class="inline-block bg-blue-700 text-white px-4 py-2 rounded text-sm">{m.btn_edit()}</a>
				{/if}
				<button
					type="button"
					onclick={() => window.print()}
					class="rounded border border-neutral-300 px-3 py-2 text-sm text-neutral-600 hover:bg-neutral-50"
				>
					{m.page_browse_btn_print()}
				</button>
			</div>

			{#if canEdit && booking.status === 'picked_up'}
				<div class="flex flex-wrap gap-2 mb-4">
					<button onclick={() => pickupMode = true} class="bg-blue-700 text-white px-4 py-2 rounded text-sm">
						{allPickedUp ? m.page_booking_btn_view_pickup() : m.page_booking_btn_continue_pickup()}
					</button>
					<button onclick={() => returnMode = true} class="bg-green-700 text-white px-4 py-2 rounded text-sm">
						{anyReturnStarted ? m.page_booking_btn_continue_return() : m.page_booking_btn_start_return()}
					</button>
				</div>
			{/if}
			{#if canEdit && (booking.status === 'confirmed' || booking.status === 'approved')}
				<button onclick={startPickup} class="bg-blue-700 text-white px-4 py-2 rounded text-sm mb-4">{m.page_booking_btn_start_pickup()}</button>
			{/if}

			<!-- Participants: always listed for anyone who can view the booking. The
			     add/remove controls are limited to the booking owner, its primary team
			     and equipment managers (can_manage_participants from the API). -->
			<section class="border rounded p-4 mb-4">
				<div class="flex flex-wrap items-center justify-between gap-2 mb-2">
					<h2 class="font-medium">{m.page_booking_participants_heading()}</h2>
					{#if canManage}
						<button
							type="button"
							onclick={toggleAddParticipant}
							class="text-sm text-blue-700 underline"
						>{showAddParticipant ? m.btn_close() : m.page_booking_participant_btn_add()}</button>
					{/if}
				</div>

				{#if participantError}
					<p class="text-red-600 text-sm mb-2">{participantError}</p>
				{/if}

				{#if participants.length === 0}
					<p class="text-sm text-neutral-500">{m.page_booking_participants_empty()}</p>
				{:else}
					<ul class="space-y-2">
						{#each participants as participant (participant.id)}
							<li class="flex flex-wrap items-center justify-between gap-2">
								<div class="flex flex-wrap items-center gap-2 min-w-0">
									{#if participant.user_id}
										<UserBadge
											userId={participant.user_id}
											name={participant.name}
											picture={participant.picture}
											contextBookingId={booking.id}
											size={20}
										/>
									{:else}
										<span class="text-sm">{participant.team_name ?? participant.name}</span>
										{#if participant.team_type}
											<span class="text-xs bg-neutral-100 text-neutral-600 px-1.5 py-0.5 rounded">
												{msg('team_type_' + participant.team_type) ?? participant.team_type}
											</span>
										{/if}
									{/if}
									<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">
										{msg('page_booking_participant_role_' + participant.role) ?? participant.role}
									</span>
								</div>
								{#if canManage}
									<button
										type="button"
										onclick={() => removeParticipant(participant)}
										disabled={participantRemovingId === participant.id}
										class="text-sm text-red-600 underline disabled:opacity-50"
									>{m.page_booking_participant_btn_remove()}</button>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}

				{#if canManage && showAddParticipant}
					<div class="border-t mt-3 pt-3 space-y-3">
						<div>
							<span class="block text-xs font-medium text-neutral-500 mb-1">{m.page_booking_participant_target_label()}</span>
							<div class="flex gap-2">
								<button
									type="button"
									onclick={() => setParticipantTarget('person')}
									aria-pressed={participantTarget === 'person'}
									class="px-3 py-1.5 rounded text-sm {participantTarget === 'person' ? 'bg-blue-700 text-white' : 'bg-neutral-100'}"
								>{m.page_booking_participant_target_person()}</button>
								<button
									type="button"
									onclick={() => setParticipantTarget('team')}
									aria-pressed={participantTarget === 'team'}
									class="px-3 py-1.5 rounded text-sm {participantTarget === 'team' ? 'bg-blue-700 text-white' : 'bg-neutral-100'}"
								>{m.page_booking_participant_target_team()}</button>
							</div>
						</div>

						{#if participantTarget === 'person'}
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
									<label for="participant-user-search" class="sr-only">{m.page_booking_participant_search_placeholder()}</label>
									<input
										id="participant-user-search"
										type="search"
										bind:value={userSearch}
										oninput={onUserSearchInput}
										onblur={() => { if (userSearchTimer) clearTimeout(userSearchTimer); setTimeout(() => { userResults = []; }, 150); }}
										placeholder={m.page_booking_participant_search_placeholder()}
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
														onmousedown={() => selectParticipantUser(user)}
														class="w-full text-left px-3 py-2 text-sm hover:bg-neutral-50 flex items-center gap-2"
													>
														<UserAvatar name={user.name} picture={user.picture} size={24} />
														<span>{user.name}</span>
													</button>
												</li>
											{/each}
										</ul>
									{:else if !userSearching && userSearch.trim() !== ''}
										<p class="text-xs text-neutral-500 mt-1">{m.page_booking_participant_search_empty()}</p>
									{/if}
								</div>
							{/if}
						{:else}
							<label for="participant-team-select" class="sr-only">{m.page_booking_participant_select_team()}</label>
							<select
								id="participant-team-select"
								bind:value={selectedTeamId}
								class="w-full border rounded px-3 py-2 text-sm"
							>
								<option value="">{m.page_booking_participant_select_team()}</option>
								{#each addableTeams as team (team.id)}
									<option value={team.id}>{team.name} ({msg('team_type_' + team.type) ?? team.type})</option>
								{/each}
							</select>
						{/if}

						<div>
							<label for="participant-role-select" class="block text-xs font-medium text-neutral-500 mb-1">
								{m.page_booking_participant_role_label()}
							</label>
							<select
								id="participant-role-select"
								bind:value={participantRole}
								class="w-full border rounded px-3 py-2 text-sm"
							>
								<option value="editor">{m.page_booking_participant_role_editor()}</option>
								<option value="viewer">{m.page_booking_participant_role_viewer()}</option>
							</select>
						</div>

						<button
							type="button"
							onclick={addParticipant}
							disabled={participantSaving || !canAddParticipant}
							class="bg-blue-700 text-white px-4 py-2 rounded text-sm disabled:opacity-50"
						>{participantSaving ? m.btn_saving() : m.btn_add()}</button>
					</div>
				{/if}
			</section>

			<!-- Section 2: comment thread - always visible -->
			<BookingCommentThread bookingId={booking.id} refreshKey={eventsRefreshKey} />

			<!-- Section 3: approval action area -->
			{#if isManager && booking.status === 'submitted'}
				<div class="border rounded p-4 mb-3 bg-orange-50">
					<p class="text-sm font-medium text-orange-800 mb-2">{m.page_booking_pending_message()}</p>
					<textarea
						bind:value={approvalMessage}
						placeholder={m.page_booking_message_to_booker()}
						class="w-full border rounded px-3 py-2 text-sm mb-2"
						rows="2"
					></textarea>
					<div class="flex gap-2">
						<button onclick={approveBooking} class="bg-green-700 text-white px-4 py-2 rounded text-sm">{m.page_booking_btn_approve()}</button>
						<button onclick={rejectBooking} class="bg-red-600 text-white px-4 py-2 rounded text-sm">{m.page_booking_btn_reject()}</button>
					</div>
				</div>
			{/if}

			{#if canEdit && !isManager && (booking.status === 'draft' || booking.status === 'rejected')}
				<div class="border rounded p-4 mb-3 bg-neutral-50">
					{#if booking.status === 'rejected'}
						<p class="text-sm font-medium text-red-700 mb-2">{m.page_booking_rejected_notice()}</p>
					{/if}
					<textarea
						bind:value={submitMessage}
						placeholder={m.page_booking_message_to_manager()}
						class="w-full border rounded px-3 py-2 text-sm mb-2"
						rows="2"
					></textarea>
					<div class="flex items-center gap-3 mb-2">
						<button onclick={submitBooking} class="bg-green-700 text-white px-4 py-2 rounded text-sm">{m.page_booking_btn_submit()}</button>
						<label
							class="flex items-center gap-1.5 text-sm text-neutral-600"
							title={anyItemRequiresApproval ? m.page_booking_confirmation_locked_tooltip() : undefined}
						>
							<input type="checkbox" bind:checked={forceApproval} disabled={anyItemRequiresApproval} />
							{m.page_booking_wants_confirmation()}
						</label>
					</div>
					<p class="text-xs text-neutral-500">
						{needsReview ? m.page_booking_needs_review_line() : m.page_booking_auto_approves_line()}
					</p>
				</div>
			{/if}

			<div class="flex flex-wrap items-center gap-2">
				{#if cancellable}
					<button onclick={cancelBooking} class="text-sm text-red-600 underline">
						{booking.status === 'draft' ? m.page_booking_btn_delete_draft() : m.page_booking_btn_cancel()}
					</button>
				{/if}
				{#if canBook(data.user)}
					<button
						onclick={() => showCopyModal = true}
						class="text-sm text-blue-700 underline"
					>{m.copy_booking_btn()}</button>
				{/if}
			</div>
		</div>

		<h2 class="font-medium mb-2">{m.page_booking_items_heading({ count: String(items.length) })}</h2>
		{#if booking.status === 'returned'}
			<BookingItemsList items={items} />

			{#if canEdit}
				<button
					onclick={reopenBooking}
					class="mt-4 text-sm text-blue-700 underline"
				>{m.page_booking_btn_reopen()}</button>
			{/if}
		{:else}
			<BookingItemsList items={items} />
		{/if}
	{:else if pickupMode}
		<PickupChecklist
			bookingId={booking.id}
			items={items}
			startDate={booking.start_date}
			endDate={booking.end_date}
			onUpdate={reload}
		/>
	{:else if returnMode}
		<ReturnChecklist
			bookingId={booking.id}
			items={items}
			onUpdate={reload}
			onBookingReturned={handleBookingReturned}
		/>
	{/if}
</div>

<BookingPrintList
	booking={booking}
	items={items}
	groupName={page.data.user?.group_name ?? ''}
	statusLabel={printStatusLabel}
	{dateLocale}
/>

{#if pickupMode || returnMode}
	<div class="fixed bottom-0 left-0 right-0 bg-white border-t px-4 py-3 flex gap-3 z-40 shadow-lg print:hidden">
		<button
			onclick={() => { pickupMode = false; returnMode = false; }}
			class="border rounded px-4 py-2 text-sm text-neutral-700"
		>← Tillbaka</button>
		{#if pickupMode}
			{#if canEdit}
				<button
					onclick={() => showAddItemSheet = true}
					class="bg-blue-700 text-white rounded px-4 py-2 text-sm"
				>+ {m.page_booking_btn_add_items()}</button>
				{#if !allPickedUp && anyPickedUp}
					<button
						onclick={finishPickup}
						disabled={finishingPickup}
						class="bg-green-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
					>{m.page_booking_btn_finish_pickup()}</button>
				{/if}
			{/if}
		{/if}
	</div>
{/if}

{#if showAddItemSheet}
	<AddItemSheet
		bookingId={booking.id}
		startDate={booking.start_date}
		endDate={booking.end_date}
		onAdded={async () => { await reload(); showAddItemSheet = false; }}
		onClose={() => showAddItemSheet = false}
	/>
{/if}

{#if showCopyModal}
	<CopyBookingModal
		source={booking}
		onClose={() => showCopyModal = false}
		onCopied={handleCopied}
	/>
{/if}
