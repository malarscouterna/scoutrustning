import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent }) => {
	// parent() is unavoidable first: it resolves the current user, which the
	// requests below need (dev persona cookie / OAuth identity upstream).
	const { user } = await parent();
	if (!user) return { groupSettings: null, notificationPrefs: null };

	const api = createApiClient({ fetch });
	const [notificationPrefs, groupSettings] = await Promise.all([
		api.getNotificationPrefs().then((r) => r.prefs).catch(() => null),
		isManager(user) ? api.getGroupSettings().catch(() => null) : Promise.resolve(null)
	]);

	return { groupSettings, notificationPrefs };
};
