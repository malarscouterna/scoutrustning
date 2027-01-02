import type { Booking } from '#lib/api/client.ts';
import { accessAtLeast, canBook, canBookPersonal, isManager, type User } from '#lib/user.ts';

/**
 * UI status for a booking. A picked_up booking whose items are not all
 * collected is shown as "picking_up" ("Utlämning pågår") rather than claiming
 * everything has been fetched. This is derived from item progress - no new
 * database status - so promoting it to a real status later is a one-line change.
 *
 * `itemsPickedUp` is passed explicitly by the detail page (which has the items
 * loaded); list cards use Booking.all_picked_up from the list endpoint.
 */
export function displayBookingStatus(booking: Pick<Booking, 'status' | 'all_picked_up'>, itemsPickedUp = booking.all_picked_up): string {
	if (booking.status === 'picked_up' && itemsPickedUp === false) return 'picking_up';
	return booking.status;
}

/**
 * Whether the current user may copy (duplicate) the given booking.
 *
 * Mirrors the API rule: copying requires book access plus ownership rights on the
 * source booking - a manager, a member of the source booking's primary team with book access, or
 * the personal-booking permission when the source has no team (personal or
 * external borrower). Shares (view or edit) do not grant copy rights, so the
 * action stays hidden for them instead of failing with a 403.
 */
export function canCopyBooking(
	user: User | null,
	booking: Pick<Booking, 'used_by_team_id'>
): boolean {
	if (!user || !canBook(user)) return false;
	if (isManager(user)) return true;
	if (booking.used_by_team_id) {
		return user.teams.some(
			(team) => team.team_id === booking.used_by_team_id && accessAtLeast(team.access_level, 'book')
		);
	}
	return canBookPersonal(user);
}
