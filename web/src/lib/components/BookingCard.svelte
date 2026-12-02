<script lang="ts">
	import type { Booking } from '#lib/api/client.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { bookingStatusColors, bookingStatusLeftBorder } from '#lib/styles.ts';
	import { displayBookingStatus } from '#lib/bookings.ts';

	interface Props {
		booking: Booking;
		href: string;
		onCopy?: () => void;
	}

	let { booking, href, onCopy }: Props = $props();
	let displayStatus = $derived(displayBookingStatus(booking));
</script>

<div class="relative">
	<a {href} class="block border rounded px-4 py-3 hover:bg-neutral-50 {bookingStatusLeftBorder[displayStatus] ?? ''}">
		<div class="flex flex-wrap items-center justify-between gap-1 pr-8">
			<div class="flex flex-wrap items-center gap-x-2 gap-y-1 min-w-0">
				<span class="font-medium">{booking.start_date} — {booking.end_date}</span>
				{#if booking.team_name}
					<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">{booking.team_name}</span>
				{:else if booking.used_by_external}
					<span class="text-xs bg-neutral-50 text-neutral-600 px-1.5 py-0.5 rounded">{booking.used_by_external}</span>
				{:else}
					<span class="text-xs bg-neutral-50 text-neutral-600 px-1.5 py-0.5 rounded">{m.booking_card_personal()}</span>
					{#if booking.creator_name}
						<span class="text-xs text-neutral-400">{booking.creator_name}</span>
					{/if}
				{/if}
			</div>
			<span class="text-xs px-2 py-0.5 rounded {bookingStatusColors[displayStatus] ?? 'bg-neutral-100'}">
				{msg(`booking_status_${displayStatus}`) ?? displayStatus}
			</span>
		</div>
		{#if booking.title}
			<p class="text-sm text-neutral-500 mt-1 truncate">{booking.title}</p>
		{/if}
		{#if booking.is_participant || (booking.participant_count ?? 0) > 0}
			<div class="flex flex-wrap items-center gap-1.5 mt-1">
				{#if booking.is_participant}
					<span class="text-xs bg-green-50 text-green-700 px-1.5 py-0.5 rounded">{m.booking_card_participating()}</span>
				{/if}
				{#if (booking.participant_count ?? 0) > 0}
					<span class="text-xs text-neutral-500">{m.booking_card_participant_count({ count: String(booking.participant_count) })}</span>
				{/if}
			</div>
		{/if}
	</a>
	{#if onCopy}
		<button
			type="button"
			onclick={onCopy}
			title={m.copy_booking_btn()}
			aria-label={m.copy_booking_btn()}
			class="absolute top-2 right-2 text-neutral-400 hover:text-blue-700 p-1"
		>
			<span class="material-symbols-outlined text-lg">content_copy</span>
		</button>
	{/if}
</div>
