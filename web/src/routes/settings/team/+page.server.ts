import { redirect } from '@sveltejs/kit';
import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import { roleTeams } from '#lib/settings.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent }) => {
	const { user } = await parent();
	if (roleTeams(user).length === 0) throw redirect(302, '/settings/profile');

	// Only tells whether Google Chat spaces can be listed ahead of editing.
	const api = createApiClient({ fetch });
	const groupSettings = isManager(user) ? await api.getGroupSettings().catch(() => null) : null;

	return { groupSettings };
};
