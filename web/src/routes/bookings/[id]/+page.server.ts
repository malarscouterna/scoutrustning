import { error } from '@sveltejs/kit';
import { ApiError, createApiClient } from '#lib/api/client.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, params, parent }) => {
	const api = createApiClient({ fetch });
	const { user } = await parent();
	try {
		const result = await api.getBooking(params.id);
		return { ...result, user };
	} catch (e) {
		// Turn API access failures into proper HTTP errors so the route's
		// +error.svelte can show a translated "no access" / "not found" page.
		if (e instanceof ApiError && (e.statusCode === 403 || e.statusCode === 404)) {
			throw error(e.statusCode, e.statusCode === 403 ? 'forbidden' : 'not_found');
		}
		throw e;
	}
};
