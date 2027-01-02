const API_BASE = '/api/v1';

export interface ArticleLink {
	id: string;
	label: string;
	url: string;
	visibility: 'public' | 'trusted';
}

/** Editor view of a link, including checker state (article edit permission only). */export interface ArticleLinkEdit extends ArticleLink {
	last_status: 'unchecked' | 'ok' | 'broken';
	last_http_status: number | null;
	last_error: string;
	failure_kind: string;
	last_checked_at: string | null;
	acknowledged: boolean;
}

export interface BrokenArticleLink {
	id: string;
	label: string;
	url: string;
	visibility: 'public' | 'trusted';
	/** Article the link belongs to, or null when the article no longer exists. */
	article_id: string | null;
	article_name: string;
	last_http_status: number | null;
	last_error: string;
	failure_kind: string;
	last_checked_at: string | null;
	acknowledged: boolean;
}

export interface Article {
	id: string;
	commercial_name: string;
	common_name: string;
	category_id: string;
	category_name: string;
	location_id: string;
	location_name: string;
	status: string;
	individually_tracked: boolean;
	approval_level: string;
	description: string;
	instructions: string;
	links: ArticleLink[];
	place: string;
	purchase_date: string | null;
	purchase_price: string | null;
	expected_available_date: string | null;
	import_batch_id: string | null;
	manager_notes: string;
	image_path: string | null;
	image_ids: string[];
	current_booking_id: string | null;
	current_booking_status: string | null;
	current_booking_end_date: string | null;
	current_booking_team_name: string | null;
	/** Server-computed availability for the requested `date` (with_availability only). */
	is_available_on?: boolean;
}

export interface Location {
	id: string;
	name: string;
	sort_order: number;
}

export interface Category {
	id: string;
	name: string;
	parent_id: string | null;
	sort_order: number;
}

export interface Team {
	id: string;
	name: string;
	type: string;
	access_level: string;
	members_can_book: boolean;
	claim_mappings: { claim_scope: string; claim_id: string }[];
}

export interface PerEventPrefs {
	gruppkanal?: boolean;
	personal_email_policy?: 'always' | 'if_no_broadcast' | 'never';
}

export interface TeamNotifSettings {
	notification_email: string;
	notification_prefs: Record<string, PerEventPrefs>;
	gchat_space_id: string;
	/** null = inherit group default; [] = explicit opt-out; [...] = explicit selection */
	gruppkanal_channels: string[] | null;
	/** Group-level default, returned alongside the team's own settings for display purposes. */
	default_gruppkanal_channels: string[];
}

export interface Booking {
	id: string;
	created_by: string;
	used_by_team_id: string | null;
	used_by_external: string | null;
	used_by_external_contact: string | null;
	team_name: string | null;
	creator_name: string | null;
	creator_picture: string | null;
	status: string;
	start_date: string;
	end_date: string;
	title: string;
	created_at: string;
	/** List endpoints only: true when every item has a pickup_status. */
	all_picked_up?: boolean;
}

/** Permission granted by a booking share: change/act, or read and comment only. */
export type SharePermission = 'edit' | 'view';

/** One share of a booking: either a user or a team, never both. Ownership never changes. */
export interface BookingShare {
	id: string;
	user_id: string | null;
	team_id: string | null;
	name: string;
	picture: string | null;
	email: string | null;
	team_name: string | null;
	team_type: 'troop' | 'role' | null;
	team_notification_email: string | null;
	permission: SharePermission;
}

export interface MergeCandidate {
	id: string;
	title: string;
	status: string;
	start_date: string;
	end_date: string;
	item_count: number;
	creator_name: string | null;
	team_name: string | null;
	used_by_external: string | null;
}

/** The caller's relationship to a booking, as returned by GET /bookings/{id}. */
export type BookingCallerAccess = 'owner' | 'manager' | 'edit' | 'view' | '';

export type CloseOutcome = 'never_picked_up' | 'returned_unrecorded';

export interface BookingDetail {
	booking: Booking;
	items: BookingItem[];
	auto_approves: boolean;
	archive_deadline: string | null;
	blocked_items: BlockedItem[];
	shares: BookingShare[];
	caller_access: BookingCallerAccess;
	can_manage_shares: boolean;
	/** True when nothing is recorded as collected and the booking can be closed afterwards. */
	can_close: boolean;
}

export interface BookingItem {
	id: string;
	booking_id: string;
	article_id: string;
	commercial_name: string;
	common_name: string;
	location_id: string;
	location_name: string;
	category_name: string;
	place: string;
	article_description: string;
	article_instructions: string;
	links: ArticleLink[];
	article_status: string;
	article_expected_available_date: string | null;
	approval_level: string;
	individually_tracked: boolean;
	image_ids: string[];
	pickup_status: string | null;
	return_status: string | null;
}

/** docs/implementation/delayed-return-swap.md: this booking's own item, blocked by another
 * booking still holding the exact same article, unresolved. */
export interface BlockedItem {
	booking_item_id: string;
	commercial_name: string;
	common_name: string;
	holder_booking_id: string;
	holder_user_id: string;
	holder_name: string | null;
	holder_picture: string | null;
	expected_return_date: string | null;
}

/** docs/implementation/delayed-return-swap.md: response of the read-only delay-preview endpoint. */
export type DelayPreview =
	| { blocked: false }
	| { blocked: true; booking_id: string; holder_user_id: string; holder_name: string | null; holder_picture: string | null };

export interface ArticleEvent {
	id: string;
	article_id: string;
	actor_id: string;
	actor_name: string;
	event_type: string;
	description: string;
	metadata: Record<string, any>;
	created_at: string;
}

export interface BookingEvent {
	id: string;
	booking_id: string;
	actor_id: string;
	actor_name: string;
	actor_picture: string | null;
	event_type: string;
	message: string;
	metadata: Record<string, any>;
	created_at: string;
	/** The message holds text a person typed; only set by `listBookingEvents`. */
	typed_message?: boolean;
}

export interface AvailabilityGroup {
	commercial_name: string;
	available_count: number;
	reported_usable_count: number;
	incoming_count: number;
	under_repair_count: number;
	approval_level: string;
	category_name: string;
	location_name: string;
	image_ids: string[];
	location_id: string;
	description: string;
	instructions: string;
	links: ArticleLink[];
}

export type PackageVisibility = 'view' | 'book' | 'trusted' | 'manager';

export interface PackageItem {
	id: string;
	commercial_name: string;
	location_id: string;
	location_name: string;
	quantity: number;
	available_articles: number;
	stale: boolean;
}

export interface PackageImage {
	id: string;
	file_id: string;
	format: string;
	title: string;
	attribution: string;
}

export interface ImageUploadMeta {
	title?: string;
	description?: string;
	format?: string;
	shared?: boolean;
	attribution?: string;
}

export interface EquipmentPackage {
	id: string;
	name: string;
	description: string;
	visibility: PackageVisibility;
	archived: boolean;
	created_by: string | null;
	created_at: string;
	updated_at: string;
	tags: string[];
	image: PackageImage | null;
	items: PackageItem[];
}

export interface PackageComparisonLine {
	commercial_name: string;
	location_id: string;
	location_name: string;
	booked: number;
	in_package: number;
	stale: boolean;
}

export interface PackageComparison {
	missing: PackageComparisonLine[];
	extra: PackageComparisonLine[];
	differing: PackageComparisonLine[];
	matching: number;
}

export interface PackageEvent {
	id: string;
	user_id: string;
	user_name: string;
	user_picture: string | null;
	event_type: string;
	detail: {
		name?: string;
		from?: string;
		to?: string;
		commercial_name?: string;
		location_name?: string;
		quantity?: number;
		old_quantity?: number;
	};
	created_at: string;
}

export interface PackageCatalogEntry {
	commercial_name: string;
	location_id: string;
	location_name: string;
	category_name: string;
	article_count: number;
}

export interface PackageLineInput {
	commercial_name: string;
	location_id: string;
	quantity: number;
}

export interface PackageInput {
	name: string;
	description: string;
	visibility?: PackageVisibility;
	archived?: boolean;
	tags?: string[];
	items?: PackageLineInput[];
	/** Create only: take the lines from this booking instead of `items`. */
	from_booking_id?: string;
}

/** A line chosen when applying a package, with the wanted quantity. */
export type ApplyPackageLine = PackageLineInput;

export type ApplyPackageReason = '' | 'stale' | 'insufficient_availability' | 'requires_approval';

export interface ApplyPackageResult {
	added: number;
	items: {
		commercial_name: string;
		location_name: string;
		requested: number;
		added: number;
		/** What the booking held of the line before the call. */
		in_booking: number;
		reason: ApplyPackageReason;
	}[];
}

export interface GroupSettings {
	package_manage_role: string;
	notification_email_from: string;
	notification_from_name: string;
	smtp_host: string;
	smtp_port: number;
	smtp_tls: string;
	smtp_user: string;
	smtp_key_set: boolean;
	smtp_key_masked: string;
	system_smtp_configured: boolean;
	system_smtp_from: string;
	system_smtp_from_name: string;
	smtp_effective_source: 'system' | 'custom' | 'none';
	smtp_effective_from: string;
	smtp_effective_from_name: string;
	gchat_configured: boolean;
	gchat_admin_email: string;
	default_approval_level: string;
	default_access_unknown: string;
	default_access_troop: string;
	default_access_role: string;
	image_upload_role: string;
	booking_role: string;
	article_edit_role: string;
	issue_resolve_role: string;
	manager_notes_role: string;
	personal_booking_role: string;
	default_language: string;
	draft_archive_days: number;
	rejected_archive_days: number;
	notification_channels: string[];
	logo_url: string;
	logo_square_url: string;
	/** Platform/system contact (deployment ADMIN_EMAIL), empty when unset. Read-only. */
	admin_email: string;
	/** Managed by platform admins outside this endpoint. Read-only here. */
	base_url: string;
	base_url_status: 'unset' | 'pending' | 'active' | 'failing';
	base_url_effective: string;
	base_url_checked_at: string | null;
	base_url_last_error: string;
}

/** A member of a manager-level team, reachable by members with a question. */
export interface TeamChannelState {
	connected: boolean;
	used: boolean;
	/** Set when the latest delivery to the current address or space failed. */
	failure: { at: string; error: string } | null;
}

export interface TeamOverview {
	id: string;
	name: string;
	type: string;
	access_level: string;
	members_can_book: boolean;
	claim_mappings: { claim_scope: string; claim_id: string }[];
	member_count: number;
	email: TeamChannelState;
	gchat: TeamChannelState;
}

export interface TeamMember {
	id: string;
	name: string;
	picture: string | null;
	member_only: boolean;
}

export interface ContactPerson {
	id: string;
	name: string;
	picture: string | null;
	email: string;
}

/** A manager team with a shared notification address ("Gemensam adress"). */
export interface ContactTeam {
	id: string;
	name: string;
	type: string;
	notification_email: string;
	members: ContactPerson[];
}

/** The equipment-manager contact list shown to any member of the group. */
export interface ManagerContacts {
	teams: ContactTeam[];
}

export interface ResolvedPref {
	policy: 'always' | 'if_no_broadcast' | 'never';
	source: 'user' | 'team_default' | 'group_default' | 'system_default';
	default_policy: 'always' | 'if_no_broadcast' | 'never';
}

export type NotificationPrefs = Record<string, ResolvedPref>;

export interface GChatSpace {
	name: string;
	displayName: string;
	spaceType: string;
	can_auto_add: boolean;
	bot_is_member: boolean;
}

export interface IssueArticle {
	id: string;
	commercial_name: string;
	common_name: string;
	location_id: string;
	location_name: string;
	individually_tracked: boolean;
}

export interface IssueAssignee {
	user_id: string;
	user_name: string;
	assigned_at: string;
}

export interface GroupMember {
	id: string;
	name: string;
	email: string;
	access_level: string;
}

export interface UserTeamAffiliation {
	id: string;
	name: string;
	type: string;
	access_level: string;
	member_only?: boolean;
}

export interface UserOpenBooking {
	id: string;
	status: string;
	start_date: string;
	end_date: string;
	used_by_team_id?: string;
	team_name?: string;
	used_by_external?: string;
	title?: string;
}

export interface UserIssueSummary {
	id: string;
	title: string;
	severity: string;
	status: string;
	created_at: string;
}

export interface UserInfo {
	id: string;
	name: string;
	picture: string | null;
	notification_email: string | null;
	teams: UserTeamAffiliation[];
	open_bookings: UserOpenBooking[];
	issues: UserIssueSummary[];
}

export interface IssueEvent {
	id: string;
	issue_id: string;
	actor_id: string;
	actor_name: string;
	event_type: string;
	description: string;
	metadata: Record<string, any>;
	created_at: string;
}

// Issue as returned by GET /issues (list)
export interface Issue {
	id: string;
	title: string;
	description: string;
	severity: 'usable' | 'unusable' | 'missing';
	status: 'open' | 'in_progress' | 'resolved' | 'archived';
	reporter_id: string;
	reporter_name: string;
	booking_id: string | null;
	created_at: string;
	updated_at: string;
	articles: IssueArticle[];
	assignees: IssueAssignee[];
	/** Only meaningful when the list was requested with include_mine=true. */
	is_mine: boolean;
}

// Issue as returned by GET /issues/:id, POST /issues, etc. (detail)
export interface IssueDetail {
	id: string;
	title: string;
	description: string;
	severity: 'usable' | 'unusable' | 'missing';
	status: 'open' | 'in_progress' | 'resolved' | 'archived';
	reporter: { id: string; name: string };
	booking_id: string | null;
	created_at: string;
	updated_at: string;
	articles: IssueArticle[];
	assignees: IssueAssignee[];
	events: IssueEvent[];
	/** Reporter or issue_resolve_role, and the issue is open/in progress. */
	can_edit: boolean;
}

export interface SharedImage {
	id: string;
	file_id: string;
	title: string;
	description: string;
	format: string;
	shared: boolean;
	attribution: string;
	created_at: string;
}

/** How the preview classified one CSV row. */
export type ImportRowStatus = 'new' | 'duplicate' | 'error';

/** What to do with a row on confirm. */
export type ImportAction = 'create' | 'update' | 'skip';

/** Normalized CSV row fields. Preview returns them and confirm sends them back. */
export interface ImportFields {
	commercial_name: string;
	common_name: string;
	count: number;
	description: string;
	instructions: string;
	manager_notes: string;
	location: string;
	place: string;
	tags: string;
	requires_approval: string;
	individually_tracked: boolean;
}

export interface ImportPreviewDuplicate {
	article_id: string;
	common_name: string;
	location: string;
	existing_count: number;
	changed_fields: string[];
}

export interface ImportPreviewRow {
	row_number: number;
	fields: ImportFields;
	status: ImportRowStatus;
	count: number;
	duplicate?: ImportPreviewDuplicate;
	error?: string;
}

export interface ImportPreviewResponse {
	rows: ImportPreviewRow[];
}

export interface ImportConfirmRow {
	row_number: number;
	action: ImportAction;
	fields: ImportFields;
	duplicate_article_id?: string | null;
}

export interface ImportConfirmResponse {
	created: number;
	updated: number;
	skipped: number;
	units_added: number;
}

interface FetchOptions {
	fetch?: typeof globalThis.fetch;
}

// A booking that stops an article from being archived.
export interface ArchiveConflict {
	article_id: string;
	article_name: string;
	booking_id: string;
	booking_dates: string;
	booking_team: string;
}

export class ApiError extends Error {
	statusCode: number;
	body: Record<string, any>;
	constructor(message: string, statusCode: number, body: Record<string, any>) {
		super(message);
		this.statusCode = statusCode;
		this.body = body;
	}
}

async function request<T>(path: string, opts: FetchOptions = {}): Promise<T> {
	const f = opts.fetch ?? globalThis.fetch;
	const res = await f(`${API_BASE}${path}`, { headers: { 'Content-Type': 'application/json' } });
	if (!res.ok) {
		const body = await res.json().catch(() => ({}));
		throw new ApiError(body.error || res.statusText, res.status, body);
	}
	return res.json();
}

// Multipart image upload shared by article and package images.
async function postImageForm<T>(
	path: string,
	file: Blob | File,
	fields: Record<string, string>,
	meta: ImageUploadMeta | undefined,
	opts: FetchOptions
): Promise<T> {
	const f = opts.fetch ?? globalThis.fetch;
	const formData = new FormData();
	formData.append('file', file, file instanceof File ? file.name : 'crop.jpg');
	for (const [key, value] of Object.entries(fields)) formData.append(key, value);
	if (meta?.title) formData.append('title', meta.title);
	if (meta?.description) formData.append('description', meta.description);
	if (meta?.format) formData.append('format', meta.format);
	if (meta?.shared) formData.append('shared', 'true');
	if (meta?.attribution) formData.append('attribution', meta.attribution);
	const res = await f(`${API_BASE}${path}`, { method: 'POST', body: formData });
	if (!res.ok) {
		const b = await res.json().catch(() => ({}));
		throw new ApiError(b.error || res.statusText, res.status, b);
	}
	return res.json() as Promise<T>;
}

async function requestMut<T>(path: string, method: string, body: unknown, opts: FetchOptions = {}): Promise<T> {
	const f = opts.fetch ?? globalThis.fetch;
	const res = await f(`${API_BASE}${path}`, {
		method,
		headers: { 'Content-Type': 'application/json' },
		body: body !== undefined ? JSON.stringify(body) : undefined
	});
	if (!res.ok) {
		const b = await res.json().catch(() => ({}));
		throw new ApiError(b.error || res.statusText, res.status, b);
	}
	if (res.status === 204) return undefined as T;
	return res.json();
}

/** Item changes made from the pickup list must not reopen the booking. */
function pickupQuery(duringPickup: boolean): string {
	return duringPickup ? '?during_pickup=true' : '';
}

export function createApiClient(opts: FetchOptions = {}) {
	return {
		getMe: () => request<{ member_id: string; group_id: string; group_name: string; name: string; email: string; picture: string | null; notification_email: string | null; teams: { team_id: string; team_name: string; team_type: string; access_level: string }[]; max_access: string }>('/me', opts),
		listArticles: (params?: { search?: string; category_id?: string; location_id?: string; category_ids?: string[]; location_ids?: string[]; status?: string; mine?: boolean; with_availability?: boolean; date?: string }) => {
			const query = new URLSearchParams();
			if (params?.search) query.set('search', params.search);
			if (params?.category_ids?.length) query.set('category_ids', params.category_ids.join(','));
			else if (params?.category_id) query.set('category_id', params.category_id);
			if (params?.location_ids?.length) query.set('location_ids', params.location_ids.join(','));
			else if (params?.location_id) query.set('location_id', params.location_id);
			if (params?.status) query.set('status', params.status);
			if (params?.mine) query.set('mine', 'true');
			if (params?.with_availability) query.set('with_availability', 'true');
			if (params?.date) query.set('date', params.date);
			const qs = query.toString();
			return request<Article[]>(`/articles${qs ? '?' + qs : ''}`, opts);
		},
		listLocations: () => request<Location[]>('/locations', opts),
		listCategories: () => request<Category[]>('/categories', opts),
		checkAvailability: (startDate: string, endDate: string, params?: { category_id?: string; location_id?: string; bookable_only?: boolean }) => {
			const query = new URLSearchParams({ start_date: startDate, end_date: endDate });
			if (params?.category_id) query.set('category_id', params.category_id);
			if (params?.location_id) query.set('location_id', params.location_id);
			if (params?.bookable_only === true) query.set('bookable_only', 'true');
			return request<AvailabilityGroup[]>(`/articles/availability?${query}`, opts);
		},
		createBooking: (data: { start_date: string; end_date: string; title: string; used_by_team_id?: string; used_by_external?: string }) =>
			requestMut<Booking>('/bookings', 'POST', data, opts),
		listBookings: () => request<Booking[]>('/bookings', opts),
		getBooking: (id: string) =>
			request<BookingDetail>(
				`/bookings/${id}`,
				opts
			),
		addBookingShare: (id: string, data: { user_id?: string; team_id?: string; permission: SharePermission }) =>
			requestMut<BookingShare[]>(`/bookings/${id}/shares`, 'POST', data, opts),
		removeBookingShare: (id: string, shareId: string) =>
			requestMut<BookingShare[]>(`/bookings/${id}/shares/${shareId}`, 'DELETE', undefined, opts),
		getDelayPreview: (bookingId: string, itemId: string, expectedReturnDate: string) => {
			const query = new URLSearchParams({ expected_return_date: expectedReturnDate });
			return request<DelayPreview>(`/bookings/${bookingId}/items/${itemId}/delay-preview?${query}`, opts);
		},
		updateBooking: (id: string, data: Record<string, unknown>) =>
			requestMut<Booking>(`/bookings/${id}`, 'PUT', data, opts),
		// Editing a pre-checkout booking returns it to draft (items stay reserved,
		// must be resubmitted). No-op for drafts.
		reopenBooking: (id: string) =>
			requestMut<Booking>(`/bookings/${id}/reopen`, 'POST', {}, opts),
		applyPackage: (bookingId: string, packageId: string, lines: ApplyPackageLine[], duringPickup = false) =>
			requestMut<ApplyPackageResult>(`/bookings/${bookingId}/apply-package${pickupQuery(duringPickup)}`, 'POST', { package_id: packageId, lines }, opts),
		comparePackage: (bookingId: string, packageId: string) =>
			request<PackageComparison>(`/bookings/${bookingId}/compare-package?package_id=${packageId}`, opts),
		/** Adds what the booking is short of, for one line or for the whole package. */
		addMissingFromPackage: (
			bookingId: string,
			packageId: string,
			line?: { commercial_name: string; location_id: string }
		) =>
			requestMut<ApplyPackageResult>(`/bookings/${bookingId}/apply-package`, 'POST', {
				package_id: packageId,
				missing_only: true,
				commercial_name: line?.commercial_name,
				location_id: line?.location_id
			}, opts),
		listPackages: (includeArchived = false) =>
			request<EquipmentPackage[]>(`/packages${includeArchived ? '?include_archived=true' : ''}`, opts),
		getPackage: (id: string) => request<EquipmentPackage>(`/packages/${id}`, opts),
		listPackageEvents: (id: string) => request<PackageEvent[]>(`/packages/${id}/events`, opts),
		getPackageCatalog: () => request<PackageCatalogEntry[]>('/packages/catalog', opts),
		createPackage: (data: PackageInput) => requestMut<EquipmentPackage>('/packages', 'POST', data, opts),
		updatePackage: (id: string, data: PackageInput) =>
			requestMut<EquipmentPackage>(`/packages/${id}`, 'PUT', data, opts),
		deletePackage: (id: string) => requestMut<void>(`/packages/${id}`, 'DELETE', undefined, opts),
		addBookingItems: (bookingId: string, commercialName: string, quantity: number, locationName?: string, duringPickup = false) =>
			requestMut<BookingItem[]>(`/bookings/${bookingId}/items${pickupQuery(duringPickup)}`, 'POST', { commercial_name: commercialName, quantity, location_name: locationName }, opts),
		removeBookingItem: (bookingId: string, itemId: string, duringPickup = false) =>
			requestMut<void>(`/bookings/${bookingId}/items/${itemId}${pickupQuery(duringPickup)}`, 'DELETE', undefined, opts),
		cancelBooking: (id: string) =>
			requestMut<Booking | void>(`/bookings/${id}/cancel`, 'POST', {}, opts),
		listMergeCandidates: (id: string) => request<MergeCandidate[]>(`/bookings/${id}/merge-candidates`, opts),
		mergeBooking: (id: string, sourceBookingId: string) =>
			requestMut<{ booking: Booking; items_moved: number }>(`/bookings/${id}/merge`, 'POST', { source_booking_id: sourceBookingId }, opts),
		copyBooking: (id: string, dates?: { start_date: string; end_date: string }) =>
			requestMut<{ booking: Booking; items_copied: number; items_total: number }>(`/bookings/${id}/copy`, 'POST', dates ?? {}, opts),
		collectAll: (id: string) =>
			requestMut<{ collected: number }>(`/bookings/${id}/collect-all`, 'POST', {}, opts),
		closeBooking: (id: string, outcome: CloseOutcome) =>
			requestMut<Booking>(`/bookings/${id}/close`, 'POST', { outcome }, opts),
		finishPickup: (id: string) =>
			requestMut<{ released: number; picked: number }>(`/bookings/${id}/finish-pickup`, 'POST', {}, opts),
		updateItemPickup: (bookingId: string, itemId: string, pickupStatus: string, articleStatus?: string, comment?: string, imageIds?: string[]) =>
			requestMut<BookingItem>(`/bookings/${bookingId}/items/${itemId}/pickup`, 'PUT', {
				pickup_status: pickupStatus,
				...(articleStatus ? { article_status: articleStatus } : {}),
				...(comment ? { comment } : {}),
				...(imageIds?.length ? { image_ids: imageIds } : {})
			}, opts),
		swapItem: (bookingId: string, itemId: string, newArticleId: string) =>
			requestMut<BookingItem>(`/bookings/${bookingId}/items/${itemId}/swap`, 'POST', { new_article_id: newArticleId }, opts),
		listAvailableArticles: (startDate: string, endDate: string, params?: { exclude_booking_id?: string; commercial_name?: string; exclude_own_items?: boolean }) => {
			const query = new URLSearchParams({ start_date: startDate, end_date: endDate });
			if (params?.exclude_booking_id) query.set('exclude_booking_id', params.exclude_booking_id);
			if (params?.commercial_name) query.set('commercial_name', params.commercial_name);
			if (params?.exclude_own_items === false) query.set('exclude_own_items', 'false');
			return request<{ id: string; commercial_name: string; common_name: string; location_id: string; location_name: string; place: string; status: string; approval_level: string; expected_available_date: string | null }[]>(`/articles/availability/articles?${query}`, opts);
		},
		returnBooking: (id: string) =>
			requestMut<Booking>(`/bookings/${id}/return`, 'POST', {}, opts),
		updateItemReturn: (bookingId: string, itemId: string, data: { return_status: string; expected_return_date?: string; image_ids?: string[] }) =>
			requestMut<BookingItem>(`/bookings/${bookingId}/items/${itemId}/return`, 'PUT', data, opts),
		listTeams: () => request<Team[]>('/teams', opts),
		getTeamsOverview: () => request<TeamOverview[]>('/teams/overview', opts),
		listTeamMembers: (id: string) => request<TeamMember[]>(`/teams/${id}/members`, opts),
		createTeam: (data: { name: string; type: string; access_level?: string; members_can_book?: boolean; claim_scope?: string; claim_id?: string }) =>
			requestMut<Team>('/teams', 'POST', data, opts),
		updateTeam: (id: string, data: { name?: string; type?: string; access_level?: string; members_can_book?: boolean }) =>
			requestMut<Team>(`/teams/${id}`, 'PUT', data, opts),
		deleteTeam: (id: string) =>
			requestMut<void>(`/teams/${id}`, 'DELETE', undefined, opts),

		// Approval
		approveBooking: (id: string, message?: string) =>
			requestMut<Booking>(`/bookings/${id}/approve`, 'POST', { message: message ?? '' }, opts),
		rejectBooking: (id: string, message?: string) =>
			requestMut<Booking>(`/bookings/${id}/reject`, 'POST', { message: message ?? '' }, opts),
		submitBooking: (id: string, message?: string, forceApproval?: boolean) =>
			requestMut<Booking>(`/bookings/${id}/submit`, 'POST', {
				...(message ? { message } : {}),
				...(forceApproval ? { force_approval: true } : {})
			}, opts),
		listBookingEvents: (bookingId: string) =>
			request<BookingEvent[]>(`/bookings/${bookingId}/events`, opts),
		addBookingNote: (bookingId: string, message: string) =>
			requestMut<BookingEvent>(`/bookings/${bookingId}/events`, 'POST', { message }, opts),
		listPendingApprovals: () => request<Booking[]>('/bookings?status=submitted', opts),

		// Article status & events
		updateArticleStatus: (articleId: string, data: { status: string; comment?: string; image_ids?: string[] }) =>
			requestMut<Article>(`/articles/${articleId}/status`, 'PUT', data, opts),
		listArticleEvents: (articleId: string, limit?: number) => {
			const query = new URLSearchParams();
			if (limit) query.set('limit', String(limit));
			const qs = query.toString();
			return request<{ events: ArticleEvent[]; has_more: boolean }>(`/articles/${articleId}/events${qs ? '?' + qs : ''}`, opts);
		},
		listArticleGroupEvents: (articleId: string, limit?: number) => {
			const query = new URLSearchParams();
			if (limit) query.set('limit', String(limit));
			const qs = query.toString();
			return request<{ events: ArticleEvent[]; has_more: boolean }>(`/articles/${articleId}/group-events${qs ? '?' + qs : ''}`, opts);
		},
		addArticleNote: (articleId: string, message: string, imageIds?: string[]) =>
			requestMut<void>(`/articles/${articleId}/events`, 'POST', { message, ...(imageIds?.length ? { image_ids: imageIds } : {}) }, opts),

		// Group settings
		getGroupSettings: () => request<GroupSettings>('/group-settings', opts),
		getManagerContacts: () => request<ManagerContacts>('/group-settings/contacts', opts),
		updateGroupSettings: (data: { default_approval_level?: string; default_language?: string; draft_archive_days?: number; rejected_archive_days?: number }) =>
			requestMut<GroupSettings>('/group-settings', 'PUT', data, opts),
		testSmtpSettings: (data: {
			use_custom_smtp: boolean;
			notification_email_from: string;
			notification_from_name: string;
			smtp_host: string;
			smtp_port: number;
			smtp_tls: string;
			smtp_user: string;
			smtp_key?: string;
		}) =>
			requestMut<GroupSettings>('/group-settings/smtp-test', 'POST', data, opts),
		uploadGchatKey: (keyJson: string, adminEmail: string) =>
			requestMut<{ gchat_configured: boolean; gchat_admin_email: string; spaces: GChatSpace[] }>('/group-settings/gchat-key', 'POST', { key_json: JSON.parse(keyJson), admin_email: adminEmail }, opts),
		deleteGchatKey: () =>
			requestMut<void>('/group-settings/gchat-key', 'DELETE', undefined, opts),
		listGchatSpaces: () =>
			request<GChatSpace[]>('/group-settings/gchat-spaces', opts),
		setTeamGchatSpace: (teamId: string, gchatSpaceId: string) =>
			requestMut<void>(`/teams/${teamId}/gchat-space`, 'PUT', { gchat_space_id: gchatSpaceId }, opts),
		clearTeamGchatSpace: (teamId: string) =>
			requestMut<void>(`/teams/${teamId}/gchat-space`, 'DELETE', undefined, opts),
updateLanguage: (language: string | null) =>
			requestMut<void>('/me/language', 'PUT', { language }, opts),
		removeAccount: () =>
			requestMut<void>('/me', 'DELETE', undefined, opts),
		getNotificationPrefs: () =>
			request<{ prefs: NotificationPrefs }>('/me/notification-prefs', opts),
		updateNotificationPrefs: (data: Record<string, PerEventPrefs | null>) =>
			requestMut<void>('/me/notification-prefs', 'PUT', data, opts),
		resetNotificationPrefs: () =>
			requestMut<void>('/me/notification-prefs', 'DELETE', undefined, opts),
		setNotificationEmail: (email: string | null) =>
			requestMut<{ sent?: boolean; cleared?: boolean; skipped?: boolean }>('/me/notification-email', 'PUT', { email: email ?? '' }, opts),
		getGroupNotificationDefaults: () =>
			request<{
				defaults: Record<string, PerEventPrefs>;
				system_defaults: Record<string, PerEventPrefs>;
				default_gruppkanal_channels: string[];
			}>('/group-settings/notification-defaults', opts),
		updateGroupNotificationDefaults: (data: { defaults: Record<string, PerEventPrefs>; default_gruppkanal_channels: string[] }) =>
			requestMut<void>('/group-settings/notification-defaults', 'PUT', data, opts),
		forceGroupNotificationDefaults: () =>
			requestMut<{ reset_user_count: number; reset_team_count: number }>('/group-settings/force-notification-defaults', 'POST', undefined, opts),
		getTeamNotificationSettings: (id: string) =>
			request<TeamNotifSettings>(`/teams/${id}/notification-settings`, opts),
		updateTeamNotificationSettings: (id: string, data: Partial<Pick<TeamNotifSettings, 'notification_email' | 'notification_prefs' | 'gruppkanal_channels'>>) =>
			requestMut<void>(`/teams/${id}/notification-settings`, 'PUT', data, opts),
		updateTeamName: (id: string, name: string) =>
			requestMut<Team>(`/teams/${id}/name`, 'PUT', { name }, opts),
		setTeamMembersCanBook: (id: string, membersCanBook: boolean) =>
			requestMut<Team>(`/teams/${id}/members-can-book`, 'PUT', { members_can_book: membersCanBook }, opts),

		// Article links. The plain list/get responses only include links the
		// caller may see; listArticleLinks returns all of them and requires the
		// group's article edit permission.
		listArticleLinks: (articleId: string) =>
			request<ArticleLinkEdit[]>(`/articles/${articleId}/links`, opts),
		listBrokenArticleLinks: () =>
			request<BrokenArticleLink[]>('/group-settings/broken-links', opts),
		acknowledgeBrokenArticleLink: (id: string) =>
			requestMut<void>(`/group-settings/broken-links/${id}/ack`, 'POST', undefined, opts),
		unacknowledgeBrokenArticleLink: (id: string) =>
			requestMut<void>(`/group-settings/broken-links/${id}/ack`, 'DELETE', undefined, opts),
		checkArticleLinks: () =>
			requestMut<{ checked: number; broken: number; total: number; truncated: boolean }>('/group-settings/check-links', 'POST', undefined, opts),

		// Article CRUD
		getArticle: (id: string) => request<Article>(`/articles/${id}`, opts),
		createArticle: (data: Record<string, unknown>) =>
			requestMut<Article>('/articles', 'POST', data, opts),
		updateArticle: (id: string, data: Record<string, unknown>, group?: boolean) =>
			requestMut<Article>(`/articles/${id}${group ? '?group=true' : ''}`, 'PUT', data, opts),
		deleteArticle: (id: string) =>
			requestMut<void>(`/articles/${id}`, 'DELETE', undefined, opts),

		// Bulk operations
		bulkUpdateArticles: (data: { article_ids: string[]; status?: string; location_id?: string; approval_level?: string; comment?: string }) =>
			requestMut<{ updated: number; conflicts: ArchiveConflict[] }>('/articles/bulk', 'PUT', data, opts),
		updateGroupCount: (data: { commercial_name: string; location_id: string; new_count: number }) =>
			requestMut<{ count: number }>('/articles/group-count', 'POST', data, opts),
		convertTracking: (id: string, individually_tracked: boolean) =>
			requestMut<{ converted: number }>(`/articles/${id}/convert-tracking`, 'POST', { individually_tracked }, opts),

		// CSV round-trip: import-compatible export, preview, and confirm
		exportArticlesCsv: async (): Promise<Blob> => {
			const f = opts.fetch ?? globalThis.fetch;
			const res = await f(`${API_BASE}/articles/export.csv`);
			if (!res.ok) {
				const b = await res.json().catch(() => ({}));
				throw new ApiError(b.error || res.statusText, res.status, b);
			}
			return res.blob();
		},

		previewArticleImport: async (file: File): Promise<ImportPreviewResponse> => {
			const f = opts.fetch ?? globalThis.fetch;
			const formData = new FormData();
			formData.append('file', file);
			const res = await f(`${API_BASE}/articles/import/preview`, {
				method: 'POST',
				body: formData
			});
			if (!res.ok) {
				const b = await res.json().catch(() => ({}));
				throw new ApiError(b.error || res.statusText, res.status, b);
			}
			return res.json() as Promise<ImportPreviewResponse>;
		},

		confirmArticleImport: (rows: ImportConfirmRow[]) =>
			requestMut<ImportConfirmResponse>('/articles/import/confirm', 'POST', { rows }, opts),

		uploadGroupLogo: async (file: File) => {
			const f = opts.fetch ?? globalThis.fetch;
			const formData = new FormData();
			formData.append('file', file);
			const res = await f(`${API_BASE}/group-settings/logo`, {
				method: 'POST',
				body: formData
			});
			if (!res.ok) {
				const b = await res.json().catch(() => ({}));
				throw new ApiError(b.error || res.statusText, res.status, b);
			}
			return res.json() as Promise<{ logo_url: string }>;
		},
		deleteGroupLogo: () =>
			requestMut<void>('/group-settings/logo', 'DELETE', undefined, opts),

		uploadGroupLogoSquare: async (file: File) => {
			const f = opts.fetch ?? globalThis.fetch;
			const formData = new FormData();
			formData.append('file', file);
			const res = await f(`${API_BASE}/group-settings/logo-square`, {
				method: 'POST',
				body: formData
			});
			if (!res.ok) {
				const b = await res.json().catch(() => ({}));
				throw new ApiError(b.error || res.statusText, res.status, b);
			}
			return res.json() as Promise<{ logo_square_url: string }>;
		},
		deleteGroupLogoSquare: () =>
			requestMut<void>('/group-settings/logo-square', 'DELETE', undefined, opts),

		uploadIssueImage: async (file: File) => {
			const f = opts.fetch ?? globalThis.fetch;
			const formData = new FormData();
			formData.append('file', file);
			const res = await f(`${API_BASE}/images/issue`, {
				method: 'POST',
				body: formData
			});
			if (!res.ok) {
				const b = await res.json().catch(() => ({}));
				throw new ApiError(b.error || res.statusText, res.status, b);
			}
			return res.json() as Promise<{ image_id: string }>;
		},

		uploadProductImage: (file: Blob | File, commercialName: string, locationId: string, meta?: ImageUploadMeta) =>
			postImageForm<{ image: Record<string, any>; image_ids: string[] }>(
				'/images/product',
				file,
				{ commercial_name: commercialName, location_id: locationId },
				meta,
				opts
			),
		uploadPackageImage: (packageId: string, file: Blob | File, meta?: ImageUploadMeta) =>
			postImageForm<EquipmentPackage>(`/packages/${packageId}/image`, file, {}, meta, opts),
		addPackageImageFromShared: (packageId: string, sourceImageId: string, title: string, description: string) =>
			requestMut<EquipmentPackage>(`/packages/${packageId}/image/from-shared`, 'POST', {
				source_image_id: sourceImageId,
				title,
				description
			}, opts),
		deletePackageImage: (packageId: string) =>
			requestMut<void>(`/packages/${packageId}/image`, 'DELETE', undefined, opts),
		deleteProductImage: async (imageId: string, commercialName: string, locationId: string) => {
			const query = new URLSearchParams({ commercial_name: commercialName, location_id: locationId });
			return requestMut<void>(`/images/product/${imageId}?${query}`, 'DELETE', undefined, opts);
		},
		getProductImageMeta: (imageId: string) =>
			request<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean; attribution: string; ref_count: number }>(`/images/product/${imageId}`, opts),
		updateProductImage: (imageId: string, data: { title: string; description: string; shared: boolean; attribution: string }) =>
			requestMut<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean }>(`/images/product/${imageId}`, 'PUT', data, opts),
		listMyImages: () =>
			request<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean; created_at: string; own_group_count: number; other_group_count: number }[]>('/images/my', opts),
		listArticlesUsingImage: (imageId: string) =>
			request<{ commercial_name: string; location_name: string; article_id: string }[]>(`/images/my/${imageId}/articles`, opts),
		listPackagesUsingImage: (imageId: string) =>
			request<{ id: string | null; name: string | null }[]>(`/images/my/${imageId}/packages`, opts),
		deleteMyImage: (imageId: string) =>
			requestMut<void>(`/images/my/${imageId}`, 'DELETE', undefined, opts),
		listProductImages: (commercialName: string, locationId: string) => {
			const query = new URLSearchParams({ commercial_name: commercialName, location_id: locationId });
			return request<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean; attribution: string; uploaded_by: string; created_at: string }[]>(`/images/product?${query}`, opts);
		},
		listSharedImages: (search?: string) => {
			const query = new URLSearchParams();
			if (search) query.set('search', search);
			const qs = query.toString();
			return request<SharedImage[]>(`/images/shared${qs ? '?' + qs : ''}`, opts);
		},
		addFromShared: (sourceImageId: string, commercialName: string, locationId: string, title: string, description: string) =>
			requestMut<{ image: Record<string, any>; image_ids: string[] }>('/images/product/from-shared', 'POST', {
				source_image_id: sourceImageId,
				commercial_name: commercialName,
				location_id: locationId,
				title,
				description
			}, opts),
		reorderProductImages: (commercialName: string, locationId: string, imageIds: string[]) =>
			requestMut<{ image_ids: string[] }>('/images/product/reorder', 'PUT', {
				commercial_name: commercialName,
				location_id: locationId,
				image_ids: imageIds
			}, opts),

		// Location CRUD
		createLocation: (data: { name: string; sort_order?: number }) =>
			requestMut<Location>('/locations', 'POST', data, opts),
		updateLocation: (id: string, data: { name: string; sort_order?: number }) =>
			requestMut<Location>(`/locations/${id}`, 'PUT', data, opts),
		deleteLocation: (id: string) =>
			requestMut<void>(`/locations/${id}`, 'DELETE', undefined, opts),

		// Category CRUD
		createCategory: (data: { name: string; sort_order?: number }) =>
			requestMut<Category>('/categories', 'POST', data, opts),
		updateCategory: (id: string, data: { name: string; sort_order?: number }) =>
			requestMut<Category>(`/categories/${id}`, 'PUT', data, opts),
		deleteCategory: (id: string) =>
			requestMut<void>(`/categories/${id}`, 'DELETE', undefined, opts),

		// Issues
		listIssues: (params?: { status?: string; mine?: boolean; include_mine?: boolean; article_id?: string; severity?: string; location_ids?: string[]; search?: string }) => {
			const query = new URLSearchParams();
			if (params?.status) query.set('status', params.status);
			if (params?.mine) query.set('mine', 'true');
			if (params?.include_mine) query.set('include_mine', 'true');
			if (params?.article_id) query.set('article_id', params.article_id);
			if (params?.severity) query.set('severity', params.severity);
			if (params?.location_ids?.length) query.set('location_ids', params.location_ids.join(','));
			if (params?.search) query.set('search', params.search);
			const qs = query.toString();
			return request<Issue[]>(`/issues${qs ? '?' + qs : ''}`, opts);
		},
		hasIssues: (params?: { mine?: boolean }) => {
			const query = new URLSearchParams();
			if (params?.mine) query.set('mine', 'true');
			const qs = query.toString();
			return request<{ exists: boolean }>(`/issues/exists${qs ? '?' + qs : ''}`, opts);
		},
		createIssue: (data: { article_id: string; severity: string; description: string; booking_id?: string; image_ids?: string[]; count?: number }) =>
			requestMut<IssueDetail>('/issues', 'POST', data, opts),
		getIssue: (id: string) =>
			request<IssueDetail>(`/issues/${id}`, opts),
		updateIssue: (id: string, data: { description?: string; severity?: IssueDetail['severity']; status?: string; comment?: string }) =>
			requestMut<IssueDetail>(`/issues/${id}`, 'PUT', data, opts),
		addIssueComment: (id: string, data: { description: string; image_ids?: string[] }) =>
			requestMut<IssueDetail>(`/issues/${id}/comments`, 'POST', data, opts),
		replaceIssueAssignees: (id: string, userIds: string[]) =>
			requestMut<IssueDetail>(`/issues/${id}/assignees`, 'PUT', { user_ids: userIds }, opts),
		addIssueAssignee: (id: string, userId: string) =>
			requestMut<void>(`/issues/${id}/assignees`, 'POST', { user_id: userId }, opts),
		removeIssueAssignee: (id: string, userId: string) =>
			requestMut<void>(`/issues/${id}/assignees/${userId}`, 'DELETE', undefined, opts),
		listGroupMembers: (accessLevels?: string) =>
			request<GroupMember[]>(`/users${accessLevels ? `?access_levels=${accessLevels}` : ''}`, opts),
		searchUsers: (q: string) =>
			request<{ id: string; name: string; picture: string | null }[]>(`/users/search?q=${encodeURIComponent(q)}`, opts),
		getUserInfo: (id: string) => request<UserInfo>(`/users/${id}`, opts),
		addIssueArticle: (id: string, articleId: string) =>
			requestMut<IssueDetail>(`/issues/${id}/articles`, 'POST', { article_id: articleId }, opts),
		removeIssueArticle: (id: string, articleId: string) =>
			requestMut<void>(`/issues/${id}/articles/${articleId}`, 'DELETE', undefined, opts),
		submitJoin: (data: { org_id: string; org_type: string; group_name: string; role_name: string; role_key: string; team_name: string; contact_email: string; group_size: string; interested_in_custom_domain: boolean }) =>
			requestMut<{ sent: boolean }>('/join', 'POST', data, opts),
		getJoinContact: () => request<{ admin_email: string }>('/join/contact', opts),
	};
}
