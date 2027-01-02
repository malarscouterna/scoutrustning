<script lang="ts">
	import {
		createApiClient,
		type Booking,
		type BookingCallerAccess,
		type BookingItem,
		type ApplyPackageResult,
		type EquipmentPackage,
		type Team,
		ApiError
	} from '#lib/api/client.ts';
	import { isManager as isManagerUser, canBookPersonal, accessAtLeast, bookingAccess, type TeamMembership } from '#lib/user.ts';
	import { articleRemovalPriority, productName } from '#lib/articles.ts';
	import { page } from '$app/state';
	import { beforeNavigate, goto } from '$app/navigation';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import BookingItemsList from '#lib/components/BookingItemsList.svelte';
	import BookingCommentThread from '#lib/components/BookingCommentThread.svelte';
	import PackagePicker from '#lib/components/PackagePicker.svelte';
	import PackageApplyResult from '#lib/components/PackageApplyResult.svelte';
	import { onMount, untrack } from 'svelte';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { bookingDateLimits, bookingDateProblem } from '#lib/bookingDates.ts';

	interface Props {
		data: {
			teams: Team[];
			existing: {
				booking: Booking;
				items: BookingItem[];
				archive_deadline: string | null;
				caller_access: BookingCallerAccess;
				can_manage_shares: boolean;
			} | null;
		};
	}

	let { data }: Props = $props();

	const api = createApiClient();

	let isManager = $derived(isManagerUser(page.data.user));
	let canPersonal = $derived(canBookPersonal(page.data.user));
	// A team the caller can only view in cannot be booked for; managers can book for any.
	let myTeamSet = $derived(
		new Set(
			(page.data.user?.teams ?? [])
				.filter((t: TeamMembership) => isManager || accessAtLeast(t.access_level, 'book'))
				.map((t: TeamMembership) => t.team_name)
		)
	);
	// The edit form keeps showing the booking's current team even if the caller could not pick it.
	let currentTeamId = $derived(data.existing?.booking.used_by_team_id);
	let userTeams = $derived.by(() => {
		const all = isManager
			? data.teams
			: data.teams.filter((u) => myTeamSet.has(u.name) || u.id === currentTeamId);

		return [...all].sort((a, b) => {
			const aIsMine = myTeamSet.has(a.name) ? 0 : 2;
			const bIsMine = myTeamSet.has(b.name) ? 0 : 2;
			const aType = a.type === 'troop' ? 0 : 1;
			const bType = b.type === 'troop' ? 0 : 1;
			const aKey = aIsMine + aType;
			const bKey = bIsMine + bType;
			if (aKey !== bKey) return aKey - bKey;
			return a.name.localeCompare(b.name);
		});
	});

	// Create mode state
	let newStartDate = $state('');
	let newEndDate = $state('');
	let newTitle = $state('');
	let defaultUnit = $derived.by(() => {
		const myTeams = data.teams.filter((u) => myTeamSet.has(u.name));
		const troop = myTeams.find((u) => u.type === 'troop');
		if (troop) return troop.id;
		const role = myTeams.find((u) => u.type === 'role');
		if (role) return role.id;
		return '';
	});
	let newUnit = $state('');
	let newUnitInitialized = $state(false);
	$effect(() => {
		if (!newUnitInitialized && defaultUnit) {
			newUnit = defaultUnit;
			newUnitInitialized = true;
		}
	});
	let creating = $state(false);
	let createError = $state('');

	// Why the create button is disabled, shown next to it.
	let createLimits = $derived(bookingDateLimits(isManager));
	let createDateProblem = $derived(bookingDateProblem(newStartDate, newEndDate, isManager));
	let createMissing = $derived(missingFields(newStartDate, newEndDate, newTitle));
	let canCreate = $derived(!createDateProblem && createMissing.length === 0);

	function missingFields(start: string, end: string, bookingTitle: string): string[] {
		const missing: string[] = [];
		if (!start) missing.push(m.error_invalid_start_date());
		if (!end) missing.push(m.error_invalid_end_date());
		if (!bookingTitle.trim()) missing.push(m.error_title_is_required());
		return missing;
	}

	async function createBooking() {
		if (!canCreate || creating) return;
		creating = true;
		createError = '';
		try {
			const booking = await api.createBooking({
				start_date: newStartDate,
				end_date: newEndDate,
				title: newTitle,
				used_by_team_id: newUnit || undefined
			});
			cart.activate(booking.id);
			goto(`/book?id=${booking.id}`);
		} catch (e) {
			createError = translateError(e);
		}
		creating = false;
	}

	// Cart management state (when ?id is present). Initialize from the server data
	// so a fresh instance always renders the edit form before effects run.
	let bookingId = $derived(data.existing?.booking.id ?? null);
	let startDate = $state(untrack(() => data.existing?.booking.start_date ?? ''));
	let endDate = $state(untrack(() => data.existing?.booking.end_date ?? ''));
	let title = $state(untrack(() => data.existing?.booking.title ?? ''));
	let selectedUnit = $state(untrack(() => data.existing?.booking.used_by_team_id ?? ''));
	let cartItems = $state<BookingItem[]>(untrack(() => data.existing?.items ?? []));
	// Errors are shown next to the control that caused them.
	let saveError = $state('');
	let itemError = $state<{ key: string; message: string } | null>(null);
	let actionError = $state('');
	let cancelError = $state('');
	let message = $state('');
	let saving = $state(false);
	let submitting = $state(false);
	let submitted = $state(false);
	let reopenedFrom = $state<string | null>(null);

	// What the server holds. Applying a package checks availability against the
	// saved dates, so that button waits until the dates on screen have been saved.
	let savedStartDate = $state(untrack(() => data.existing?.booking.start_date ?? ''));
	let savedEndDate = $state(untrack(() => data.existing?.booking.end_date ?? ''));
	let savedTitle = $state(untrack(() => data.existing?.booking.title ?? ''));
	let savedUnit = $state(untrack(() => data.existing?.booking.used_by_team_id ?? ''));
	let datesSaved = $derived(startDate === savedStartDate && endDate === savedEndDate);
	let unsaved = $derived(
		!!data.existing && !submitted && (!datesSaved || title !== savedTitle || selectedUnit !== savedUnit)
	);
	let cancelled = false;
	let savedDates = $derived({ start: savedStartDate, end: savedEndDate });
	let editLimits = $derived(bookingDateLimits(isManager, savedDates));
	let dateProblem = $derived(bookingDateProblem(startDate, endDate, isManager, savedDates));
	let showPackagePicker = $state(false);
	// Outcome of the last "fill from package"; stays visible until dismissed.
	let packageOutcome = $state<{ result: ApplyPackageResult; packageName: string } | null>(null);

	// Conflict detection
	let conflictingIds = $state<Set<string>>(new Set());
	let hasConflicts = $derived(conflictingIds.size > 0);

	// Ownership never moves: only the owner, the booking's primary team and
	// equipment managers may change who the booking is for or cancel it. A
	// share with the edit permission can change title/dates/items only.
	let callerAccess = $derived(data.existing?.caller_access ?? '');
	let canManageBooking = $derived(
		(data.existing?.can_manage_shares ?? false) ||
			callerAccess === 'owner' ||
			callerAccess === 'manager'
	);

	let cancellable = $derived(
		canManageBooking &&
			['draft', 'submitted', 'approved', 'confirmed', 'rejected'].includes(
				data.existing?.booking.status ?? ''
			)
	);

	// Auto-archive countdown (docs/implementation/pre-release.md "Booking auto-archive setting") - shown
	// here too, not just the read-only detail page, since this is where a user is actually
	// working on the booking. Updated every 30s; minute-level granularity, no seconds.
	// Reopening starts a new countdown, so the loaded deadline is replaced then.
	let reopenedCountdown = $state<{ bookingId: string; status: string; deadline: string | null } | null>(null);
	let countdown = $derived(
		reopenedCountdown && reopenedCountdown.bookingId === bookingId
			? reopenedCountdown
			: { status: data.existing?.booking.status, deadline: data.existing?.archive_deadline ?? null }
	);
	let nowTick = $state(0);
	onMount(() => {
		nowTick = Date.now();
		const timer = setInterval(() => (nowTick = Date.now()), 30_000);
		return () => clearInterval(timer);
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
		const existing = data.existing;
		if (!existing) return;

		const status = existing.booking.status;
		if (['draft', 'submitted', 'approved', 'confirmed', 'rejected'].includes(status)) {
			// Pressing "Redigera" means going back to a draft: pre-checkout
			// bookings are pulled back here so browse-page add controls work.
			// Items stay reserved; the booking must be resubmitted.
			if (status !== 'draft') {
				api.reopenBooking(existing.booking.id)
					.then(async () => {
						reopenedFrom = status;
						const detail = await api.getBooking(existing.booking.id);
						reopenedCountdown = {
							bookingId: existing.booking.id,
							status: detail.booking.status,
							deadline: detail.archive_deadline
						};
					})
					.catch(() => { /* mutations below reopen too; keep the edit form usable */ });
			}
			cart.activate(existing.booking.id);
		}
	});

	function showMessage(text: string) {
		message = text;
		setTimeout(() => message = '', 4000);
	}

	// A date-change update can be hard-rejected (409) with the article_ids of
	// every unavailable item - highlight those rows using the same per-row
	// indicator as the informational post-save conflict check, so the user
	// knows which items to remove or swap.
	function flagConflictFromError(e: unknown) {
		const ids = e instanceof ApiError ? e.body?.params?.article_ids : undefined;
		if (ids) {
			conflictingIds = new Set(ids.split(','));
		}
	}

	// Leaving through the add button saves first; every other way out asks.
	beforeNavigate((navigation) => {
		if (!unsaved || cancelled) return;
		// Closing or reloading the tab gets the browser's own prompt.
		if (navigation.type === 'leave' || !confirm(m.page_book_unsaved_leave_confirm())) {
			navigation.cancel();
		}
	});

	// The floating cart can submit this booking too, so it saves the form first.
	onMount(() => {
		const id = data.existing?.booking.id;
		if (!id) return;
		return cart.onBeforeSubmit(id, async () => {
			actionError = await saveIfUnsaved();
			return actionError;
		});
	});

	/** Saves the form and returns why that failed, or '' when nothing is left unsaved. */
	async function saveIfUnsaved(): Promise<string> {
		if (!unsaved) return '';
		const problem = dateProblem || missingFields(startDate, endDate, title).join(' ');
		if (problem) return problem;
		return saveDetails();
	}

	async function openBrowse() {
		actionError = await saveIfUnsaved();
		if (actionError) return;
		const status = data.existing?.booking.status;
		if (bookingId && status && status !== 'draft' && !reopenedFrom) {
			try {
				await api.reopenBooking(bookingId);
				reopenedFrom = status;
			} catch {
				// Item mutations reopen on the server too - don't block navigation.
			}
		}
		goto('/browse');
	}

	async function saveForm() {
		if (!bookingId) return;
		// Capture what is sent: the inputs stay editable while the request runs.
		const sent = { start: startDate, end: endDate, title, unit: selectedUnit };
		await api.updateBooking(bookingId, {
			start_date: sent.start,
			end_date: sent.end,
			title: sent.title,
			used_by_team_id: sent.unit || ''
		});
		savedStartDate = sent.start;
		savedEndDate = sent.end;
		savedTitle = sent.title;
		savedUnit = sent.unit;
	}

	async function saveDetails(): Promise<string> {
		if (!bookingId) return '';
		saving = true;
		saveError = '';
		actionError = '';
		itemError = null;
		conflictingIds = new Set();
		let failure = '';
		try {
			await saveForm();
			// Check for conflicts after date change. exclude_own_items must be
			// false here: we're revalidating the booking's own current items
			// against the (possibly unchanged) date range, not offering new
			// items to add - the default (true) would flag every held item
			// as unavailable since it excludes them from the result set.
			const available = await api.listAvailableArticles(savedStartDate, savedEndDate, { exclude_booking_id: bookingId, exclude_own_items: false });

			const availableIds = new Set(available.map((a) => a.id));
			const conflicts = new Set(cartItems.filter((item) => !availableIds.has(item.article_id)).map((item) => item.article_id));

			conflictingIds = conflicts;
			if (conflicts.size === 0) {
				showMessage(m.page_book_changes_saved());
			}
		} catch (e) {
			failure = translateError(e);
			flagConflictFromError(e);
		}
		saving = false;
		return failure;
	}

	async function clickSave() {
		saveError = await saveDetails();
	}

	function setItemError(commercialName: string, locationName: string, e: unknown) {
		itemError = { key: `${commercialName}||${locationName}`, message: translateError(e) };
	}

	async function addOneToCart(commercialName: string, locationName: string) {
		if (!bookingId) return;
		itemError = null;
		try {
			await api.addBookingItems(bookingId, commercialName, 1, locationName);
			const result = await api.getBooking(bookingId);
			cartItems = result.items;
			cart.refresh(); // Notify FloatingCart to reload
		} catch (e) {
			setItemError(commercialName, locationName, e);
		}
	}

	async function handlePackageApplied(result: ApplyPackageResult, pkg: EquipmentPackage) {
		showPackagePicker = false;
		actionError = '';
		try {
			const detail = await api.getBooking(bookingId!);
			cartItems = detail.items;
			cart.refresh(); // Notify FloatingCart to reload
			// Only a pre-checkout booking is reopened, and only when something was
			// added. Trust the stored status: a picked_up booking stays picked_up.
			const status = data.existing?.booking.status;
			if (status && status !== 'draft' && detail.booking.status === 'draft' && !reopenedFrom) {
				reopenedFrom = status;
			}
		} catch (e) {
			actionError = translateError(e);
		}
		packageOutcome = { result, packageName: pkg.name };
	}

	async function removeFromCart(itemId: string) {
		if (!bookingId) return;
		itemError = null;
		const item = cartItems.find((i) => i.id === itemId);
		const articleId = item?.article_id;
		try {
			await api.removeBookingItem(bookingId, itemId);
			const result = await api.getBooking(bookingId);
			cartItems = result.items;
			cart.refresh(); // Notify FloatingCart to reload
			if (articleId && conflictingIds.has(articleId)) {
				const next = new Set(conflictingIds);
				next.delete(articleId);
				conflictingIds = next;
			}
		} catch (e) {
			if (item) setItemError(productName(item), item.location_name, e);
		}
	}

	async function removeOneFromCart(commercialName: string, locationName: string) {
		if (!bookingId) return;
		const matching = cartItems.filter((i) => productName(i) === commercialName && i.location_name === locationName);
		if (matching.length === 0) return;
		// Sort by status to remove low-priority items first
		matching.sort(
			(a, b) =>
				articleRemovalPriority(a.article_status) -
				articleRemovalPriority(b.article_status)
		);
		await removeFromCart(matching[0].id);
	}

	async function submitBooking() {
		if (!bookingId || hasConflicts) return;
		actionError = dateProblem || missingFields(startDate, endDate, title).join(' ');
		if (actionError) return;
		submitting = true;
		try {
			await saveForm();
			const booking = await api.submitBooking(bookingId);
			cart.clear();
			submitted = true;
			message = booking.status === 'confirmed' ? m.page_book_booking_confirmed() : m.page_book_booking_submitted();
		} catch (e) {
			actionError = translateError(e);
			flagConflictFromError(e);
		}
		submitting = false;
	}

	async function cancelBooking() {
		if (!bookingId) return;
		if (!confirm(m.common_confirm())) return;
		try {
			await api.cancelBooking(bookingId);
			cancelled = true;
			cart.clear();
			window.location.href = '/';
		} catch (e) {
			cancelError = translateError(e);
		}
	}
</script>

{#snippet errorBox(text: string)}
	{#if text}
		<div class="bg-red-50 border border-red-200 rounded p-3 mt-2 text-red-800 text-sm" role="alert">{text}</div>
	{/if}
{/snippet}

<div class="max-w-4xl mx-auto p-4">
	{#if !data.existing}
		<!-- Create mode -->
		<h1 class="text-heading-sm font-bold mb-4">{m.page_book_heading()}</h1>

		<div class="grid grid-cols-2 sm:flex sm:flex-wrap gap-3 mb-4">
			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_start_date()}</span>
				<input type="date" bind:value={newStartDate} min={createLimits.min} max={createLimits.max} class="border rounded px-3 py-2" />
			</label>
			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_end_date()}</span>
				<input type="date" bind:value={newEndDate} min={newStartDate || createLimits.min} max={createLimits.max} class="border rounded px-3 py-2" />
			</label>
			<label class="flex flex-col gap-1 col-span-2">
				<span class="text-sm">{m.page_book_title()}</span>
				<input type="text" bind:value={newTitle} placeholder={m.page_book_title_placeholder()} class="border rounded px-3 py-2" />
			</label>
			<label class="flex flex-col gap-1 col-span-2">
				<span class="text-sm">{m.page_book_booked_for()}</span>

				<select
					bind:value={newUnit}
					class="border rounded px-3 py-2"
				>
					{#each userTeams.filter((u) => myTeamSet.has(u.name)) as unit (unit.id)}
						<option value={unit.id}>
							{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})
						</option>
					{/each}
					{#if canPersonal}
						<option value="">{m.page_book_personal()}</option>
					{/if}
					{#if isManager}
						{@const otherTeams = userTeams.filter((u) => !myTeamSet.has(u.name))}
						{#if otherTeams.length > 0}
							<option disabled>───</option>
							{#each otherTeams as unit (unit.id)}
								<option value={unit.id}>{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})</option>
							{/each}
						{/if}
					{/if}
				</select>
			</label>
		</div>

		<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
		<scout-button
			type="button"
			variant="primary"
			onclick={createBooking}
			disabled={!canCreate || creating ? true : undefined}
		>
			{creating ? '...' : m.page_book_btn_create()}
		</scout-button>
		{@render errorBox(createDateProblem || createError)}
		{#if createMissing.length > 0}
			<ul class="text-sm text-neutral-600 mt-2">
				{#each createMissing as missing (missing)}
					<li>{missing}</li>
				{/each}
			</ul>
		{/if}

	{:else if submitted}
		<div class="bg-green-50 border border-green-200 rounded p-4">
			<p class="font-medium text-green-800">{message}</p>
			<a href="/bookings/{bookingId}" class="underline text-green-700">{m.page_book_view_booking()}</a>
		</div>

	{:else}
		<!-- Cart management mode -->
		<div class="flex items-center justify-between gap-3 mb-4">
			<h1 class="text-heading-sm font-bold">{m.page_book_your_booking()}</h1>
			<scout-button type="link" href="/bookings/{bookingId}" variant="outlined">{m.page_book_view_booking()}</scout-button>
		</div>

		{#if message}
			<div class="bg-green-50 border border-green-200 rounded p-3 mb-4 text-green-800 text-sm">{message}</div>
		{/if}

		{#if packageOutcome}
			<div class="mb-4">
				<PackageApplyResult
					result={packageOutcome.result}
					packageName={packageOutcome.packageName}
					reopened={false}
					onDismiss={() => packageOutcome = null}
				/>
			</div>
		{/if}
		{#if reopenedFrom}
			<div class="bg-blue-50 border border-blue-200 rounded p-3 mb-4 text-blue-900 text-sm">
				{m.page_book_reopened_banner()}
			</div>
		{/if}

		{#if nowTick > 0 && countdown.deadline && (countdown.status === 'draft' || countdown.status === 'rejected')}
			{@const msLeft = new Date(countdown.deadline).getTime() - nowTick}
			{#if msLeft > 0}
				<div class="border rounded p-3 mb-4 text-sm {msLeft < 24 * 3600_000 ? 'bg-red-50 border-red-300 text-red-900' : 'bg-amber-50 border-amber-300 text-amber-900'}">
					<p class="font-medium mb-1">{formatCountdown(msLeft)}</p>
					<p>{countdown.status === 'draft' ? m.page_booking_archive_hint_draft() : m.page_booking_archive_hint_rejected()}</p>
				</div>
			{/if}
		{/if}

		{#if hasConflicts}
			<div class="bg-orange-50 border border-orange-200 rounded p-3 mb-4 text-orange-800 text-sm">
				<p class="font-medium mb-1">{m.page_book_date_conflict({ count: String(conflictingIds.size) })}</p>
				<p>{m.page_book_date_conflict_hint()}</p>
			</div>
		{/if}

		<!-- Dates, team, title -->
		<div class="grid grid-cols-2 sm:flex sm:flex-wrap gap-3 mb-3">
			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_start_date()}</span>
				<input type="date" bind:value={startDate} min={editLimits.min} max={editLimits.max} class="border rounded px-3 py-2" />
			</label>
			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_end_date()}</span>
				<input type="date" bind:value={endDate} min={startDate || editLimits.min} max={editLimits.max} class="border rounded px-3 py-2" />
			</label>
			<label class="flex flex-col gap-1 col-span-2">
				<span class="text-sm">{m.page_book_title()}</span>
				<input type="text" bind:value={title} placeholder={m.page_book_title_placeholder()} class="border rounded px-3 py-2" />
			</label>
			{#if canManageBooking}
				<label class="flex flex-col gap-1 col-span-2">
					<span class="text-sm">{m.page_book_booked_for()}</span>

					<select
						bind:value={selectedUnit}
						class="border rounded px-3 py-2"
					>
						{#each userTeams.filter((u) => myTeamSet.has(u.name) || (!isManager && u.id === currentTeamId)) as unit (unit.id)}
							<option value={unit.id}>
								{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})
							</option>
						{/each}
						{#if canPersonal}
							<option value="">{m.page_book_personal()}</option>
						{/if}
						{#if isManager}
							{@const otherTeams = userTeams.filter((u) => !myTeamSet.has(u.name))}
							{#if otherTeams.length > 0}
								<option disabled>───</option>
								{#each otherTeams as unit (unit.id)}
									<option value={unit.id}>{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})</option>
								{/each}
							{/if}
						{/if}
					</select>
				</label>
			{/if}
		</div>

		<div class="mb-6">
			<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
			<scout-button
				type="button"
				variant="outlined"
				onclick={clickSave}
				disabled={saving || dateProblem ? true : undefined}
			>
				{saving ? '...' : m.page_book_btn_save_changes()}
			</scout-button>
			{@render errorBox(dateProblem || saveError)}
		</div>

		<!-- Item list -->
		{#if cartItems.length > 0}
			<h2 class="font-medium mb-2">{m.page_booking_items_heading({ count: String(cartItems.length) })}</h2>
			<BookingItemsList items={cartItems} editable conflictingIds={conflictingIds} onRemove={removeFromCart} onAddOne={addOneToCart} onRemoveOne={removeOneFromCart} rowError={itemError} />
		{:else}
			<p class="text-sm text-neutral-500 mb-4">{m.page_book_items_empty()}</p>
		{/if}

		{#if bookingId}
			<BookingCommentThread bookingId={bookingId} />
		{/if}

		<!-- Primary actions -->
		<div class="flex flex-wrap gap-3 mt-6">
			<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
			<scout-button type="button" variant="outlined" onclick={openBrowse}>{m.page_book_btn_add_items()}</scout-button>
			<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
			<scout-button
				type="button"
				variant="outlined"
				onclick={() => showPackagePicker = true}
				disabled={!datesSaved || saving ? true : undefined}
			>{m.package_btn_fill()}</scout-button>
			<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
			<scout-button
				type="button"
				variant="primary"
				onclick={submitBooking}
				disabled={cartItems.length === 0 || !startDate || !endDate || !!dateProblem || hasConflicts || submitting ? true : undefined}
			>
				{submitting ? '...' : m.page_booking_btn_submit()}
			</scout-button>
		</div>
		{@render errorBox(actionError || (!startDate || !endDate ? missingFields(startDate, endDate, title).join(' ') : dateProblem))}
		{#if !datesSaved}
			<p class="text-xs text-neutral-500 mt-2">{m.package_unsaved_dates_hint()}</p>
		{/if}

		{#if showPackagePicker && bookingId}
			<PackagePicker
				{bookingId}
				onApplied={handlePackageApplied}
				onClose={() => showPackagePicker = false}
			/>
		{/if}

		<!-- Cancel - separated so it's not accidentally tapped -->
		{#if cancellable}
			<div class="mt-6 pt-4 border-t">
				<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
				<scout-button type="button" variant="danger" size="large" onclick={cancelBooking}>
					{m.page_book_btn_cancel()}
				</scout-button>
				{@render errorBox(cancelError)}
			</div>
		{/if}
	{/if}
</div>
