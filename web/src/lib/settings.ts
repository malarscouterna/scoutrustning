// Helpers shared by the pages under /settings.
import { msg } from '#lib/msg.ts';
import * as m from '#lib/paraglide/messages.js';
import { accessAtLeast, type TeamMembership, type User } from '#lib/user.ts';

/** A team's access levels, lowest first. */
export const accessLevels = ['view', 'book', 'trusted', 'manager'] as const;

/**
 * Asks before a team's level is changed so that the user's own access drops,
 * which they may not be able to undo. Returns true without asking otherwise.
 */
export function confirmOwnAccess(
	user: User | null,
	team: { id: string; name: string },
	level: string
): boolean {
	const own = user?.teams.find((t) => t.team_id === team.id);
	if (!user || !own || own.member_only || accessAtLeast(level, user.max_access)) return true;
	const kept = user.teams.some((t) => t !== own && accessAtLeast(t.access_level, user.max_access));
	return kept || confirm(m.team_own_access_confirm({ teamName: team.name, level: msg(`team_access_${level}`) ?? level }));
}

/** Teams the user has a role in; a scout's membership gives no team settings. */
export function roleTeams(user: User | null): TeamMembership[] {
	return (user?.teams ?? []).filter((t) => !t.member_only);
}

export function flash(setter: (v: string) => void, msg: string) {
	setter(msg);
	setTimeout(() => setter(''), 4000);
}

export type EventRow = { key: string; label: () => string; locked?: boolean };

// Broadcast (team/role) events for the group defaults table — personal events excluded.
export const allBookingEvents: EventRow[] = [
	{ key: 'booking_confirmed', label: m.notif_booking_confirmed },
	{ key: 'booking_rejected', label: m.notif_booking_rejected },
	{ key: 'booking_cancelled', label: m.notif_booking_cancelled },
	{ key: 'booking_reminder', label: m.notif_booking_reminder },
	{ key: 'booking_overdue', label: m.notif_booking_overdue },
	{ key: 'booking_archive_warning', label: m.notif_booking_archive_warning },
	{ key: 'booking_item_blocked', label: m.notif_booking_item_blocked },
	{ key: 'booking_needs_approval', label: m.notif_booking_needs_approval },
	{ key: 'booking_submitted_no_approval', label: m.notif_booking_submitted_no_approval },
	{ key: 'booking_items_changed', label: m.notif_booking_items_changed },
	{ key: 'booking_commented', label: m.notif_booking_commented },
	{ key: 'booking_any_created', label: m.notif_booking_any_created },
];
export const allIssueEvents: EventRow[] = [
	{ key: 'issue_created', label: m.notif_issue_created },
	{ key: 'issue_resolved', label: m.notif_issue_resolved },
	{ key: 'issue_commented', label: m.notif_issue_commented },
];

// Personal events: user is the named subject — simple on/off toggle.
export const personalEvents: EventRow[] = [
	{ key: 'booking_rejected', label: m.notif_booking_rejected },
	{ key: 'issue_assigned_to_me', label: m.notif_issue_assigned_to_me, locked: true },
];

// Team/role events: user notified as a team or role member — three-column radio.
// Manager-only rows are hidden for non-managers.
export const teamEvents: EventRow[] = [
	{ key: 'booking_confirmed', label: m.notif_booking_confirmed },
	{ key: 'booking_cancelled', label: m.notif_booking_cancelled },
	{ key: 'booking_reminder', label: m.notif_booking_reminder },
	{ key: 'booking_overdue', label: m.notif_booking_overdue },
	{ key: 'booking_archive_warning', label: m.notif_booking_archive_warning },
	{ key: 'booking_item_blocked', label: m.notif_booking_item_blocked },
	{ key: 'booking_needs_approval', label: m.notif_booking_needs_approval },
	{ key: 'booking_submitted_no_approval', label: m.notif_booking_submitted_no_approval },
	{ key: 'booking_items_changed', label: m.notif_booking_items_changed },
	{ key: 'booking_commented', label: m.notif_booking_commented },
	{ key: 'booking_any_created', label: m.notif_booking_any_created },
	{ key: 'issue_created', label: m.notif_issue_created },
	{ key: 'issue_resolved', label: m.notif_issue_resolved },
	{ key: 'issue_commented', label: m.notif_issue_commented },
];
export const managerOnlyKeys = new Set(['booking_needs_approval', 'booking_submitted_no_approval', 'booking_any_created', 'issue_created', 'issue_resolved', 'issue_commented']);

// Team broadcast-channel events: shown on the team page for broadcast toggles.
// Visibility is per access_level: all teams see booking events; manager teams also see manager events.
export function teamTabEvents(accessLevel: string): EventRow[] {
	const base: EventRow[] = [
		{ key: 'booking_confirmed', label: m.notif_booking_confirmed },
		{ key: 'booking_rejected', label: m.notif_booking_rejected },
		{ key: 'booking_cancelled', label: m.notif_booking_cancelled },
		{ key: 'booking_reminder', label: m.notif_booking_reminder },
		{ key: 'booking_overdue', label: m.notif_booking_overdue },
		{ key: 'booking_archive_warning', label: m.notif_booking_archive_warning },
		{ key: 'booking_item_blocked', label: m.notif_booking_item_blocked },
		{ key: 'booking_items_changed', label: m.notif_booking_items_changed },
		{ key: 'booking_commented', label: m.notif_booking_commented },
	];
	if (accessLevel === 'manager') {
		base.push(
			{ key: 'booking_needs_approval', label: m.notif_booking_needs_approval },
			{ key: 'booking_submitted_no_approval', label: m.notif_booking_submitted_no_approval },
			{ key: 'booking_any_created', label: m.notif_booking_any_created },
			{ key: 'issue_created', label: m.notif_issue_created },
			{ key: 'issue_resolved', label: m.notif_issue_resolved },
			{ key: 'issue_commented', label: m.notif_issue_commented },
		);
	}
	return base;
}
