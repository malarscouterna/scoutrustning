import { createApiClient, type EquipmentPackage } from '#lib/api/client.ts';
import { parseEquipmentFilters, serverStatuses } from '#lib/equipment.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, url }) => {
	const api = createApiClient({ fetch });
	const filters = parseEquipmentFilters(url.searchParams);

	// Availability in the browse view is always relative to "today" unless the
	// user is in booking mode, in which case the client overlays the cart dates.
	const today = new Intl.DateTimeFormat('sv-SE', {
		timeZone: 'Europe/Stockholm'
	}).format(new Date());

	const availabilityDate = filters.date ?? today;

	const [articles, locations, categories, packages] = await Promise.all([
		api.listArticles({
			search: filters.search || undefined,
			category_ids: filters.categoryIds,
			location_ids: filters.locationIds,
			status: serverStatuses(filters).join(','),
			date: availabilityDate,
			with_availability: true
		}),
		api.listLocations(),
		api.listCategories(),
		// The package filter is optional: without the list the page still works.
		api.listPackages().catch((): EquipmentPackage[] | null => null)
	]);

	return { articles, locations, categories, packages, filters, today, availabilityDate };
};
