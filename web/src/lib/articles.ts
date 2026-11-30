export const ARTICLE_STATUS_ORDER = [
	'ok',
	'reported_usable',
	'incoming',
	'reported_unusable',
	'under_repair',
	'lost',
	'archived'
] as const;

/**
 * Priority for removing one unit from a cart group. Lower values are removed
 * first, so the best units stay in the booking for as long as possible.
 */
const REMOVAL_PRIORITY: Record<string, number> = {
	archived: 0,
	lost: 1,
	reported_unusable: 2,
	under_repair: 3,
	incoming: 4,
	reported_usable: 5,
	ok: 6
};

export function articleRemovalPriority(status: string): number {
	return REMOVAL_PRIORITY[status] ?? 0;
}
