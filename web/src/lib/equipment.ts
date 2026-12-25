import type { Article, EquipmentPackage } from '#lib/api/client.ts';
import { ARTICLE_STATUS_ORDER, productName } from '#lib/articles.ts';
import { accessAtLeast } from '#lib/user.ts';

// Archived is intentionally not a status chip: it is controlled by the
// manager-only "show archived" toggle so the default inventory view stays
// focused on equipment that still exists in the group.
export const EQUIPMENT_STATUSES = [
	'ok',
	'reported_usable',
	'incoming',
	'reported_unusable',
	'under_repair',
	'lost'
] as const;
export const DEFAULT_EQUIPMENT_STATUSES: EquipmentStatus[] = [...EQUIPMENT_STATUSES];

export const EQUIPMENT_GROUPINGS = ['category', 'location', 'none'] as const;
export const EQUIPMENT_SORTS = ['name', 'approval', 'category', 'location'] as const;
export const EQUIPMENT_VIEWS = ['list', 'grid', 'manage'] as const;
export const EQUIPMENT_APPROVAL_FILTERS = ['all', 'preapproved', 'requires'] as const;

export type EquipmentStatus = (typeof EQUIPMENT_STATUSES)[number];
export type EquipmentGrouping = (typeof EQUIPMENT_GROUPINGS)[number];
export type EquipmentSort = (typeof EQUIPMENT_SORTS)[number];
export type EquipmentView = (typeof EQUIPMENT_VIEWS)[number];
export type EquipmentApprovalFilter = (typeof EQUIPMENT_APPROVAL_FILTERS)[number];

export interface EquipmentFilterState {
	search: string;
	statuses: EquipmentStatus[];
	categoryIds: string[];
	locationIds: string[];
	/** Equipment package ids; an article matches when it is in any of them. */
	packageIds: string[];
	showArchived: boolean;
	/** null means "use the mode default": pre-approved while booking, all otherwise. */
	approval: EquipmentApprovalFilter | null;
	available: boolean;
	/** Requested availability date (YYYY-MM-DD); null means today. */
	date: string | null;
}

export interface EquipmentGroup {
	key: string;
	commercialName: string;
	categoryId: string;
	categoryName: string;
	locationId: string;
	locationName: string;
	count: number;
	nonArchivedCount: number;
	articles: Article[];
	individuallyTracked: boolean;
	representativeId: string;
	approvalLevel: string;
	availableCount: number;
}

export interface EquipmentSection {
	key: string;
	label: string;
	groups: EquipmentGroup[];
}

function csvValues(params: URLSearchParams, key: string): string[] {
	return params
		.getAll(key)
		.flatMap((value) => value.split(','))
		.map((value) => value.trim())
		.filter(Boolean);
}

function isOneOf<T extends string>(values: readonly T[], value: string): value is T {
	return (values as readonly string[]).includes(value);
}

function isUUID(value: string): boolean {
	return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
}

function parseISODate(value: string | null): string | null {
	if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
	const parsed = new Date(`${value}T00:00:00Z`);
	if (Number.isNaN(parsed.getTime()) || parsed.toISOString().slice(0, 10) !== value) {
		return null;
	}
	return value;
}

export function parseEquipmentFilters(params: URLSearchParams): EquipmentFilterState {
	const statusValues = csvValues(params, 'status');
	let statuses: EquipmentStatus[];
	if (params.has('status')) {
		const selected = statusValues.filter((value): value is EquipmentStatus =>
			isOneOf(EQUIPMENT_STATUSES, value)
		);
		statuses = selected.length > 0 ? selected : [...DEFAULT_EQUIPMENT_STATUSES];
	} else {
		statuses = [...DEFAULT_EQUIPMENT_STATUSES];
	}

	const approvalValue = params.get('approval');
	const approval = isOneOf(EQUIPMENT_APPROVAL_FILTERS, approvalValue ?? '')
		? (approvalValue as EquipmentApprovalFilter)
		: null;

	return {
		search: (params.get('search') ?? '').trim(),
		statuses,
		categoryIds: csvValues(params, 'category').filter(isUUID),
		locationIds: csvValues(params, 'location').filter(isUUID),
		packageIds: csvValues(params, 'package').filter(isUUID),
		// Support old bookmarks that encoded archived in the status list.
		showArchived: params.get('archived') === 'true' || statusValues.includes('archived'),
		approval,
		available: params.get('available') === 'true',
		date: parseISODate(params.get('date'))
	};
}

export function parseEquipmentGrouping(value: string | null): EquipmentGrouping {
	return isOneOf(EQUIPMENT_GROUPINGS, value ?? '') ? (value as EquipmentGrouping) : 'category';
}

export function parseEquipmentSort(value: string | null): EquipmentSort {
	return isOneOf(EQUIPMENT_SORTS, value ?? '') ? (value as EquipmentSort) : 'name';
}

/**
 * Sorting by the same dimension used for grouping is redundant. Hide that
 * option and offer the other dimension instead.
 */
export function sortOptionsForGrouping(grouping: EquipmentGrouping): EquipmentSort[] {
	if (grouping === 'category') return ['name', 'approval', 'location'];
	if (grouping === 'location') return ['name', 'approval', 'category'];
	return ['name', 'approval', 'category', 'location'];
}

export function resolveSortForGrouping(
	sort: EquipmentSort,
	grouping: EquipmentGrouping
): EquipmentSort {
	return sortOptionsForGrouping(grouping).includes(sort) ? sort : 'name';
}

export function parseEquipmentView(value: string | null): EquipmentView {
	return isOneOf(EQUIPMENT_VIEWS, value ?? '') ? (value as EquipmentView) : 'list';
}

/** Relative booking code plus the archived status, ready for the API. */
export function serverStatuses(filters: EquipmentFilterState): string[] {
	return filters.showArchived ? [...filters.statuses, 'archived'] : [...filters.statuses];
}

/** The access level that governs approval for what the user is about to book. */
export function effectiveAccess(
	cartTeamAccess: string | null | undefined,
	maxAccess: string | undefined
): string {
	return cartTeamAccess ?? maxAccess ?? 'view';
}

/** Pre-approved mirrors the booking approval matrix from the API. */
export function isPreApproved(level: string, access: string): boolean {
	// Personal bookings always need approval, regardless of article level.
	if (access === 'personal') return false;
	if (level === 'high') return false;
	if (level === 'low') return accessAtLeast(access, 'trusted');
	return true;
}

export function groupApprovalLevel(articles: Article[]): string {
	let level = 'none';
	for (const article of articles) {
		if (article.approval_level === 'high') return 'high';
		if (article.approval_level === 'low') level = 'low';
	}
	return level;
}

/**
 * A group can be added to the cart as any of its units, so treat the strictest
 * unit as the group's approval level. This avoids hiding a low/high-approval
 * unit behind an otherwise pre-approved group.
 */
export function approvalRank(level: string, access: string): number {
	if (isPreApproved(level, access)) return 0;
	return level === 'high' ? 2 : 1;
}

export function resolvedApprovalFilter(
	approval: EquipmentApprovalFilter | null,
	cartActive: boolean,
	personal = false
): EquipmentApprovalFilter {
	if (approval) return approval;
	// Personal bookings cannot be pre-approved, so do not hide their items.
	if (personal) return 'all';
	return cartActive ? 'preapproved' : 'all';
}

export function approvalMatches(
	level: string,
	filter: EquipmentApprovalFilter,
	access: string
): boolean {
	if (filter === 'all') return true;
	if (filter === 'preapproved') return isPreApproved(level, access);
	return !isPreApproved(level, access);
}

export function articleBookableOn(article: Article, dateIso: string): boolean {
	if (article.status === 'ok' || article.status === 'reported_usable') return true;

	const expected = article.expected_available_date?.slice(0, 10);
	if (!expected) return false;
	if (article.status !== 'incoming' && article.status !== 'under_repair') return false;
	return expected <= dateIso.slice(0, 10);
}

export function articleAvailableOn(article: Article, dateIso: string): boolean {
	// Prefer the server-computed availability (full reserving-status set,
	// including draft/submitted bookings). Fall back for callers or responses
	// without the field.
	if (typeof article.is_available_on === 'boolean') return article.is_available_on;
	return articleBookableOn(article, dateIso) && !article.current_booking_id;
}

/** The selected packages that exist in the visible list; unknown ids are ignored. */
export function selectedPackages(
	packageIds: string[],
	packages: EquipmentPackage[]
): EquipmentPackage[] {
	return packageIds
		.map((id) => packages.find((pkg) => pkg.id === id))
		.filter((pkg): pkg is EquipmentPackage => pkg !== undefined);
}

/**
 * Keeps the articles that belong to any of the given packages. A package line
 * names a product type and a location, so an article matches by product name
 * and location id. Every matching article is kept, not just the suggested
 * quantity. An empty selection means no package filter.
 */
export function filterArticlesByPackages(
	articles: Article[],
	selected: EquipmentPackage[]
): Article[] {
	if (selected.length === 0) return articles;
	const wanted = new Set<string>();
	for (const pkg of selected) {
		for (const line of pkg.items) wanted.add(`${line.commercial_name}||${line.location_id}`);
	}
	return articles.filter((article) =>
		wanted.has(`${productName(article)}||${article.location_id}`)
	);
}

export function buildGroups(articles: Article[], today: string): EquipmentGroup[] {
	const map = new Map<string, EquipmentGroup>();
	for (const article of articles) {
		// Same product name rule as availability and booking items.
		const name = productName(article);
		const key = `${name}||${article.location_name}`;
		const existing = map.get(key);
		if (existing) {
			existing.count++;
			if (article.status !== 'archived') existing.nonArchivedCount++;
			if (articleAvailableOn(article, today)) existing.availableCount++;
			existing.articles.push(article);
			continue;
		}
		map.set(key, {
			key,
			commercialName: name,
			categoryId: article.category_id,
			categoryName: article.category_name,
			locationId: article.location_id,
			locationName: article.location_name,
			count: 1,
			nonArchivedCount: article.status !== 'archived' ? 1 : 0,
			articles: [article],
			individuallyTracked: article.individually_tracked,
			representativeId: article.id,
			approvalLevel: article.approval_level,
			availableCount: articleAvailableOn(article, today) ? 1 : 0
		});
	}

	const groups = [...map.values()];
	for (const group of groups) {
		// Archived units should not make an otherwise bookable group look like
		// it requires approval, and the representative should be a live unit.
		const live = group.articles.filter((article) => article.status !== 'archived');
		group.approvalLevel = groupApprovalLevel(live.length > 0 ? live : group.articles);
		if (live.length > 0 && group.articles[0]?.status === 'archived') {
			const representative = live[0];
			group.articles = [representative, ...group.articles.filter((article) => article !== representative)];
			group.representativeId = representative.id;
		}
	}
	return groups;
}

function compareByName(a: { commercialName: string }, b: { commercialName: string }): number {
	return a.commercialName.localeCompare(b.commercialName, 'sv');
}

export function sortGroups(
	groups: EquipmentGroup[],
	sort: EquipmentSort,
	access: string
): EquipmentGroup[] {
	const copy = [...groups];
	copy.sort((a, b) => {
		if (sort === 'approval') {
			const rank = approvalRank(a.approvalLevel, access) - approvalRank(b.approvalLevel, access);
			if (rank !== 0) return rank;
			return compareByName(a, b);
		}
		if (sort === 'category') {
			const category = a.categoryName.localeCompare(b.categoryName, 'sv');
			if (category !== 0) return category;
			return compareByName(a, b);
		}
		if (sort === 'location') {
			const location = a.locationName.localeCompare(b.locationName, 'sv');
			if (location !== 0) return location;
			return compareByName(a, b);
		}
		return compareByName(a, b);
	});
	return copy;
}

export function sectionGroups(
	groups: EquipmentGroup[],
	grouping: EquipmentGrouping
): EquipmentSection[] {
	if (grouping === 'none') {
		return [{ key: 'all', label: '', groups }];
	}

	const useLocation = grouping === 'location';
	const map = new Map<string, EquipmentSection>();
	for (const group of groups) {
		const key = useLocation ? group.locationId : group.categoryId;
		const label = useLocation ? group.locationName : group.categoryName;
		let section = map.get(key);
		if (!section) {
			section = { key, label, groups: [] };
			map.set(key, section);
		}
		section.groups.push(group);
	}

	return [...map.values()].sort((a, b) => a.label.localeCompare(b.label, 'sv'));
}

export function sortArticlesForDisplay(articles: Article[]): Article[] {
	return [...articles].sort((a, b) => {
		const ai = ARTICLE_STATUS_ORDER.indexOf(a.status as (typeof ARTICLE_STATUS_ORDER)[number]);
		const bi = ARTICLE_STATUS_ORDER.indexOf(b.status as (typeof ARTICLE_STATUS_ORDER)[number]);
		if (ai !== bi) return ai - bi;
		// Within the same status: available before booked.
		const aBooked = a.current_booking_id ? 1 : 0;
		const bBooked = b.current_booking_id ? 1 : 0;
		return aBooked - bBooked;
	});
}
