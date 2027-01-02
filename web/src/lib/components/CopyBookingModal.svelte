<script lang="ts">
	import { createApiClient, type Booking, type Team } from '#lib/api/client.ts';
	import { page } from '$app/state';
	import { hasRole, canBookPersonal, accessAtLeast, bookingAccess, type TeamMembership } from '#lib/user.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { bookingDateLimits, bookingDateProblem } from '#lib/bookingDates.ts';

	interface Props {
		source: Booking;
		onClose: () => void;
		onCopied: (newBookingId: string) => void;
	}

	let { source, onClose, onCopied }: Props = $props();

	const api = createApiClient();

	// svelte-ignore state_referenced_locally
	let title = $state(source.title);
	// svelte-ignore state_referenced_locally
	let selectedUnit = $state(source.used_by_team_id ?? '');
	let startDate = $state('');
	let endDate = $state('');
	let teams = $state<Team[]>([]);
	let saving = $state(false);
	let error = $state('');
	let copiedBookingId = $state<string | null>(null);
	// Items the copy had to leave out; when there are any the user is told
	// before moving on to the new booking.
	let itemsSkipped = $state(0);
	let itemsTotal = $state(0);
	let done = $state(false);

	function close() {
		if (done && copiedBookingId) onCopied(copiedBookingId);
		else onClose();
	}

	let isManager = $derived(hasRole(page.data.user, 'equipment_manager'));
	let limits = $derived(bookingDateLimits(isManager));
	let dateProblem = $derived(bookingDateProblem(startDate, endDate, isManager));
	let canPersonal = $derived(canBookPersonal(page.data.user));
	// A team the caller can only view in cannot be booked for; managers can book for any.
	let myTeamSet = $derived(
		new Set(
			(page.data.user?.teams ?? [])
				.filter((t: TeamMembership) => isManager || accessAtLeast(t.access_level, 'book'))
				.map((t: TeamMembership) => t.team_name)
		)
	);
	let myTeams = $derived(teams.filter((u) => myTeamSet.has(u.name)));
	let otherTeams = $derived(teams.filter((u) => !myTeamSet.has(u.name)));

	$effect(() => {
		api.listTeams().then((t) => teams = t);
	});

	async function submit() {
		if (!title.trim()) {
			error = m.error_title_is_required();
			return;
		}
		if (!startDate) {
			error = m.error_invalid_start_date();
			return;
		}
		if (!endDate) {
			error = m.error_invalid_end_date();
			return;
		}
		if (dateProblem) return;
		saving = true;
		error = '';
		try {
			// The copy is made for the chosen dates, so that it gets the articles
			// free then. updateBooking sets title and unit, and re-checks the
			// items should the dates have been changed after a failed attempt.
			if (!copiedBookingId) {
				const result = await api.copyBooking(source.id, { start_date: startDate, end_date: endDate });
				copiedBookingId = result.booking.id;
				itemsTotal = result.items_total;
				itemsSkipped = result.items_total - result.items_copied;
			}
			await api.updateBooking(copiedBookingId, {
				title,
				used_by_team_id: selectedUnit || '',
				start_date: startDate,
				end_date: endDate
			});
			done = true;
			if (itemsSkipped === 0) onCopied(copiedBookingId);
		} catch (e) {
			error = translateError(e);
		}
		saving = false;
	}
</script>

<div class="fixed inset-0 z-50 flex items-start justify-center pt-12 px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={close} aria-label={m.btn_close()}></button>
	<div class="relative bg-white rounded-2xl w-full max-w-md shadow-xl p-6 space-y-4">
		<h2 class="font-medium text-lg">{m.copy_booking_modal_heading()}</h2>

		{#if error}
			<div class="bg-red-50 border border-red-200 rounded p-3 text-red-800 text-sm">{error}</div>
		{/if}

		{#if done && itemsSkipped > 0}
			<div class="bg-amber-50 border border-amber-200 rounded p-3 text-amber-900 text-sm" role="status">
				{m.copy_booking_items_skipped({ count: String(itemsSkipped), total: String(itemsTotal) })}
			</div>
			<div class="flex justify-end pt-2">
				<button type="button" onclick={close} class="bg-green-700 text-white rounded px-4 py-2 text-sm">
					{m.copy_booking_btn_open()}
				</button>
			</div>
		{:else}
			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_title()}</span>
				<input type="text" bind:value={title} class="border rounded px-3 py-2" />
			</label>

			<label class="flex flex-col gap-1">
				<span class="text-sm">{m.page_book_booked_for()}</span>
				<select bind:value={selectedUnit} class="border rounded px-3 py-2 w-full">
					{#each myTeams as unit}
						<option value={unit.id}>{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})</option>
					{/each}
					{#if canPersonal}
						<option value="">{m.page_book_personal()}</option>
					{/if}
					{#if isManager && otherTeams.length > 0}
						<option disabled>───</option>
						{#each otherTeams as unit}
							<option value={unit.id}>{unit.name} ({msg(`team_access_${bookingAccess(page.data.user, unit)}`)})</option>
						{/each}
					{/if}
				</select>
			</label>

			<div class="grid grid-cols-2 gap-3">
				<label class="flex flex-col gap-1">
					<span class="text-sm">{m.page_book_start_date()}</span>
					<input type="date" bind:value={startDate} min={limits.min} max={limits.max} class="border rounded px-3 py-2" />
				</label>
				<label class="flex flex-col gap-1">
					<span class="text-sm">{m.page_book_end_date()}</span>
					<input type="date" bind:value={endDate} min={startDate || limits.min} max={limits.max} class="border rounded px-3 py-2" />
				</label>
			</div>

			{#if dateProblem}
				<p class="text-sm text-red-800" role="alert">{dateProblem}</p>
			{/if}

			<div class="flex justify-end gap-2 pt-2">
				<button
					type="button"
					onclick={onClose}
					class="border rounded px-4 py-2 text-sm"
				>{m.btn_cancel()}</button>

				<button
					type="button"
					onclick={submit}
					disabled={saving || !!dateProblem}
					class="bg-green-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
				>
					{m.copy_booking_modal_btn_confirm()}
				</button>
			</div>
		{/if}
	</div>
</div>
