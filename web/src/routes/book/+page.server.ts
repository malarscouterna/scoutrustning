import { redirect } from '@sveltejs/kit';
import { createApiClient } from '#lib/api/client.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ fetch, url }) => {
	const api = createApiClient({ fetch });
	const bookingId = url.searchParams.get('id');

	const teams = await api.listTeams();

	if (bookingId) {
		const { booking, items, archive_deadline, caller_access, can_manage_shares } =
			await api.getBooking(bookingId);

		// Viewers (and callers with no relationship to the booking) get the
		// read-only detail page - the cart editor is for people who can edit.
		if (caller_access === 'view' || caller_access === '') {
			redirect(303, `/bookings/${bookingId}`);
		}

		return {
			teams,
			existing: { booking, items, archive_deadline, caller_access, can_manage_shares }
		};
	}

	return { teams, existing: null };
};
