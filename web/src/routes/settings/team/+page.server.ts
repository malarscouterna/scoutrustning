import { redirect } from '@sveltejs/kit';
import { roleTeams } from '#lib/settings.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ parent }) => {
	const { user } = await parent();
	if (roleTeams(user).length === 0) throw redirect(302, '/settings/profile');
};
