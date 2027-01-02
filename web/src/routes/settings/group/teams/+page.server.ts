import { redirect } from '@sveltejs/kit';
import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent, depends }) => {
	const { user } = await parent();
	if (!isManager(user)) throw redirect(302, '/settings/profile');

	depends('app:teams');
	const api = createApiClient({ fetch });
	const teams = await api.getTeamsOverview();

	return { teams };
};
