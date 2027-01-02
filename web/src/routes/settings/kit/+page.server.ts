import { redirect } from '@sveltejs/kit';
import { canManagePackages } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ parent }) => {
	const { user } = await parent();
	if (!canManagePackages(user)) throw redirect(302, '/settings/profile');
	return {};
};
