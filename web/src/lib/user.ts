export interface TeamMembership {
	team_id: string;
	team_name: string;
	team_type: 'troop' | 'role';
	access_level: 'view' | 'book' | 'trusted' | 'manager';
	/** Member of the team without a role (a scout). */
	member_only?: boolean;
	/** Members without a role may book for the team. */
	members_can_book?: boolean;
}

export interface RegisteredGroup {
	id: string;
	scoutnet_id?: string;
	type: string;
	name: string;
	is_primary: boolean;
}

export interface User {
	member_id: string;
	group_id: string;
	group_name: string;
	group_type: string;
	group_logo_url: string;
	group_logo_square_url: string;
	name: string;
	email: string;
	picture: string | null;
	notification_email: string | null;
	language: string;
	teams: TeamMembership[];
	max_access: 'view' | 'book' | 'trusted' | 'manager';
	groups: RegisteredGroup[];
	permissions?: {
		image_upload: string;
		booking: string;
		article_edit: string;
		issue_resolve: string;
		manager_notes: string;
		personal_booking: string;
		package_manage: string;
	};
}

const accessOrder: Record<string, number> = {
	view: 0,
	book: 1,
	trusted: 2,
	manager: 3
};

export function accessAtLeast(level: string | undefined, required: string): boolean {
	return (accessOrder[level ?? 'view'] ?? 0) >= (accessOrder[required] ?? 0);
}

export function isManager(user: User | null): boolean {
	return user?.max_access === 'manager';
}

/**
 * The level that decides approval when the user books for a team: the team's
 * own, except for a scout, whose membership is capped below it.
 */
export function bookingAccess(user: User | null, team: { id: string; access_level: string }): string {
	const membership = user?.teams.find((t) => t.team_id === team.id);
	return membership?.member_only && !isManager(user) ? membership.access_level : team.access_level;
}

export function canBook(user: User | null): boolean {
	const required = user?.permissions?.booking ?? 'book';
	return accessAtLeast(user?.max_access, required);
}

export function canEditArticles(user: User | null): boolean {
	const required = user?.permissions?.article_edit ?? 'manager';
	return accessAtLeast(user?.max_access, required);
}

export function canResolveIssues(user: User | null): boolean {
	const required = user?.permissions?.issue_resolve ?? 'manager';
	return accessAtLeast(user?.max_access, required);
}

export function canSeeManagerNotes(user: User | null): boolean {
	const required = user?.permissions?.manager_notes ?? 'manager';
	return accessAtLeast(user?.max_access, required);
}

export function canBookPersonal(user: User | null): boolean {
	const required = user?.permissions?.personal_booking ?? 'book';
	return accessAtLeast(user?.max_access, required);
}

export function canManagePackages(user: User | null): boolean {
	const required = user?.permissions?.package_manage ?? 'trusted';
	return accessAtLeast(user?.max_access, required);
}

// Backward compatibility shim — maps old role names to access checks.
// TODO: Remove once all call sites are migrated to isManager/canBook.
export function hasRole(user: User | null, role: string): boolean {
	switch (role) {
		case 'equipment_manager':
			return isManager(user);
		case 'project_leader':
			return accessAtLeast(user?.max_access, 'trusted');
		case 'leader':
			return accessAtLeast(user?.max_access, 'book');
		default:
			return false;
	}
}
