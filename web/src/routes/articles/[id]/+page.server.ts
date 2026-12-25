import { createApiClient, type EquipmentPackage } from '#lib/api/client.ts';
import { redirect } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, parent, params }) => {
	const { user } = await parent();
	if (!user) throw redirect(302, '/');

	const api = createApiClient({ fetch });
	const [article, activeIssues, packages] = await Promise.all([
		api.getArticle(params.id),
		api.listIssues({ article_id: params.id, status: 'open,in_progress' }),
		// Optional: the page works without the list of packages the product is in.
		api.listPackages().catch((): EquipmentPackage[] => [])
	]);

	// For quantity tracked: fetch group siblings for overview (status summary, purchase info)
	let groupArticles: Awaited<ReturnType<typeof api.listArticles>> | null = null;
	if (!article.individually_tracked) {
		const all = await api.listArticles({
			search: article.commercial_name,
			location_id: article.location_id,
			status: 'ok,reported_usable,incoming,reported_unusable,under_repair,lost,archived'
		});
		// Filter to exact commercial_name match (search is ILIKE)
		groupArticles = all.filter(
			a => a.commercial_name === article.commercial_name && a.location_id === article.location_id
		);
	}

	return { article, groupArticles, activeIssues, packages };
};
