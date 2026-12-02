<script lang="ts">
	import type { Booking, BookingItem } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		booking: Booking;
		items: BookingItem[];
		groupName: string;
		statusLabel: string;
		dateLocale: string;
	}

	let { booking, items, groupName, statusLabel, dateLocale }: Props = $props();

	interface LocationSection {
		key: string;
		label: string;
		items: BookingItem[];
	}

	let sections = $derived.by((): LocationSection[] => {
		const result: LocationSection[] = [];
		for (const item of items) {
			const key = item.location_name || '__unknown_location__';
			const existing = result.find((section) => section.key === key);
			if (existing) {
				existing.items.push(item);
			} else {
				result.push({
					key,
					label: item.location_name || m.page_issues_print_unknown_location(),
					items: [item]
				});
			}
		}
		return result;
	});

	let dateFormatter = $derived(
		new Intl.DateTimeFormat(dateLocale, {
			dateStyle: 'medium',
			timeZone: 'Europe/Stockholm'
		})
	);

	function formatDate(value: string): string {
		return value ? dateFormatter.format(new Date(value)) : '';
	}

	let bookingFor = $derived(booking.team_name || booking.used_by_external || '');
</script>

<div class="hidden print:block">
	<header class="mb-4 border-b border-neutral-300 pb-3">
		<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
			<div>
				{#if groupName}
					<p class="text-xs uppercase tracking-wide text-neutral-500">{groupName}</p>
				{/if}
				<h1 class="text-lg font-bold">{m.page_booking_print_title()}</h1>
				{#if booking.title}
					<p class="text-sm font-medium">{booking.title}</p>
				{/if}
			</div>
			<p class="text-xs text-neutral-600">
				{m.page_booking_print_count({ count: items.length })}
			</p>
		</div>
		<p class="mt-1 text-xs text-neutral-600">
			{m.page_booking_print_dates({
				start: formatDate(booking.start_date),
				end: formatDate(booking.end_date)
			})}
			· {m.page_booking_print_status({ status: statusLabel })}
			{#if bookingFor}
				· {m.page_booking_for_label()} {bookingFor}
			{/if}
		</p>
	</header>

	{#if items.length === 0}
		<p class="text-sm text-neutral-500">{m.page_booking_print_empty()}</p>
	{:else}
		<div class="space-y-4">
			{#each sections as section (section.key)}
				<section class="break-inside-avoid">
					<h2
						class="mb-1 flex items-baseline justify-between gap-3 border-b border-neutral-200 pb-1 text-sm font-semibold break-after-avoid"
					>
						<span>{section.label}</span>
						<span class="text-xs font-normal text-neutral-500">{section.items.length}</span>
					</h2>
					<table class="w-full border-collapse text-left text-xs">
						<thead>
							<tr class="border-b border-neutral-300">
								<th class="w-6 py-1 pr-2 font-medium">
									<span class="sr-only">{m.page_booking_print_picked_up()}</span>
								</th>
								<th class="py-1 pr-2 font-medium">{m.page_booking_print_article()}</th>
								<th class="py-1 pr-2 font-medium">{m.page_browse_print_equipment()}</th>
								<th class="py-1 pr-2 font-medium">{m.page_browse_print_location()}</th>
								<th class="py-1 pr-2 font-medium">{m.page_browse_print_category()}</th>
							</tr>
						</thead>
						<tbody>
							{#each section.items as item (item.id)}
								<tr class="break-inside-avoid border-b border-neutral-200">
									<td class="py-1.5 pr-2 align-top">
										<span
											class="inline-block h-4 w-4 border border-neutral-500"
											aria-hidden="true"
										></span>
									</td>
									<td class="py-1.5 pr-2 align-top font-medium">
										{item.common_name || item.commercial_name}
									</td>
									<td class="py-1.5 pr-2 align-top">
										{#if item.common_name && item.common_name !== item.commercial_name}
											{item.commercial_name}
										{/if}
									</td>
									<td class="py-1.5 pr-2 align-top">{item.place}</td>
									<td class="py-1.5 pr-2 align-top">{item.category_name}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</section>
			{/each}
		</div>
	{/if}
</div>
