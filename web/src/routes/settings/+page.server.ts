import { createApiClient, type BrokenArticleLink } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent }) => {
	// parent() is unavoidable first: it resolves the current user, which the
	// requests below need (dev persona cookie / OAuth identity upstream).
	const { user } = await parent();
	if (!user) return { locations: [], categories: [], groupSettings: null, notificationPrefs: null };

	const api = createApiClient({ fetch });
	const mgr = isManager(user);

	// One parallel stage for every request. locations/categories tolerate a
	// failure so a single endpoint cannot reject the whole page; the manager-only
	// calls already resolve to safe defaults for non-managers.
	const [locations, categories, teams, notificationPrefs, groupSettings, brokenLinks] =
		await Promise.all([
			api.listLocations().catch(() => []),
			api.listCategories().catch(() => []),
			mgr ? api.listTeams() : Promise.resolve([]),
			api.getNotificationPrefs().then((r) => r.prefs).catch(() => null),
			mgr ? api.getGroupSettings().catch(() => null) : Promise.resolve(null),
			mgr ? api.listBrokenArticleLinks().catch(() => []) : Promise.resolve<BrokenArticleLink[]>([])
		]);

	return { locations, categories, teams, groupSettings, brokenLinks, notificationPrefs };
};
