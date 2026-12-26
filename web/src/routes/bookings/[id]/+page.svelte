<script lang="ts">
	import { createApiClient, type ApplyPackageResult, type Booking, type BookingItem, type BookingShare, type EquipmentPackage, type MergeCandidate } from '#lib/api/client.ts';
	import BookingItemsList from '#lib/components/BookingItemsList.svelte';
	import BookingPrintList from '#lib/components/BookingPrintList.svelte';
	import PickupChecklist from '#lib/components/PickupChecklist.svelte';
	import ReturnChecklist from '#lib/components/ReturnChecklist.svelte';
	import AddItemSheet from '#lib/components/AddItemSheet.svelte';
	import ComparePackageDialog from '#lib/components/ComparePackageDialog.svelte';
	import PackagePicker from '#lib/components/PackagePicker.svelte';
	import SaveAsPackageDialog from '#lib/components/SaveAsPackageDialog.svelte';
	import PackageApplyResult from '#lib/components/PackageApplyResult.svelte';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import UserBadge from '#lib/components/UserBadge.svelte';
	import BookingCommentThread from '#lib/components/BookingCommentThread.svelte';
	import CopyBookingModal from '#lib/components/CopyBookingModal.svelte';
	import CloseBookingDialog from '#lib/components/CloseBookingDialog.svelte';
	import MergeBookingDialog from '#lib/components/MergeBookingDialog.svelte';
	import BookingSharingDialog from '#lib/components/BookingSharingDialog.svelte';
	import { isManager as checkManager, canManagePackages } from '#lib/user.ts';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import type { PageData } from './$types';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onDestroy, tick } from 'svelte';
	import { msg } from '#lib/msg.ts';
	import { bookingStatusColors } from '#lib/styles.ts';
	import { displayBookingStatus, canCopyBooking } from '#lib/bookings.ts';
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
	let canClose = $state(data.can_close);
	// Shares changed in the sharing dialog override the server-loaded list until
	// the next navigation. Keyed by booking id so switching bookings resets it.
	let shareOverride = $state<{ bookingId: string; shares: BookingShare[] } | null>(null);
	let shares = $derived(
		shareOverride && shareOverride.bookingId === booking.id ? shareOverride.shares : data.shares
	);
	let error = $state('');
	let message = $state('');

	$effect(() => {
		booking = data.booking;
		items = data.items;
		autoApproves = data.auto_approves;
		archiveDeadline = data.archive_deadline;
		blockedItems = data.blocked_items;
		canClose = data.can_close;
	});

	// Access gating: the owner, the primary team and managers may manage shares
	// and cancel; editors can change contents and run pickup/return; viewers are
	// read-only but may still comment.
	let canManage = $derived(data.can_manage_shares);
	let canEdit = $derived(data.caller_access !== 'view' && data.caller_access !== '');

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
			canClose = result.can_close;
			// Adding items can reopen the booking, so keep its status in step.
			if (result.booking.status !== booking.status) booking = result.booking;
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
					canClose = result.can_close;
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
	let showPackagePicker = $state(false);
	let showSaveAsPackage = $state(false);
	let showComparePackage = $state(false);
	// Items not picked up are not saved, so at least one other item is needed.
	let canSaveAsPackage = $derived(
		data.caller_access !== '' &&
			canManagePackages(data.user) &&
			items.some((i) => i.pickup_status !== 'not_picked_up')
	);
	// Outcome of the last "fill from package"; stays visible until dismissed.
	let packageOutcome = $state<{ result: ApplyPackageResult; packageName: string; reopened: boolean } | null>(null);

	async function handlePackageApplied(result: ApplyPackageResult, pkg: EquipmentPackage) {
		const statusBefore = booking.status;
		showPackagePicker = false;
		try {
			await reload();
		} catch (e) {
			error = translateError(e);
		}
		packageOutcome = {
			result,
			packageName: pkg.name,
			reopened: statusBefore !== 'draft' && booking.status === 'draft'
		};
		eventsRefreshKey++;
		// The pickup bar sits at the bottom of a long page; bring the outcome into view.
		await tick();
		window.scrollTo({ top: 0, behavior: 'smooth' });
	}

	// Adding equipment that needs approval from the pickup list, before anything
	// is collected, returns the booking to draft and ends the pickup.
	$effect(() => {
		if (pickupMode && booking.status === 'draft') {
			pickupMode = false;
			message = m.page_booking_pickup_reopened();
		}
	});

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

	// Opening the list changes nothing; ticking the first item starts the pickup.
	function openPickupList() {
		const cartId = cart.id;
		if (cartId && cartId !== booking.id) {
			if (!confirm(m.page_booking_confirm_clear_cart())) return;
			cart.clear();
		}
		pickupMode = true;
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

	let showCloseDialog = $state(false);

	async function handleClosed() {
		showCloseDialog = false;
		error = '';
		try {
			await reload();
		} catch (e) {
			error = translateError(e);
		}
		eventsRefreshKey++;
		message = m.booking_close_done();
		setTimeout(() => message = '', 4000);
	}

	// Something is broken or missing: everything counts as collected and the
	// ordinary return checklist takes over.
	async function handleCloseViaReturn() {
		showCloseDialog = false;
		error = '';
		try {
			await reload();
			returnMode = true;
		} catch (e) {
			error = translateError(e);
		}
		eventsRefreshKey++;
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

	// The link to merge is only offered when there is something to merge.
	let showMergeDialog = $state(false);
	let mergeCandidates = $state<MergeCandidate[]>([]);
	let mergeRefreshKey = $state(0);

	$effect(() => {
		mergeRefreshKey;
		const id = booking.id;
		mergeCandidates = [];
		// Read so that the list is loaded again when they change.
		booking.status;
		anyReturnStarted;
		if (!canManage) return;
		api.listMergeCandidates(id)
			.then((list) => { if (booking.id === id) mergeCandidates = list; })
			.catch(() => {});
	});

	async function handleMerged() {
		showMergeDialog = false;
		error = '';
		try {
			await reload();
		} catch (e) {
			error = translateError(e);
		}
		eventsRefreshKey++;
		mergeRefreshKey++;
		message = m.booking_merge_success();
		setTimeout(() => message = '', 4000);
		window.scrollTo({ top: 0, behavior: 'smooth' });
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

	// --- Sharing (collaborative bookings) ---

	let showShareDialog = $state(false);

	function handleSharesChange(next: BookingShare[]) {
		shareOverride = { bookingId: booking.id, shares: next };
		// Share add/remove logs a shares_changed event; reload the thread so it shows.
		eventsRefreshKey++;
	}

	// Ownership never changes: a share is an extra grant on top of the owner
	// (team, external borrower, or the creating person).
	let ownerLabel = $derived(
		booking.team_name ?? booking.used_by_external ?? booking.creator_name ?? ''
	);
	let isPersonalOwner = $derived(!booking.team_name && !booking.used_by_external);
</script>

<!-- The fixed pickup bar wraps to several rows on narrow screens, so reserve more room there. -->
<div class="max-w-4xl mx-auto p-4 print:hidden {pickupMode ? 'pb-48 sm:pb-28' : returnMode ? 'pb-24' : ''}">
	{#if message}
		<div class="bg-green-50 border border-green-200 rounded p-3 mt-4 text-green-800 text-sm">{message}</div>
	{/if}

	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-3 mt-4 text-red-800 text-sm">{error}</div>
	{/if}

	{#if packageOutcome}
		<PackageApplyResult
			result={packageOutcome.result}
			packageName={packageOutcome.packageName}
			reopened={packageOutcome.reopened}
			onDismiss={() => packageOutcome = null}
		/>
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

			<!-- Sharing: ownership never changes. Anyone who can view sees who else
			     has access; only people who can manage shares get the Dela action. -->
			{#if shares.length > 0 || canManage}
			<div class="flex flex-wrap items-center gap-2 text-sm text-neutral-500 mb-3">
				<span>{m.page_booking_share_row_label()}</span>
				{#if shares.length === 0}
					<span class="text-neutral-400">{m.page_booking_share_row_empty()}</span>
				{:else}
					{#each shares as share (share.id)}
						<span class="inline-flex items-center gap-1.5 rounded bg-neutral-50 px-2 py-1 text-xs">
							{#if share.user_id}
								<UserAvatar name={share.name} picture={share.picture} size={16} />
								<span class="text-neutral-700">{share.name}</span>
							{:else}
								<span class="text-neutral-700">{share.team_name ?? share.name}</span>
								{#if share.team_type}
									<span class="text-neutral-400">
										({msg('team_type_' + share.team_type) ?? share.team_type})
									</span>
								{/if}
							{/if}
							<span class="bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">
								{msg('page_booking_share_permission_' + share.permission) ?? share.permission}
							</span>
						</span>
					{/each}
				{/if}
				{#if canManage}
					<button
						type="button"
						onclick={() => showShareDialog = true}
						class="text-blue-700 underline"
					>{m.page_booking_share_btn_open()}</button>
				{/if}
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
				{#if canManage}
					<button
						type="button"
						onclick={() => showShareDialog = true}
						class="rounded border border-neutral-300 px-3 py-2 text-sm text-blue-700 hover:bg-neutral-50"
					>
						{m.page_booking_share_btn_open()}
					</button>
				{/if}
			</div>

			{#if canEdit && booking.status === 'picked_up'}
				<div class="flex flex-wrap gap-2 mb-4">
					<button onclick={() => pickupMode = true} class="bg-blue-700 text-white px-4 py-2 rounded text-sm">
						{allPickedUp ? m.page_booking_btn_view_pickup() : m.page_booking_btn_continue_pickup()}
					</button>
					{#if anyPickedUp}
						<button onclick={() => returnMode = true} class="bg-green-700 text-white px-4 py-2 rounded text-sm">
							{anyReturnStarted ? m.page_booking_btn_continue_return() : m.page_booking_btn_start_return()}
						</button>
					{/if}
				</div>
			{/if}
			{#if canEdit && (booking.status === 'confirmed' || booking.status === 'approved')}
				<button onclick={openPickupList} class="bg-blue-700 text-white px-4 py-2 rounded text-sm mb-4">{m.page_booking_btn_open_pickup()}</button>
			{/if}

			{#if canEdit && canClose}
				<div class="mb-4">
					<button type="button" onclick={() => (showCloseDialog = true)} class="border border-neutral-400 rounded px-4 py-2 text-sm">{m.booking_close_btn()}</button>
				</div>
			{/if}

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
				{#if canCopyBooking(data.user, booking)}
					<button
						onclick={() => showCopyModal = true}
						class="text-sm text-blue-700 underline"
					>{m.copy_booking_btn()}</button>
				{/if}
				{#if canManage && mergeCandidates.length > 0}
					<button
						type="button"
						onclick={() => (showMergeDialog = true)}
						class="text-sm text-blue-700 underline text-left"
					>{m.booking_merge_btn()}</button>
				{/if}
				{#if data.caller_access !== '' && booking.status !== 'cancelled'}
					<button
						type="button"
						onclick={() => (showComparePackage = true)}
						class="text-sm text-blue-700 underline"
					>{m.package_compare_btn()}</button>
				{/if}
				{#if canSaveAsPackage}
					<button
						type="button"
						onclick={() => (showSaveAsPackage = true)}
						class="text-sm text-blue-700 underline"
					>{m.package_save_from_booking()}</button>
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
	<div class="fixed bottom-0 left-0 right-0 bg-white border-t px-4 py-3 flex flex-wrap gap-3 z-40 shadow-lg print:hidden">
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
				<button
					onclick={() => showPackagePicker = true}
					class="border border-blue-700 text-blue-700 rounded px-4 py-2 text-sm"
				>{m.package_btn_fill()}</button>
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
		{items}
		onAdded={async () => { await reload(); showAddItemSheet = false; }}
		onClose={() => showAddItemSheet = false}
	/>
{/if}

{#if showSaveAsPackage && data.user}
	<SaveAsPackageDialog
		user={data.user}
		bookingId={booking.id}
		initialName={booking.title ?? ''}
		onSaved={(pkg) => {
			showSaveAsPackage = false;
			message = m.package_saved_named({ name: pkg.name });
			setTimeout(() => (message = ''), 4000);
			window.scrollTo({ top: 0, behavior: 'smooth' });
		}}
		onClose={() => (showSaveAsPackage = false)}
	/>
{/if}

{#if showComparePackage}
	<ComparePackageDialog
		bookingId={booking.id}
		canAdd={canEdit && ['draft', 'submitted', 'approved', 'confirmed', 'rejected', 'picked_up'].includes(booking.status)}
		reopens={['submitted', 'approved', 'confirmed', 'rejected'].includes(booking.status)}
		onAdded={async () => {
			await reload();
			eventsRefreshKey++;
		}}
		onClose={() => (showComparePackage = false)}
	/>
{/if}

{#if showPackagePicker}
	<PackagePicker
		bookingId={booking.id}
		duringPickup
		onApplied={handlePackageApplied}
		onClose={() => showPackagePicker = false}
	/>
{/if}

{#if showCopyModal}
	<CopyBookingModal
		source={booking}
		onClose={() => showCopyModal = false}
		onCopied={handleCopied}
	/>
{/if}

{#if showCloseDialog}
	<CloseBookingDialog
		bookingId={booking.id}
		canCancel={canManage}
		onClose={() => (showCloseDialog = false)}
		onClosed={handleClosed}
		onOpenReturn={handleCloseViaReturn}
	/>
{/if}

{#if showMergeDialog}
	<MergeBookingDialog
		bookingId={booking.id}
		candidates={mergeCandidates}
		onClose={() => (showMergeDialog = false)}
		onMerged={handleMerged}
	/>
{/if}

{#if showShareDialog}
	<BookingSharingDialog
		bookingId={booking.id}
		bind:open={showShareDialog}
		{shares}
		onSharesChange={handleSharesChange}
		{ownerLabel}
		isPersonal={isPersonalOwner}
		primaryTeamId={booking.used_by_team_id}
	/>
{/if}
