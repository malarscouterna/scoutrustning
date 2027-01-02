import { redirect } from '@sveltejs/kit';
import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { LayoutServerLoad } from './$types';

// Each page below guards itself too: a page load can run without this one.
export const load: LayoutServerLoad = async ({ fetch, parent, depends }) => {
	const { user } = await parent();
	if (!isManager(user)) throw redirect(302, '/settings/profile');

	depends('app:broken-links');
	const api = createApiClient({ fetch });
	const brokenLinks = await api.listBrokenArticleLinks().catch(() => []);

	return { brokenLinks };
};
