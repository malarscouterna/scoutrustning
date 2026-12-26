import { createApiClient } from '#lib/api/client.ts';
import { isManager } from '#lib/user.ts';
import type { PageServerLoad } from './$types';

/** Today's date as YYYY-MM-DD, the format of booking dates. */
function todayInSweden(): string {
	return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Stockholm' }).format(new Date());
}

export const load: PageServerLoad = async ({ fetch, parent }) => {
	const api = createApiClient({ fetch });
	const { user } = await parent();

	if (!user) return { bookings: [], myIssues: [], managerIssues: [], pendingApprovals: [], notClosed: [] };

	const manager = isManager(user);
	const [bookings, issues, pendingApprovals] = await Promise.all([
		api.listBookings(),
		manager
			? api.listIssues({ status: 'open,in_progress', include_mine: true })
			: api.listIssues({ mine: true, status: 'open,in_progress' }),
		manager ? api.listPendingApprovals() : Promise.resolve([])
	]);

	const myIssues = manager ? issues.filter((issue) => issue.is_mine) : issues;
	const managerIssues = manager ? issues.filter((issue) => !issue.is_mine) : [];

	// Ended bookings with no recorded pickup, for managers to follow up.
	const notClosed = manager
		? bookings
				.filter((b) => (b.status === 'confirmed' || b.status === 'approved') && b.end_date < todayInSweden())
				.sort((a, b) => a.end_date.localeCompare(b.end_date))
		: [];

	return { bookings, myIssues, managerIssues, pendingApprovals, notClosed };
};
