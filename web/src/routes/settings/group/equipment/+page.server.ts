import { redirect } from '@sveltejs/kit';
import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent }) => {
	const { user } = await parent();
	if (!isManager(user)) throw redirect(302, '/settings/profile');

	const api = createApiClient({ fetch });
	// A failure of one of these must not reject the whole page.
	const [locations, categories] = await Promise.all([
		api.listLocations().catch(() => []),
		api.listCategories().catch(() => [])
	]);

	return { locations, categories };
};
