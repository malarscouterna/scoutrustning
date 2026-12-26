import { productName } from '#lib/articles.ts';
import type { BookingItem } from '#lib/api/client.ts';

/** Identity of a product group: the product type at one location (ids, since names can repeat). */
export function groupKey(g: { commercial_name: string; location_id: string }): string {
	return `${g.commercial_name}|${g.location_id}`;
}

/** What a booking holds per product group (see groupKey). Items not picked up don't count. */
export function inBookingCounts(items: BookingItem[]): Map<string, number> {
	const counts = new Map<string, number>();
	for (const item of items) {
		if (item.pickup_status === 'not_picked_up') continue;
		const key = groupKey({ commercial_name: productName(item), location_id: item.location_id });
		counts.set(key, (counts.get(key) ?? 0) + 1);
	}
	return counts;
}
