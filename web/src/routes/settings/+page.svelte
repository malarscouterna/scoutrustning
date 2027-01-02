<script lang="ts">
	import {
		createApiClient,
		ApiError,
		type Location,
		type Category,
		type GroupSettings,
		type Team,
		type TeamNotifSettings,
		type NotificationPrefs,
		type PerEventPrefs,
		type BrokenArticleLink,
		type ImportAction,
		type ImportConfirmResponse,
		type ImportPreviewResponse
	} from '#lib/api/client.ts';

	import { browser } from '$app/env';
	import DemoLock from '#lib/components/DemoLock.svelte';
	import CrudList from '#lib/components/CrudList.svelte';
	import PackagesTab from '#lib/components/PackagesTab.svelte';
	import type { PageData } from './$types';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { switchGroup } from '#lib/activeGroup.ts';
	import { orgTypeLabel } from '#lib/org.ts';
	import { downloadBlob } from '#lib/download.ts';

	let { data }: { data: PageData } = $props();
	let user = $derived(data.user);
	const api = createApiClient();
	let mgr = $derived(user?.max_access === 'manager');
	let canPackages = $derived(canManagePackages(user));

	import { accessAtLeast, canManagePackages, type TeamMembership } from '#lib/user.ts';

	let teamsByAccess = $derived(
		(user?.teams ?? []).reduce((acc: Record<string, TeamMembership[]>, t) => {
			(acc[t.access_level] ??= []).push(t);
			return acc;
		}, {} as Record<string, TeamMembership[]>)
	);

	let myImages = $state<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean; created_at: string; own_group_count: number; other_group_count: number }[]>([]);
	let myImagesLoaded = $state(false);
	let expandedImageId = $state<string | null>(null);
	let expandedArticles = $state<{ commercial_name: string; location_name: string; article_id: string }[]>([]);
	// A package the user cannot see comes back with a null id and name.
	let expandedPackages = $state<{ id: string | null; name: string | null }[]>([]);

	// Teams the user has a role in; a scout's membership gives no team settings.
	let roleTeams = $derived((user?.teams ?? []).filter((t) => !t.member_only));

	// Team management state
	let allTeams = $state<Team[]>([]);
	$effect(() => { allTeams = data.teams ?? []; });
	const accessLevels = ['view', 'book', 'trusted', 'manager'] as const;
	let editingTeamId = $state<string | null>(null);
	let editingTeamName = $state('');
	let selectedTeamId = $state<string | null>(null);
	let teamError = $state('');
	let showAddTeam = $state(false);
	let newTeam = $state({ name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' });

	function teamsByLevel(level: string) {
		return allTeams.filter((t) => t.access_level === level).sort((a, b) => {
			if (a.type !== b.type) return a.type === 'troop' ? -1 : 1;
			return a.name.localeCompare(b.name);
		});
	}

	async function changeTeamLevel(teamId: string, newLevel: string) {
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { access_level: newLevel });

			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
		} catch(e) {
			teamError = translateError(e);
		}
	}

	async function changeMembersCanBook(teamId: string, membersCanBook: boolean) {
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { members_can_book: membersCanBook });
			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
		} catch (e) { teamError = translateError(e); }
	}

	async function renameTeam(teamId: string) {
		if (!editingTeamName.trim()) return;
		teamError = '';
		try {
			const updated = await api.updateTeam(teamId, { name: editingTeamName.trim() });
			allTeams = allTeams.map((t) => t.id === teamId ? { ...t, ...updated } : t);
			editingTeamId = null;
		} catch (e) { teamError = translateError(e); }
	}

	async function addTeam() {
		if (!newTeam.name.trim() || !newTeam.claim_id.trim()) return;
		teamError = '';
		try {
			const created = await api.createTeam({
				name: newTeam.name.trim(),
				type: newTeam.type,
				access_level: newTeam.access_level,
				claim_scope: newTeam.claim_scope,
				claim_id: newTeam.claim_id.trim()
			});
			allTeams = [...allTeams, created];
			newTeam = { name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' };
			showAddTeam = false;
		} catch (e) { teamError = translateError(e); }
	}

	async function deleteTeam(teamId: string, teamName: string) {
		if (!confirm(m.page_profile_delete_team_confirm({ teamName }))) return;
		teamError = '';
		try {
			await api.deleteTeam(teamId);
			allTeams = allTeams.filter((t) => t.id !== teamId);
		} catch(e) {
			teamError = translateError(e);
		}
	}

	let editingMyImage = $state<typeof myImages[0] | null>(null);
	let editMyTitle = $state('');
	let editMyDescription = $state('');
	let editMyShared = $state(false);
	let editMyAttribution = $state('');
	let editMySaving = $state(false);
	let editMyError = $state('');

	function startEditMyImage(img: typeof myImages[0]) {
		editingMyImage = img;
		editMyTitle = img.title;
		editMyDescription = img.description;
		editMyShared = img.shared;
		editMyAttribution = '';
		editMyError = '';
	}

	async function saveEditMyImage() {
		if (!editingMyImage) return;
		editMySaving = true;
		editMyError = '';
		try {
			await api.updateProductImage(editingMyImage.id, {
				title: editMyTitle,
				description: editMyDescription,
				shared: editMyShared,
				attribution: editMyAttribution,
			});

			myImages = myImages.map((i) => i.id === editingMyImage!.id
				? {
					...i,
					title: editMyTitle,
					description: editMyDescription,
					shared: editMyShared
				}
				: i);

			editingMyImage = null;
		} catch (e: any) {
			editMyError = translateError(e);
		} finally {
			editMySaving = false;
		}
	}

	async function loadMyImages() {
		if (myImagesLoaded) return;
		try {
			myImages = await api.listMyImages();
		} catch { /* ignore */ }
		myImagesLoaded = true;
	}

	async function toggleImageDetail(img: typeof myImages[0]) {
		if (expandedImageId === img.id) {
			expandedImageId = null;
			return;
		}
		expandedImageId = img.id;
		const [articles, usedByPackages] = await Promise.all([
			api.listArticlesUsingImage(img.id).catch(() => []),
			api.listPackagesUsingImage(img.id).catch(() => [])
		]);
		expandedArticles = articles;
		expandedPackages = usedByPackages;
	}

	function openFullscreen(img: { file_id: string; format: string }) {
		if (!browser) return;
		const dims: Record<string, { w: number; h: number }> = {
			landscape: { w: 2560, h: 1920 },
			portrait:  { w: 1920, h: 2560 },
			square:    { w: 2048, h: 2048 },
		};
		const d = dims[img.format] ?? { w: 1920, h: 1440 };
		import('photoswipe').then((pswpModule) => {
			import('photoswipe/style.css');
			const pswp = new pswpModule.default({
				dataSource: [{ src: `/api/v1/images/${img.file_id}.webp`, width: d.w, height: d.h }],
				index: 0,
				padding: { top: 20, bottom: 40, left: 0, right: 0 },
			});
			pswp.init();
		});
	}

	let deletingImageId = $state<string | null>(null);

	async function deleteMyImage(img: typeof myImages[0]) {
		if (deletingImageId) return;
		deletingImageId = img.id;
		try {
			// Packages that use the image as cover lose it, so the confirmation
			// must name them. Wait for the answer before asking.
			let usedByPackages: { id: string | null; name: string | null }[] | null = null;
			try {
				usedByPackages = await api.listPackagesUsingImage(img.id);
			} catch {
				usedByPackages = null;
			}

			const totalRefs = img.own_group_count + img.other_group_count;
			let confirmMsg = m.page_profile_delete_image_confirm();
			if (totalRefs > 1) {
				const parts: string[] = [];
				if (img.own_group_count > 1) parts.push(m.page_profile_image_in_own_group({ count: String(img.own_group_count - 1) }));
				if (img.other_group_count > 0) parts.push(m.page_profile_image_in_other_groups({ count: String(img.other_group_count) }));
				confirmMsg = m.page_profile_image_delete_used({ refs: parts.join(' & ') });
			}

			const notes: string[] = [];
			if (usedByPackages === null) {
				notes.push(m.page_profile_image_delete_covers_unknown());
			} else {
				const names = usedByPackages.flatMap((p) => (p.name ? [p.name] : []));
				if (names.length > 0) notes.push(m.page_profile_image_delete_covers({ names: names.join(', ') }));
				if (usedByPackages.some((p) => !p.name)) notes.push(m.page_profile_image_delete_covers_hidden());
			}
			if (!confirm([...notes, confirmMsg].join('\n\n'))) return;

			await api.deleteMyImage(img.id);
			myImages = myImages.filter((i) => i.id !== img.id);
			if (expandedImageId === img.id) expandedImageId = null;
		} catch (e: any) {
			alert(translateError(e));
		} finally {
			deletingImageId = null;
		}
	}

	$effect(() => {
		if (tab === 'profile') loadMyImages();
	});

	type Tab = 'profile' | 'teams' | 'group' | 'packages';
	let tab = $state<Tab>('profile');

	// --- Settings state (local mutable copies, synced from server data) ---
	let locations = $state<Location[]>([]);
	let categories = $state<Category[]>([]);
	let groupSettings = $state<GroupSettings | null>(null);
	const roleRank: Record<string, number> = { view: 0, book: 1, trusted: 2, manager: 3 };
	let canBeAssignedIssue = $derived(
		roleRank[user?.max_access ?? 'view'] >= roleRank[groupSettings?.issue_resolve_role ?? 'manager']
	);

	$effect(() => {
		locations = data.locations;
		categories = data.categories;
		groupSettings = data.groupSettings;
		if (data.groupSettings) {
			syncSmtpForm(data.groupSettings);
		}
	});

	// CSV export / import
	let exportLoading = $state(false);
	let exportError = $state('');
	let importFile = $state<File | null>(null);
	let importPreview = $state<ImportPreviewResponse | null>(null);
	let importResult = $state<ImportConfirmResponse | null>(null);
	let importActions = $state<Record<number, ImportAction>>({});
	let importBulkAction = $state<ImportAction>('skip');
	let importPreviewing = $state(false);
	let importConfirming = $state(false);
	let importError = $state('');

	const importPreviewRows = $derived(importPreview?.rows ?? []);
	const importNewRows = $derived(importPreviewRows.filter((row) => row.status === 'new'));
	const importDuplicateRows = $derived(importPreviewRows.filter((row) => row.status === 'duplicate'));
	const importErrorRows = $derived(importPreviewRows.filter((row) => row.status === 'error'));
	const importNewUnits = $derived(importNewRows.reduce((sum, row) => sum + Math.max(row.count, 1), 0));
	// Planned outcome shown on the confirm button. Duplicates default to skip.
	const importPlan = $derived.by(() => {
		let created = importNewUnits;
		let updated = 0;
		let skipped = 0;
		for (const row of importDuplicateRows) {
			const action = importActions[row.row_number] ?? 'skip';
			if (action === 'create') created += Math.max(row.count, 1);
			else if (action === 'update') updated++;
			else skipped++;
		}
		return { created, updated, skipped };
	});

	// Group notification settings
	let useGroupSmtp = $state(false);
	let settingsForm = $state({
		notification_email_from: '',
		notification_from_name: '',
		smtp_host: '',
		smtp_port: 587,
		smtp_tls: 'starttls',
		smtp_user: '',
		smtp_key: ''
	});
	let smtpTesting = $state(false);

	// Reset the SMTP form fields from stored group settings.
	function syncSmtpForm(gs: GroupSettings) {
		settingsForm.notification_email_from = gs.notification_email_from ?? '';
		settingsForm.notification_from_name = gs.notification_from_name ?? '';
		settingsForm.smtp_host = gs.smtp_host ?? '';
		settingsForm.smtp_port = gs.smtp_port ?? 587;
		settingsForm.smtp_tls = gs.smtp_tls ?? 'starttls';
		settingsForm.smtp_user = gs.smtp_user ?? '';
		settingsForm.smtp_key = '';
		useGroupSmtp = !!gs.smtp_host;
	}

	let settingsMessage = $state('');
	let settingsError = $state('');

	// Broken article links (manager only)
	// svelte-ignore state_referenced_locally
	let brokenLinks = $state<BrokenArticleLink[]>(data.brokenLinks ?? []);
	let checkingLinks = $state(false);
	let linkCheckMessage = $state('');
	let linkCheckError = $state('');
	let hasActiveFailures = $derived(brokenLinks.some((l) => !l.acknowledged));

	async function checkArticleLinks() {
		checkingLinks = true;
		linkCheckMessage = '';
		linkCheckError = '';
		try {
			const result = await api.checkArticleLinks();
			brokenLinks = await api.listBrokenArticleLinks();
			linkCheckMessage = result.truncated
				? m.page_profile_links_checked_partial({ checked: String(result.checked), total: String(result.total), broken: String(result.broken) })
				: m.page_profile_links_checked({ checked: String(result.checked), broken: String(result.broken) });
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
		checkingLinks = false;
	}

	async function markLinkWorking(id: string) {
		try {
			await api.acknowledgeBrokenArticleLink(id);
			brokenLinks = brokenLinks.map((l) => l.id === id ? { ...l, acknowledged: true } : l);
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
	}

	async function undoLinkWorking(id: string) {
		try {
			await api.unacknowledgeBrokenArticleLink(id);
			brokenLinks = brokenLinks.map((l) => l.id === id ? { ...l, acknowledged: false } : l);
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
	}

	// Permission settings
	let permissionConfig = $derived([
		{ key: 'image_upload_role', label: m.page_profile_perm_upload_images(), min: 'view' },
		{ key: 'article_edit_role', label: m.page_profile_perm_edit_articles(), min: 'book' },
		{ key: 'issue_resolve_role', label: m.page_profile_perm_manage_issues(), min: 'book' },
		{ key: 'manager_notes_role', label: m.page_profile_perm_internal_notes(), min: 'trusted' },
		{ key: 'personal_booking_role', label: m.page_profile_perm_personal_booking(), min: 'view' },
		{ key: 'package_manage_role', label: m.package_manage_role_label(), min: 'book' },
	] as const);
	let defaultAccessConfig = $derived([
		{ key: 'default_access_unknown', label: m.page_profile_default_unknown() },
		{ key: 'default_access_troop', label: m.page_profile_default_new_troops() },
		{ key: 'default_access_role', label: m.page_profile_default_new_roles() },
	] as const);
	let permForm = $state<Record<string, string>>({});
	let permSaving = $state(false);

	// Auto-archive timeouts (0 disables). Own section/save button, not folded into permForm,
	// since 0 is a meaningful value here and these are numbers rather than access-level strings.
	let draftArchiveDays = $state(3);
	let rejectedArchiveDays = $state(7);
	let archiveSaving = $state(false);
	let archiveMessage = $state('');
	let archiveError = $state(false);
	$effect(() => {
		if (data.groupSettings) {
			draftArchiveDays = data.groupSettings.draft_archive_days ?? 3;
			rejectedArchiveDays = data.groupSettings.rejected_archive_days ?? 7;
		}
	});

	async function saveArchiveSettings() {
		archiveSaving = true;
		archiveMessage = '';
		archiveError = false;
		try {
			groupSettings = await api.updateGroupSettings({
				draft_archive_days: draftArchiveDays,
				rejected_archive_days: rejectedArchiveDays,
			});
			flash((v) => archiveMessage = v, m.common_saved());
		} catch(e: any) {
			archiveError = true;
			archiveMessage = m.page_profile_error_prefix() + translateError(e);
		}
		archiveSaving = false;
	}
	let permMessage = $state('');
	let permError = $state(false);

	$effect(() => {
		if (data.groupSettings) {
			const gs = data.groupSettings;
			permForm = {
				booking_role: gs.booking_role ?? 'book',
				image_upload_role: gs.image_upload_role ?? 'book',
				article_edit_role: gs.article_edit_role ?? 'manager',
				issue_resolve_role: gs.issue_resolve_role ?? 'manager',
				manager_notes_role: gs.manager_notes_role ?? 'manager',
				personal_booking_role: gs.personal_booking_role ?? 'book',
				package_manage_role: gs.package_manage_role ?? 'trusted',
				default_access_unknown: gs.default_access_unknown ?? 'view',
				default_access_troop: gs.default_access_troop ?? 'book',
				default_access_role: gs.default_access_role ?? 'book',
				default_approval_level: gs.default_approval_level ?? 'none',
			};
		}
	});

	async function savePermissions() {
		permSaving = true;
		permMessage = '';
		permError = false;
		try {
			await api.updateGroupSettings(permForm as any);
			permMessage = m.common_saved();
			setTimeout(() => permMessage = '', 3000);
		} catch (e: any) {
			permError = true;
			permMessage = m.page_profile_error_prefix() + translateError(e);
		}
		permSaving = false;
	}

	function allowedLevels(min: string): string[] {
		const all = ['view', 'book', 'trusted', 'manager'];
		const idx = all.indexOf(min);
		return idx >= 0 ? all.slice(idx) : all;
	}

	function flash(setter: (v: string) => void, msg: string) {
		setter(msg);
		setTimeout(() => setter(''), 4000);
	}

	// --- Group logo ---
	let logoUploading = $state(false);
	let logoError = $state('');

	async function handleLogoSelect(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		logoUploading = true;
		logoError = '';
		try {
			const result = await api.uploadGroupLogo(file);
			if (groupSettings) groupSettings = { ...groupSettings, logo_url: result.logo_url };
		} catch (e: any) {
			logoError = translateError(e);
		}
		logoUploading = false;
	}

	async function removeLogo() {
		if (!confirm(m.page_profile_logo_delete_confirm())) return;
		logoUploading = true;
		logoError = '';
		try {
			await api.deleteGroupLogo();
			if (groupSettings) groupSettings = { ...groupSettings, logo_url: '' };
		} catch (e: any) {
			logoError = translateError(e);
		}
		logoUploading = false;
	}

	let logoSquareUploading = $state(false);
	let logoSquareError = $state('');

	async function handleLogoSquareSelect(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		logoSquareUploading = true;
		logoSquareError = '';
		try {
			const result = await api.uploadGroupLogoSquare(file);
			if (groupSettings) groupSettings = { ...groupSettings, logo_square_url: result.logo_square_url };
		} catch (e: any) {
			logoSquareError = translateError(e);
		}
		logoSquareUploading = false;
	}

	async function removeLogoSquare() {
		if (!confirm(m.page_profile_logo_square_delete_confirm())) return;
		logoSquareUploading = true;
		logoSquareError = '';
		try {
			await api.deleteGroupLogoSquare();
			if (groupSettings) groupSettings = { ...groupSettings, logo_square_url: '' };
		} catch (e: any) {
			logoSquareError = translateError(e);
		}
		logoSquareUploading = false;
	}

	// --- CSV export / import ---
	// Row-level import errors arrive as error keys, not human-readable text.
	const importErrorKeys = [
		'common_name_missing',
		'invalid_csv_row',
		'invalid_action',
		'invalid_requires_approval',
		'duplicate_article_id_required',
		'invalid_duplicate_article_id',
		'duplicate_not_found',
		'duplicate_mismatch',
		'individually_tracked_mismatch'
	];

	function importErrorText(code: string | undefined): string {
		if (code && importErrorKeys.includes(code)) {
			return msg(`page_profile_import_error_${code}`) ?? m.page_profile_import_error_generic();
		}
		return m.page_profile_import_error_generic();
	}

	function importFieldLabel(field: string): string {
		return msg(`page_profile_import_field_${field}`) ?? field;
	}

	function describeImportError(e: unknown): string {
		if (e instanceof ApiError) {
			const rowNumber = Number(e.body?.row_number);
			if (Number.isFinite(rowNumber) && rowNumber > 0) {
				return m.page_profile_import_error_row({ row: String(rowNumber), error: importErrorText(e.message) });
			}
			return importErrorText(e.message);
		}
		return m.page_profile_import_error_generic();
	}

	function resetImportPreview() {
		importPreview = null;
		importActions = {};
		importBulkAction = 'skip';
		importError = '';
		importResult = null;
	}

	function setImportAction(rowNumber: number, action: ImportAction) {
		importActions = { ...importActions, [rowNumber]: action };
	}

	function setAllImportActions(action: ImportAction) {
		importBulkAction = action;
		const next: Record<number, ImportAction> = {};
		for (const row of importDuplicateRows) next[row.row_number] = action;
		importActions = next;
	}

	async function exportArticlesCsv() {
		exportLoading = true;
		exportError = '';
		try {
			downloadBlob('articles-export.csv', await api.exportArticlesCsv());
		} catch {
			exportError = m.page_profile_import_export_failed();
		}
		exportLoading = false;
	}

	function handleImportFileSelect(e: Event) {
		const input = e.target as HTMLInputElement;
		importFile = input.files?.[0] ?? null;
		// Clear so choosing the same file again (e.g. after fixing errors) still fires change.
		input.value = '';
		resetImportPreview();
	}

	async function runPreviewImport() {
		if (!importFile) return;
		importPreviewing = true;
		importError = '';
		importResult = null;
		try {
			const preview = await api.previewArticleImport(importFile);
			importPreview = preview;
			// Every duplicate starts as skip - the safe default.
			const actions: Record<number, ImportAction> = {};
			for (const row of preview.rows) {
				if (row.status === 'duplicate') actions[row.row_number] = 'skip';
			}
			importActions = actions;
			importBulkAction = 'skip';
		} catch (e) {
			importPreview = null;
			importActions = {};
			importError = describeImportError(e);
		}
		importPreviewing = false;
	}

	async function confirmImport() {
		if (!importPreview) return;
		importConfirming = true;
		importError = '';
		importResult = null;
		try {
			// Error rows are reported in the preview, not sent - they need a fix in the file.
			const rows = importPreview.rows
				.filter((row) => row.status !== 'error')
				.map((row) => {
					if (row.status === 'new') {
						return { row_number: row.row_number, action: 'create' as ImportAction, fields: row.fields };
					}
					const action = importActions[row.row_number] ?? 'skip';
					return {
						row_number: row.row_number,
						action,
						fields: row.fields,
						...(action === 'update' ? { duplicate_article_id: row.duplicate?.article_id ?? null } : {})
					};
				});
			importResult = await api.confirmArticleImport(rows);
			importPreview = null;
			importActions = {};
			importBulkAction = 'skip';
			importFile = null;
		} catch (e) {
			importError = describeImportError(e);
		}
		importConfirming = false;
	}

	// --- Notification preferences ---
	type EventRow = { key: string; label: () => string; locked?: boolean };

	// Broadcast (team/role) events for the group defaults table — personal events excluded.
	const allBookingEvents: EventRow[] = [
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
	const allIssueEvents: EventRow[] = [
		{ key: 'issue_created', label: m.notif_issue_created },
		{ key: 'issue_resolved', label: m.notif_issue_resolved },
		{ key: 'issue_commented', label: m.notif_issue_commented },
	];

	// Personal events: user is the named subject — simple on/off toggle.
	const personalEvents: EventRow[] = [
		{ key: 'booking_rejected', label: m.notif_booking_rejected },
		{ key: 'issue_assigned_to_me', label: m.notif_issue_assigned_to_me, locked: true },
	];

	// Team/role events: user notified as a team or role member — three-column radio.
	// Manager-only rows are hidden for non-managers.
	const teamEvents: EventRow[] = [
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
	const managerOnlyKeys = new Set(['booking_needs_approval', 'booking_submitted_no_approval', 'booking_any_created', 'issue_created', 'issue_resolved', 'issue_commented']);

	let notifPrefs = $state<NotificationPrefs | null>(null);
	$effect(() => { notifPrefs = data.notificationPrefs; });

	let notifEmailOverride = $state(false);
	let notifEmailInput = $state('');
	let notifEmailSaving = $state(false);
	let notifEmailMessage = $state<'sent' | 'cleared' | 'error' | null>(null);
	$effect(() => {
		const override = data.user?.notification_email ?? null;
		notifEmailOverride = override !== null;
		notifEmailInput = override ?? '';
	});

	// channels from group settings, fallback to ['email']
	let notifChannels = $derived(data.groupSettings?.notification_channels ?? ['email']);

	function notifEnabled(key: string, _ch: string): boolean {
		return (notifPrefs?.[key]?.policy ?? 'always') !== 'never';
	}

	// Three-column radio for team/role events. The middle button ("Föredra gemensam")
	// is the default: no own choice, follow what the team or role has set (usually a
	// shared notice, personal email only without a shared channel). "Alltid" and
	// "Aldrig" change only the personal email; shared notices are not affected.
	// A stored if_no_broadcast is shown as the middle button too.
	function teamEventRadio(key: string): 'always' | 'follow' | 'never' {
		const pref = notifPrefs?.[key];
		if (pref?.source !== 'user' || pref.policy === 'if_no_broadcast') return 'follow';
		return pref.policy;
	}

	// The team/role rows are collapsed until asked for: most keep the default.
	let teamNotifsOpen = $state(false);
	let visibleTeamEvents = $derived(teamEvents.filter((r) => !managerOnlyKeys.has(r.key) || mgr));
	let teamOverrides = $derived(visibleTeamEvents.filter((r) => teamEventRadio(r.key) !== 'follow').length);

	async function saveNotifEmail() {
		notifEmailSaving = true;
		notifEmailMessage = null;
		try {
			const email = notifEmailOverride ? notifEmailInput.trim() : null;
			const result = await api.setNotificationEmail(email);
			notifEmailMessage = result.cleared ? 'cleared' : 'sent';
		} catch {
			notifEmailMessage = 'error';
		} finally {
			notifEmailSaving = false;
		}
	}

	async function toggleNotif(key: string, _ch: string, value: boolean) {
		try {
			await api.updateNotificationPrefs({ [key]: { personal_email_policy: value ? 'always' : 'never' } });
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ }
	}

	async function setTeamEventRadio(key: string, value: 'always' | 'follow' | 'never') {
		try {
			// null removes the override, so the team, group or system default applies.
			await api.updateNotificationPrefs({
				[key]: value === 'follow' ? null : { personal_email_policy: value }
			});
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ }
	}

	let notifRestoring = $state(false);
	async function restoreNotifDefaults() {
		notifRestoring = true;
		try {
			await api.resetNotificationPrefs();
			const result = await api.getNotificationPrefs();
			notifPrefs = result.prefs;
		} catch { /* ignore */ } finally {
			notifRestoring = false;
		}
	}

	// --- Teams tab state ---
	let selectedUserTeamId = $state<string | null>(null);
	let userTeamSettings = $state<TeamNotifSettings | null>(null);
	let userTeamSettingsLoading = $state(false);
	let userTeamSettingsError = $state('');
	let userTeamNameEdit = $state('');
	let userTeamNameSaving = $state(false);
	let userTeamNameMessage = $state('');
	let userTeamNotifSaving = $state(false);

	function switchToTeamsTab() {
		tab = 'teams';
		if (!selectedUserTeamId && roleTeams.length > 0) {
			const first = roleTeams[0];
			selectUserTeam(first.team_id, first.team_name);
		}
	}

	async function selectUserTeam(teamId: string, teamName: string) {
		selectedUserTeamId = teamId;
		userTeamNameEdit = teamName;
		userTeamSettings = null;
		userTeamSettingsError = '';
		userTeamSettingsLoading = true;
		memberEmailEditing = false;
		memberEmailPending = '';
		memberGchatEditing = false;
		memberGchatPending = '';
		memberGchatStatus = null;
		memberGchatError = '';
		memberGchatLoaded = false;
		memberGchatConfigured = false;
		memberGchatSpaces = [];
		try {
			userTeamSettings = await api.getTeamNotificationSettings(teamId);
			if (groupSettings?.gchat_configured && !memberGchatLoaded) {
				try {
					memberGchatSpaces = await api.listGchatSpaces();
					memberGchatConfigured = true;
				} catch { /* gchat not accessible */ }
				memberGchatLoaded = true;
			}
		} catch {
			userTeamSettingsError = 'Kunde inte ladda avdelningsinställningar.';
		} finally {
			userTeamSettingsLoading = false;
		}
	}

	async function saveUserTeamName() {
		if (!selectedUserTeamId || !userTeamNameEdit.trim()) return;
		userTeamNameSaving = true;
		userTeamNameMessage = '';
		try {
			await api.updateTeamName(selectedUserTeamId, userTeamNameEdit.trim());
			userTeamNameMessage = 'Sparat!';
			setTimeout(() => userTeamNameMessage = '', 3000);
		} catch (e) {
			userTeamNameMessage = translateError(e);
		} finally {
			userTeamNameSaving = false;
		}
	}

	async function saveUserTeamNotifSettings(patch: Parameters<typeof api.updateTeamNotificationSettings>[1]) {
		if (!selectedUserTeamId) return;
		userTeamNotifSaving = true;
		try {
			await api.updateTeamNotificationSettings(selectedUserTeamId, patch);
			userTeamSettings = await api.getTeamNotificationSettings(selectedUserTeamId);
		} catch { /* ignore */ } finally {
			userTeamNotifSaving = false;
		}
	}

	let memberEmailEditing = $state(false);
	let memberEmailPending = $state('');
	let memberEmailSaving = $state(false);

	let memberGchatSpaces = $state<import('#lib/api/client.ts').GChatSpace[]>([]);
	let memberGchatLoaded = $state(false);
	let memberGchatConfigured = $state(false);
	let memberGchatEditing = $state(false);
	let memberGchatPending = $state('');
	let memberGchatSaving = $state(false);
	let memberGchatStatus = $state<'success' | 'error' | null>(null);
	let memberGchatError = $state('');

	async function openMemberGchatEditor(initialPending = '') {
		memberGchatEditing = true;
		memberGchatPending = initialPending;
		memberGchatStatus = null;
		memberGchatError = '';
		if (memberGchatLoaded) return;
		try {
			memberGchatSpaces = await api.listGchatSpaces();
			memberGchatConfigured = true;
		} catch { /* gchat not configured for this group */ }
		memberGchatLoaded = true;
	}

	async function linkMemberGchatSpace() {
		if (!selectedUserTeamId) return;
		memberGchatSaving = true;
		memberGchatStatus = null;
		memberGchatError = '';
		try {
			if (memberGchatPending) {
				await api.setTeamGchatSpace(selectedUserTeamId, memberGchatPending);
			} else {
				await api.clearTeamGchatSpace(selectedUserTeamId);
			}
			userTeamSettings = await api.getTeamNotificationSettings(selectedUserTeamId);
			memberGchatStatus = 'success';
			memberGchatPending = '';
			memberGchatEditing = false;
		} catch (e) {
			memberGchatStatus = 'error';
			memberGchatError = e instanceof Error ? e.message : String(e);
		} finally {
			memberGchatSaving = false;
		}
	}

	// Team broadcast-channel events: shown in the team tab for broadcast toggles.
	// Visibility is per access_level: all teams see booking events; manager teams also see manager events.
	function teamTabEvents(accessLevel: string): EventRow[] {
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

	// --- GChat group settings state ---
	let gchatKeyJson = $state('');
	let gchatAdminEmail = $state('');
	let gchatConnecting = $state(false);
	let gchatError = $state('');
	let gchatSpaces = $state<import('#lib/api/client.ts').GChatSpace[]>([]);
	let gchatTeamMapperOpen = $state(false);
	let gchatTeams = $state<{ id: string; name: string; gchat_space_id: string }[]>([]);
	let gchatTeamSaving = $state<Record<string, boolean>>({});
	let gchatTeamPending = $state<Record<string, string>>({});
	let gchatTeamStatus = $state<Record<string, 'success' | 'error'>>({});
	let gchatTeamError = $state<Record<string, string>>({});

	async function connectGChat() {
		gchatConnecting = true;
		gchatError = '';
		try {
			const result = await api.uploadGchatKey(gchatKeyJson, gchatAdminEmail);
			gchatSpaces = result.spaces;
			gchatKeyJson = '';
			gchatAdminEmail = '';
			groupSettings = await api.getGroupSettings();
		} catch (e) {
			const detail = (e as { message?: string })?.message;
			gchatError = detail ? `${m.page_profile_gchat_error_connect()} (${detail})` : m.page_profile_gchat_error_connect();
		} finally {
			gchatConnecting = false;
		}
	}

	async function disconnectGChat() {
		if (!confirm(m.page_profile_gchat_disconnect_confirm())) return;
		try {
			await api.deleteGchatKey();
			groupSettings = await api.getGroupSettings();
			gchatSpaces = [];
			gchatTeamMapperOpen = false;
		} catch { /* ignore */ }
	}

	async function loadGchatSpaces() {
		try {
			gchatSpaces = await api.listGchatSpaces();
		} catch { /* ignore */ }
	}

	async function loadGchatTeams() {
		try {
			const teams = await api.listTeams();
			gchatTeams = teams.map((t) => ({
				id: t.id,
				name: t.name,
				gchat_space_id: t.gchat_space_id ?? ''
			}));
		} catch (e) { console.error('loadGchatTeams failed', e); }
	}

	async function linkGchatTeamSpace(teamId: string) {
		const spaceId = gchatTeamPending[teamId] ?? gchatTeams.find((t) => t.id === teamId)?.gchat_space_id ?? '';
		gchatTeamSaving = { ...gchatTeamSaving, [teamId]: true };
		gchatTeamStatus = { ...gchatTeamStatus, [teamId]: undefined as any };
		gchatTeamError = { ...gchatTeamError, [teamId]: '' };
		try {
			if (spaceId) {
				await api.setTeamGchatSpace(teamId, spaceId);
			} else {
				await api.clearTeamGchatSpace(teamId);
			}
			await loadGchatTeams();
			gchatTeamStatus = { ...gchatTeamStatus, [teamId]: 'success' };
		} catch (e) {
			gchatTeamStatus = { ...gchatTeamStatus, [teamId]: 'error' };
			gchatTeamError = { ...gchatTeamError, [teamId]: e instanceof Error ? e.message : String(e) };
		} finally {
			gchatTeamSaving = { ...gchatTeamSaving, [teamId]: false };
		}
	}

	$effect(() => {
		if (mgr && groupSettings?.gchat_configured && gchatTeamMapperOpen && gchatTeams.length === 0) {
			loadGchatSpaces();
			loadGchatTeams();
		}
	});

	// --- User language preference ---
	let userLanguage = $state<string>('sv');
	$effect(() => { userLanguage = data.user?.language ?? 'sv'; });
	let languageSaving = $state(false);
	let languageMessage = $state('');

	// --- Account removal ---
	let removeConfirming = $state(false);
	let removing = $state(false);
	let removeError = $state('');

	let signoutForm = $state<HTMLFormElement | undefined>();

	async function removeAccount() {
		removing = true;
		removeError = '';
		try {
			await api.removeAccount();
			signoutForm?.submit();
		} catch (e: any) {
			removeError = m.page_profile_remove_error();
			removing = false;
		}
	}

	async function saveLanguage() {
		languageSaving = true;
		languageMessage = '';
		try {
			await api.updateLanguage(userLanguage);
			// Set cookie immediately client-side so the next page load activates the language in one step.
			document.cookie = `paraglide_lang=${userLanguage}; path=/; max-age=${60 * 60 * 24 * 365}; samesite=lax`;
			location.reload();
		} catch (e: any) {
			languageMessage = m.page_profile_error_prefix() + translateError(e);
			languageSaving = false;
		}
	}

	// --- Group language preference ---
	let groupLanguage = $state<string>('sv');
	let groupLanguageMessage = $state('');
	$effect(() => {
		if (data.groupSettings) groupLanguage = data.groupSettings.default_language ?? 'sv';
	});

	async function saveGroupLanguage() {
		try {
			groupSettings = await api.updateGroupSettings({ default_language: groupLanguage });
			flash((v) => groupLanguageMessage = v, m.common_saved());
		} catch(e: any) {
			groupLanguageMessage = m.page_profile_error_prefix() + translateError(e);
		}
	}

	// --- Group notification settings ---
	// Settings are only persisted when a test email is sent successfully:
	// the test endpoint saves the config, so a failed test leaves it untouched.
	async function applySmtpSettings() {
		smtpTesting = true;
		settingsMessage = '';
		settingsError = '';
		try {
			const payload: Parameters<typeof api.testSmtpSettings>[0] = {
				use_custom_smtp: useGroupSmtp,
				notification_email_from: useGroupSmtp ? settingsForm.notification_email_from : '',
				notification_from_name: useGroupSmtp ? settingsForm.notification_from_name : '',
				smtp_host: useGroupSmtp ? settingsForm.smtp_host : '',
				smtp_port: useGroupSmtp ? settingsForm.smtp_port : 587,
				smtp_tls: useGroupSmtp ? settingsForm.smtp_tls : 'starttls',
				smtp_user: useGroupSmtp ? settingsForm.smtp_user : '',
			};
			// A typed password replaces the stored one; otherwise the field is omitted
			// so the existing password is kept.
			if (settingsForm.smtp_key) {
				payload.smtp_key = settingsForm.smtp_key;
			}
			const updated = await api.testSmtpSettings(payload);
			groupSettings = updated;
			// Reset the form to the saved config (the test endpoint persists it on success).
			syncSmtpForm(updated);
			flash((v) => settingsMessage = v, m.page_profile_smtp_test_saved());
		} catch (e) {
			if (e instanceof ApiError && e.statusCode === 502) {
				settingsError = m.page_profile_smtp_test_failed({ error: e.message });
			} else {
				settingsError = translateError(e);
			}
		} finally {
			smtpTesting = false;
		}
	}

	// --- Group notification defaults ---
	let groupNotifDefaults = $state<Record<string, PerEventPrefs>>({});
	let groupSysDefaults = $state<Record<string, PerEventPrefs>>({});
	let groupDefaultGruppkanalChannels = $state<string[]>([]);
	let groupNotifDefaultsMessage = $state('');
	let groupNotifDefaultsError = $state(false);

	async function loadGroupNotifDefaults() {
		try {
			const result = await api.getGroupNotificationDefaults();
			groupNotifDefaults = result.defaults ?? {};
			groupSysDefaults = result.system_defaults ?? {};
			groupDefaultGruppkanalChannels = result.default_gruppkanal_channels ?? [];
		} catch {}
	}

	$effect(() => {
		if (mgr) loadGroupNotifDefaults();
	});

	async function saveGroupDefaults(patch: Partial<{ defaults: Record<string, PerEventPrefs>; default_gruppkanal_channels: string[] }>) {
		const payload = {
			defaults: patch.defaults ?? groupNotifDefaults,
			default_gruppkanal_channels: patch.default_gruppkanal_channels ?? groupDefaultGruppkanalChannels,
		};
		try {
			await api.updateGroupNotificationDefaults(payload);
			groupNotifDefaults = payload.defaults;
			groupDefaultGruppkanalChannels = payload.default_gruppkanal_channels;
			groupNotifDefaultsError = false;
			flash((v) => groupNotifDefaultsMessage = v, m.common_saved());
		} catch(e: any) {
			groupNotifDefaultsError = true;
			groupNotifDefaultsMessage = m.page_profile_error_prefix() + translateError(e);
		}
	}

	let forceDefaultsRunning = $state(false);
	async function forceNotificationDefaults() {
		if (!confirm(m.page_profile_notif_force_defaults_confirm_v2())) return;
		forceDefaultsRunning = true;
		try {
			const result = await api.forceGroupNotificationDefaults();

			flash((v) => groupNotifDefaultsMessage = v, m.page_profile_notif_force_defaults_done_v2({
				user_count: String(result.reset_user_count),
				team_count: String(result.reset_team_count)
			}));

			groupNotifDefaultsError = false;
		} catch (e: any) {
			groupNotifDefaultsError = true;
			groupNotifDefaultsMessage = m.page_profile_error_prefix() + translateError(e);
		} finally {
			forceDefaultsRunning = false;
		}
	}

	// --- Team notification settings ---
	let teamNotifSettings = $state<TeamNotifSettings | null>(null);
	let teamNotifSaving = $state(false);
	let teamNotifMessage = $state('');
	let teamNotifError = $state(false);

	$effect(() => {
		if (selectedTeamId && mgr) {
			teamNotifSettings = null;

			api.getTeamNotificationSettings(selectedTeamId).then((s) => {
				teamNotifSettings = s;
			}).catch(() => {});
		} else {
			teamNotifSettings = null;
		}
	});

	async function saveTeamNotifSettings(patch: Partial<Pick<TeamNotifSettings, 'notification_email' | 'notification_prefs' | 'gruppkanal_channels'>>) {
		if (!selectedTeamId) return;
		teamNotifSaving = true;
		try {
			await api.updateTeamNotificationSettings(selectedTeamId, patch);
			teamNotifSettings = { ...teamNotifSettings!, ...patch };
			teamNotifError = false;
			flash((v) => teamNotifMessage = v, m.common_saved());
		} catch(e: any) {
			teamNotifError = true;
			teamNotifMessage = m.page_profile_error_prefix() + translateError(e);
		} finally {
			teamNotifSaving = false;
		}
	}

	async function toggleTeamNotifPref(key: string, ch: string, value: boolean) {
		if (!teamNotifSettings) return;
		const updated = {
			...teamNotifSettings.notification_prefs,
			[key]: {
				...teamNotifSettings.notification_prefs[key] ?? {},
				[ch]: value
			}
		};
		await saveTeamNotifSettings({ notification_prefs: updated });
	}
</script>

{#if !user}
	<div class="max-w-5xl mx-auto px-4 py-8">
		<p class="text-neutral-500">{m.btn_loading()}</p>
	</div>
{:else}
	<div class="max-w-5xl mx-auto px-4 py-8">
		<h1 class="text-xl font-bold mb-1">{user.name}</h1>
		<p class="text-sm text-neutral-500 mb-4">{user.email}</p>

		<!-- Tabs -->
		<div class="flex gap-2 mb-6 border-b">
			<button
				onclick={() => tab = 'profile'}
			class="px-3 py-2 text-sm -mb-px {tab === 'profile' ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
			>{m.page_profile_tab_profile()}</button>
			{#if roleTeams.length > 0}
				<button
					onclick={() => switchToTeamsTab()}
				class="px-3 py-2 text-sm -mb-px {tab === 'teams' ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.page_profile_tab_teams()}</button>
			{/if}
			{#if mgr}
				<button
					onclick={() => tab = 'group'}
				class="px-3 py-2 text-sm -mb-px {tab === 'group' ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.page_profile_tab_group()}</button>
			{/if}
			{#if canPackages}
				<button
					onclick={() => tab = 'packages'}
				class="px-3 py-2 text-sm -mb-px {tab === 'packages' ? 'border-b-2 border-blue-700 font-medium text-blue-700' : 'text-neutral-500'}"
				>{m.package_tab()}</button>
			{/if}
		</div>

		<!-- Profile tab -->
		{#if tab === 'profile'}
			<section class="mb-6 border rounded-lg p-4">
				<h2 class="font-medium mb-3">{m.page_profile_permissions_heading()}</h2>

				{#if user.teams?.length === 0}
					<p class="text-sm text-neutral-500">{m.page_profile_no_teams()}</p>
				{:else}
					<div class="space-y-3">
						{#each Object.entries(teamsByAccess) as [level, teams]}
							<div class="bg-neutral-50 rounded-lg px-4 py-3">
								<div class="font-medium text-sm">{msg(`team_access_${level}`) ?? level}</div>
								<div class="text-xs text-neutral-500 mb-2">{msg(`team_access_${level}_description`) ?? ''}</div>
								<div class="flex flex-wrap gap-2">
									{#each teams as team}
									<span class="text-xs bg-white text-neutral-700 px-2 py-1 rounded shadow-sm">
											{team.team_name}

											<span class="text-neutral-400">
												{team.team_type === 'troop' ? m.team_type_troop() : m.team_type_role()}{team.member_only ? ` · ${m.team_member_scout()}` : ''}
											</span>
										</span>
									{/each}
								</div>
							</div>
						{/each}
					</div>
				{/if}
			</section>

			{#if (user?.groups?.length ?? 0) > 1}
				<section class="mb-6 border rounded-lg p-4">
					<h2 class="font-medium mb-3">{m.user_info_card_groups_heading()}</h2>
					<ul class="space-y-1">
						{#each user!.groups as group}
							<li>
								<button
									type="button"
									disabled={group.id === user!.group_id}
									onclick={() => switchGroup(group.id)}
									class="w-full flex items-center justify-between gap-2 rounded px-2 py-1 text-sm text-left {group.id === user!.group_id ? 'bg-blue-50 font-medium' : 'hover:bg-neutral-50'}"
								>
								<span>{group.name} <span class="text-neutral-400 text-xs">{orgTypeLabel(group.type)}</span></span>
									{#if group.id === user!.group_id}
										<span class="text-neutral-500 text-xs">{m.user_info_card_current_group_badge()}</span>
									{/if}
								</button>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="mb-6 border rounded-lg p-4">
				<h2 class="font-medium mb-3">{m.page_profile_settings_heading()}</h2>
				<div class="flex items-center gap-3">
				<label class="text-sm text-neutral-700" for="user-language">{m.page_profile_language_label()}</label>
				<select id="user-language" bind:value={userLanguage} class="border rounded px-2 py-1 text-sm">
					<option value="sv">Svenska{groupLanguage !== 'sv' ? '' : ` ${m.page_profile_language_group_default()}`}</option>
					<option value="en">English{groupLanguage !== 'en' ? '' : ` ${m.page_profile_language_group_default()}`}</option>
					</select>
				<button onclick={saveLanguage} disabled={languageSaving} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
					{languageSaving ? m.btn_saving() : m.btn_save()}
				</button>
				{#if languageMessage}<span class="text-sm text-green-600">{languageMessage}</span>{/if}
				</div>
				<p class="text-xs text-neutral-400 mt-2">{m.page_profile_language_hint()}</p>
			</section>

			<!-- Notification preferences -->
			{#if notifPrefs}
				<section class="mb-6 border rounded-lg p-4">
					<h2 class="font-medium mb-4">{m.page_profile_notifs_heading()}</h2>

					<!-- Notification email override -->
					<DemoLock demo={data.demo}>
					<div class="mb-5 pb-5 border-b border-neutral-100">
						<p class="text-sm text-neutral-600 mb-1">
							<span class="font-medium">{m.page_profile_notifs_email_label()}:</span>
							<span class="ml-1 text-neutral-500">{data.user?.email}</span>
						</p>
				<label class="flex items-center gap-2 text-sm text-neutral-700 mb-2 cursor-pointer">
					<input type="checkbox" bind:checked={notifEmailOverride} onchange={() => { notifEmailMessage = null; if (!notifEmailOverride) notifEmailInput = ''; }} class="h-4 w-4 accent-blue-700" />
							{m.page_profile_notifs_email_override_checkbox()}
						</label>
						{#if notifEmailOverride}
							<div class="flex items-center gap-2 mt-1">
								<input
									type="email"
									bind:value={notifEmailInput}
									class="border rounded px-2 py-1 text-sm w-64"
									placeholder="din@epost.se"
								/>
					<button onclick={saveNotifEmail} disabled={notifEmailSaving || !notifEmailInput.trim()} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
						{notifEmailSaving ? m.page_profile_notifs_email_saving() : m.page_profile_notifs_email_save_btn()}
								</button>
							</div>
						{:else if notifEmailOverride === false && notifEmailMessage === null}
							<!-- nothing when unchecked and no message -->
						{/if}
						{#if !notifEmailOverride && data.user?.notification_email}
				<button onclick={saveNotifEmail} disabled={notifEmailSaving} class="text-xs text-neutral-500 hover:underline mt-1">
					{notifEmailSaving ? m.page_profile_notifs_email_saving() : '↩ ' + m.page_profile_notifs_email_cleared()}
							</button>
						{/if}
						{#if notifEmailMessage === 'sent'}
							<p class="text-sm text-green-700 mt-1">{m.page_profile_notifs_email_sent()}</p>
						{:else if notifEmailMessage === 'cleared'}
							<p class="text-sm text-green-700 mt-1">{m.page_profile_notifs_email_cleared()}</p>
						{:else if notifEmailMessage === 'error'}
							<p class="text-sm text-red-600 mt-1">{m.page_profile_notifs_email_error()}</p>
						{/if}
					</div>
					</DemoLock>
					<!-- Personal events: simple on/off -->
			<h3 class="text-sm font-semibold text-neutral-600 mb-2">{m.page_profile_notifs_personal_heading()}</h3>
					<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notifs_personal_help()}</p>
					<table class="w-full text-sm border-collapse mb-6">
						<thead>
							<tr>
						<th class="text-left pb-1 pr-3 font-normal text-xs text-neutral-400 w-full"></th>
						<th class="pb-1 px-3 font-normal text-xs text-neutral-400 whitespace-nowrap text-center">{m.page_profile_notifs_channel_email()}</th>
							</tr>
						</thead>
						<tbody>
							{#each personalEvents as row}
								{#if row.key !== 'issue_assigned_to_me' || canBeAssignedIssue}
									<tr class="border-t border-neutral-100">
										<td class="py-1.5 pr-3 w-full">
											<span>{row.label()}</span>
											{#if row.locked}
								<span class="text-xs text-neutral-400 ml-1" title={m.page_profile_notifs_assigned_locked()}>🔒</span>
											{/if}
										</td>
										<td class="py-1.5 px-3 text-center">
											{#if row.locked}
								<input type="checkbox" checked disabled class="h-4 w-4 accent-blue-700 opacity-50 cursor-not-allowed" />
											{:else}
												<input
													type="checkbox"
													checked={notifEnabled(row.key, 'email')}
													onchange={(e) => toggleNotif(row.key, 'email', e.currentTarget.checked)}
													class="h-4 w-4 accent-blue-700"
												/>
											{/if}
										</td>
									</tr>
								{/if}
							{/each}
						</tbody>
					</table>

					<!-- Team/role events: three-column radio -->
					<div class="flex items-center justify-between gap-3 mb-1">
						<h3 class="text-sm font-semibold text-neutral-600">{m.page_profile_notifs_team_heading()}</h3>
						<button
							type="button"
							onclick={() => (teamNotifsOpen = !teamNotifsOpen)}
							aria-expanded={teamNotifsOpen}
							aria-controls="team-notifs-panel"
							class="shrink-0 text-xs text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5"
						>{m.page_profile_notifs_customize()} <span aria-hidden="true">{teamNotifsOpen ? '▴' : '▾'}</span></button>
					</div>
					<p class="text-xs text-neutral-500">
						{#if teamOverrides === 0}
							{m.page_profile_notifs_team_summary_default()}
						{:else if teamOverrides === 1}
							{m.page_profile_notifs_team_summary_own_one({ count: String(teamOverrides) })}
						{:else}
							{m.page_profile_notifs_team_summary_own_many({ count: String(teamOverrides) })}
						{/if}
					</p>
					<div id="team-notifs-panel" class="mt-3" hidden={!teamNotifsOpen}>
						<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notifs_team_help()}</p>
						<div>
							{#each visibleTeamEvents as row}
								<div class="border-t border-neutral-100 py-2 flex flex-col sm:flex-row sm:items-center gap-1.5 sm:gap-0">
									<span class="text-sm flex-1 pr-3">{row.label()}</span>
									<div class="flex gap-1">
										{#each [
											['always', m.page_profile_notifs_always_short()],
											['follow', m.page_profile_notifs_follow_short()],
											['never', m.page_profile_notifs_no_email_short()],
										] as [val, label]}
											<button
												type="button"
												aria-pressed={teamEventRadio(row.key) === val}
												onclick={() => setTeamEventRadio(row.key, val as 'always' | 'follow' | 'never')}
												class="px-2 py-0.5 text-xs rounded border whitespace-nowrap {teamEventRadio(row.key) === val ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
											>{label}</button>
										{/each}
									</div>
								</div>
							{/each}
						</div>
						<div class="mt-3 flex flex-wrap items-center justify-between gap-3">
							{#if teamOverrides > 0}
								<button type="button" onclick={restoreNotifDefaults} disabled={notifRestoring} class="text-sm text-neutral-500 underline disabled:opacity-50">
									{m.page_profile_notifs_restore()}
								</button>
							{/if}
							{#if roleTeams.length > 0}
								<button type="button" onclick={() => switchToTeamsTab()} class="text-xs text-blue-700 underline">{m.page_profile_notifs_manage_teams_link()}</button>
							{/if}
						</div>
					</div>
				</section>
			{/if}

			<section class="mb-6 border rounded-lg p-4">
				<h2 class="font-medium mb-3">{m.page_profile_images_heading()}</h2>

				{#if !myImagesLoaded}
					<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
				{:else if myImages.length === 0}
					<p class="text-sm text-neutral-500">{m.page_profile_images_empty()}</p>
				{:else}
			<p class="text-xs text-neutral-400 mb-2">{myImages.length} {myImages.length === 1 ? m.page_profile_image_singular() : m.page_profile_image_plural()}</p>
					{#if editingMyImage}
				<div class="border rounded-lg p-4 bg-white space-y-3 mb-4">
							<div class="flex items-start gap-4">
						<img src="/api/v1/images/{editingMyImage.file_id}_thumb.webp" alt={editingMyImage.title} class="h-32 rounded object-contain shrink-0" />
								<div class="flex-1 space-y-3 min-w-0">
									<label class="block">
										<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_image_title_label()}</span>
								<input type="text" bind:value={editMyTitle} class="border rounded px-2 py-1.5 text-sm w-full" />
									</label>
									<label class="block">
										<span class="text-sm text-neutral-600 block mb-1">{m.lbl_description()}</span>
								<textarea bind:value={editMyDescription} rows={2} class="border rounded px-2 py-1.5 text-sm w-full"></textarea>
									</label>
									<label class="block">
										<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_image_photographer_label()}</span>
								<input type="text" bind:value={editMyAttribution} class="border rounded px-2 py-1.5 text-sm w-full" />
									</label>
									<label class="flex items-center gap-2 text-sm">
										<input type="checkbox" bind:checked={editMyShared} />
										{m.page_profile_image_share_label()}
									</label>
								</div>
							</div>
							{#if editMyError}
								<p class="text-xs text-red-600">{editMyError}</p>
							{/if}
							<div class="flex gap-2">
						<button type="button" onclick={saveEditMyImage} disabled={editMySaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">{editMySaving ? m.btn_saving() : m.btn_save()}</button>
						<button type="button" onclick={() => editingMyImage = null} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
							</div>
						</div>
					{/if}
					<div class="flex flex-wrap gap-3">
						{#each myImages as img}
					<div class="border rounded overflow-hidden w-[calc(33.333%-0.5rem)]">
						<button type="button" onclick={() => openFullscreen(img)} class="w-full cursor-zoom-in">
									<img
										src="/api/v1/images/{img.file_id}_thumb.webp"
										alt={img.title || m.page_profile_image_no_title()}
										class="w-full h-[160px] rounded-t object-contain bg-neutral-50"
										loading="lazy"
									/>
								</button>
								<div class="px-2 py-1.5">
									<p class="text-xs font-medium truncate">{img.title || m.page_profile_image_no_title()}</p>
									{#if img.shared}
								<span class="text-[10px] bg-blue-100 text-blue-700 px-1 rounded">{m.page_profile_image_shared_badge()}</span>
									{/if}
									<div class="flex gap-1.5 mt-1">
								<button type="button" onclick={() => toggleImageDetail(img)} class="text-[11px] text-blue-700 border border-blue-200 bg-blue-50 rounded px-1.5 py-0.5 hover:bg-blue-100">
									{expandedImageId === img.id ? m.page_profile_btn_hide() : m.page_profile_btn_details()}
										</button>
								<button type="button" onclick={() => startEditMyImage(img)} class="text-[11px] text-blue-700 border border-blue-200 bg-blue-50 rounded px-1.5 py-0.5 hover:bg-blue-100">{m.btn_edit()}</button>
									</div>
								</div>

								{#if expandedImageId === img.id}
									<div class="border-t px-2 py-2 space-y-2 bg-neutral-50">

										{#if img.description}
											<p class="text-xs text-neutral-600">{img.description}</p>
										{/if}

										<p class="text-[10px] text-neutral-400">
									{img.format === 'landscape' ? m.page_profile_image_orientation_landscape() : img.format === 'portrait' ? m.page_profile_image_orientation_portrait() : m.page_profile_image_orientation_square()}
									· {new Date(img.created_at).toLocaleDateString('sv')}
										</p>

										{#if expandedArticles.length > 0 || expandedPackages.length > 0}
											<div>
												<span class="text-[10px] font-medium text-neutral-500">{m.page_profile_image_used_on()}</span>
												{#each expandedArticles as a}
											<a href="/articles/{a.article_id}" class="block text-[10px] text-blue-700 hover:underline">{a.commercial_name} — {a.location_name}</a>
												{/each}
												{#each expandedPackages as p, index (p.id ?? `hidden-${index}`)}
													<span class="block text-[10px] text-neutral-600">{p.name ? m.package_used_as_cover({ name: p.name }) : m.package_used_as_cover_hidden()}</span>
												{/each}
											</div>
										{:else}
											<p class="text-[10px] text-neutral-400">{m.page_profile_image_not_linked()}</p>
										{/if}

										{#if img.other_group_count > 0}
									<p class="text-[10px] text-neutral-400">{m.page_profile_image_other_groups({ count: String(img.other_group_count) })}</p>
										{/if}

								<button type="button" onclick={() => deleteMyImage(img)} disabled={deletingImageId !== null} class="text-[10px] text-red-600 hover:underline disabled:opacity-50">{m.page_profile_btn_delete_image()}</button>
									</div>
								{/if}
							</div>
						{/each}
					</div>
				{/if}
			</section>

			<form method="POST" action="/auth/signout" class="mt-4">
			<button type="submit" class="text-sm text-red-600 hover:underline">{m.page_profile_btn_logout()}</button>
			</form>

		<form method="POST" action="/auth/signout" bind:this={signoutForm} class="hidden"></form>

			<section class="mt-8 border border-red-200 rounded-lg p-4">
				<h2 class="font-medium mb-1 text-red-700">{m.page_profile_danger_zone_heading()}</h2>
			<p class="text-sm text-neutral-600 mb-3">
				{m.page_profile_danger_zone_description()}
			</p>
			<DemoLock demo={data.demo}>
			{#if removeError}<p class="text-sm text-red-600 mb-2">{removeError}</p>{/if}
				{#if !removeConfirming}
					<button
						type="button"
						onclick={() => removeConfirming = true}
						class="text-sm text-red-600 hover:underline"
					>{m.page_profile_btn_remove_account()}</button>
				{:else}
					<div class="flex items-center gap-3">
						<button
							type="button"
							onclick={removeAccount}
							disabled={removing}
							class="text-sm bg-red-600 text-white px-3 py-1 rounded disabled:opacity-50"
						>{m.page_profile_btn_remove_confirm()}</button>
						<button
							type="button"
							onclick={() => removeConfirming = false}
							class="text-sm text-neutral-500 hover:underline"
						>{m.btn_cancel()}</button>
					</div>
				{/if}
			</DemoLock>
			</section>

			<!-- Teams tab -->
		{:else if tab === 'teams'}
			{#if roleTeams.length === 0}
				<p class="text-sm text-neutral-500">{m.page_profile_teams_no_teams()}</p>
			{:else}
				<!-- Team picker -->
				<div class="flex flex-wrap gap-2 mb-6">
					{#each roleTeams as membership}
						<button
							onclick={() => selectUserTeam(membership.team_id, membership.team_name)}
						class="px-3 py-1.5 text-sm rounded-full border {selectedUserTeamId === membership.team_id ? 'bg-blue-700 text-white border-blue-700' : 'bg-white text-neutral-700 border-neutral-300 hover:border-blue-400'}"
						>
							{membership.team_name}
						<span class="ml-1 opacity-60 text-xs">{membership.team_type === 'troop' ? m.team_type_troop() : m.team_type_role()}</span>
						</button>
					{/each}
				</div>

				{#if selectedUserTeamId}
					{@const selectedMembership = roleTeams.find((t) => t.team_id === selectedUserTeamId)}

					<div class="border rounded-lg divide-y">
						<!-- Team name -->
						<div class="p-4">
							<label class="block" for="user-team-name">
							<span class="text-sm font-medium text-neutral-700 block mb-1">{m.page_profile_team_name_label()}</span>
							</label>
							<div class="flex gap-2 items-center">
								<input
									id="user-team-name"
									type="text"
									bind:value={userTeamNameEdit}
									class="border rounded px-2 py-1 text-sm w-full max-w-xs"
								/>
								<button
									onclick={saveUserTeamName}
									disabled={userTeamNameSaving}
									class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
							>{userTeamNameSaving ? m.btn_saving() : m.btn_save()}</button>
								{#if userTeamNameMessage}
									<span class="text-sm text-green-600">{userTeamNameMessage}</span>
								{/if}
							</div>
						</div>

						<!-- Notification settings -->
						<div class="p-4">
							<DemoLock demo={data.demo}>
							<div class="flex items-center justify-between mb-3">
								<h3 class="text-sm font-semibold text-neutral-700">{m.page_profile_teams_notif_heading()}</h3>
								<button
									onclick={() => saveUserTeamNotifSettings({ notification_prefs: {}, gruppkanal_channels: null })}
									class="text-xs text-neutral-400 hover:text-red-600"
								>{m.page_profile_teams_notif_reset()}</button>
							</div>

							{#if userTeamSettingsLoading}
								<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
							{:else if userTeamSettingsError}
								<p class="text-sm text-red-600">{userTeamSettingsError}</p>
							{:else if userTeamSettings}
								{@const effectiveGruppkanal = userTeamSettings.gruppkanal_channels ?? userTeamSettings.default_gruppkanal_channels}
								{@const hasGroupEmail = !!userTeamSettings.notification_email}
								{@const hasGChat = !!userTeamSettings.gchat_space_id}
								{@const availableChannels = [
									...hasGroupEmail ? ['email'] : [],
									...hasGChat ? ['gchat'] : []
								]}

								<!-- Gruppkanal composition -->
								<div class="mb-5">
									<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_gruppkanal_heading()}</h4>
									<p class="text-xs text-neutral-400 mb-3">{m.page_profile_teams_gruppkanal_help()}</p>

									{#if availableChannels.length === 0}
										<p class="text-sm text-neutral-400 italic">{m.page_profile_teams_gruppkanal_no_channels()}</p>
									{:else}
										{#each availableChannels as ch}
											{@const checked = effectiveGruppkanal.includes(ch)}
										<label class="flex items-center gap-2 mb-1 cursor-pointer">
												<input
													type="checkbox"
													checked={checked}
													onchange={(e) => {
														const current = userTeamSettings!.gruppkanal_channels ?? [...userTeamSettings!.default_gruppkanal_channels];
														const updated = e.currentTarget.checked ? [...current, ch] : current.filter((c) => c !== ch);

														saveUserTeamNotifSettings({ gruppkanal_channels: updated });
													}}
													class="h-4 w-4 accent-blue-700"
												/>
												<span class="text-sm text-neutral-700">
												{ch === 'email' ? m.page_profile_teams_gruppkanal_channel_email() : m.page_profile_teams_gruppkanal_channel_gchat()}
													{#if ch === 'email' && userTeamSettings.notification_email}
														<span class="text-neutral-400 text-xs ml-1">({userTeamSettings.notification_email})</span>
													{/if}
												</span>
											</label>
										{/each}
									{/if}
								</div>

								<!-- Per-event table: context-aware personal email toggle + Gruppkanal checkbox -->
								{@const tabEvents = teamTabEvents(selectedMembership?.access_level ?? 'book')}
								{@const showGruppkanalCol = effectiveGruppkanal.some((ch) => availableChannels.includes(ch))}
								<div class="mb-3">
									<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_notif_col_personal()}</h4>
								<p class="text-xs text-neutral-400">{showGruppkanalCol ? m.page_profile_teams_notif_per_event_desc_with_channel() : m.page_profile_teams_notif_per_event_desc_no_channel()}</p>
								</div>
								<table class="w-full text-sm border-collapse">
									<thead>
										<tr>
										<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
										<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_personal()}</th>
											{#if showGruppkanalCol}
											<th class="text-center py-1 px-3 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_gruppkanal()}</th>
											{/if}
										</tr>
									</thead>
									<tbody>
										{#each tabEvents as row}
											{@const ep = userTeamSettings.notification_prefs?.[row.key]}
											{@const policy = ep?.personal_email_policy ?? ''}
											{@const grEnabled = ep?.gruppkanal ?? null}
											<tr class="border-t border-neutral-100">
												<td class="py-2 pr-3">{row.label()}</td>
												<!-- Personal email: off → "never"; on without Gruppkanal → omit (default sends); on with Gruppkanal → "always" -->
												<td class="py-2 px-2 text-center">
													{#if row.key === 'booking_rejected'}
														<span class="text-neutral-400">–</span>
													{:else}
														<input
														type="checkbox"
														checked={showGruppkanalCol ? policy === 'always' : policy !== 'never'}
														onchange={(e) => {
															const prefs = { ...userTeamSettings!.notification_prefs };
															if (e.currentTarget.checked) {
																if (showGruppkanalCol) {
																	prefs[row.key] = { ...prefs[row.key] ?? {}, personal_email_policy: 'always' };
																} else {
																	const { personal_email_policy: _, ...rest } = prefs[row.key] ?? {};
																	prefs[row.key] = Object.keys(rest).length ? rest : undefined as any;
																}
															} else {
																if (showGruppkanalCol) {
																	const { personal_email_policy: _, ...rest } = prefs[row.key] ?? {};
																	prefs[row.key] = Object.keys(rest).length ? rest : undefined as any;
																} else {
																	prefs[row.key] = { ...prefs[row.key] ?? {}, personal_email_policy: 'never' };
																}
															}
															saveUserTeamNotifSettings({ notification_prefs: prefs });
														}}
														class="h-4 w-4 accent-blue-700"
													/>
													{/if}
												</td>
												<!-- Gruppkanal checkbox: only when channels available -->
												{#if showGruppkanalCol}
													<td class="py-2 px-3 text-center">
														<input
															type="checkbox"
															checked={grEnabled ?? true}
															onchange={(e) => {
																const prefs = { ...userTeamSettings!.notification_prefs };
																prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
																saveUserTeamNotifSettings({ notification_prefs: prefs });
															}}
															class="h-4 w-4 accent-blue-700"
														/>
													</td>
												{/if}
											</tr>
										{/each}
									</tbody>
								</table>
							{/if}
							</DemoLock>
						</div>

						<!-- Integrations -->
						<div class="p-4">
						<h3 class="text-sm font-semibold text-neutral-700 mb-2">{m.page_profile_teams_integrations_heading()}</h3>
							{#if userTeamSettings}
								<div class="text-sm text-neutral-600 space-y-2">
									<div>
										<span class="text-neutral-400 block mb-1">{m.page_profile_teams_notif_email_edit_label()}:</span>
										{#if memberEmailEditing}
											<div class="flex gap-2 items-center">
												<input
													type="email"
													bind:value={memberEmailPending}
													placeholder="avdelning@example.com"
													class="border rounded px-2 py-1 text-sm flex-1 max-w-xs"
												/>
												<button
													onclick={async () => {
														memberEmailSaving = true;
														await saveUserTeamNotifSettings({ notification_email: memberEmailPending });
														memberEmailEditing = false;
														memberEmailSaving = false;
													}}
													disabled={memberEmailSaving}
													class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
												>{m.btn_save()}</button>
											<button onclick={() => memberEmailEditing = false} class="text-xs text-neutral-500 hover:underline">{m.btn_cancel()}</button>
											</div>
										{:else}
											<span>{userTeamSettings.notification_email || '–'}</span>
											<button
											onclick={() => { memberEmailPending = userTeamSettings?.notification_email ?? ''; memberEmailEditing = true; }}
												disabled={data.demo}
												class="text-xs text-blue-700 ml-2 hover:underline disabled:opacity-40 disabled:cursor-not-allowed"
											>{m.btn_edit()}</button>
										{/if}
									</div>
									<div>
										<span class="text-neutral-400 block mb-1">{m.page_profile_teams_gchat_space_label()}:</span>
										{#if !memberGchatEditing}
											<!-- Read-only view — immediate, no loading -->
											{#if userTeamSettings.gchat_space_id}
												{@const spaceId = userTeamSettings.gchat_space_id}
												{@const linkedSpace = memberGchatSpaces.find((s) => s.name === spaceId)}
												{@const spaceRawId = spaceId.replace(/^spaces\//, '')}
												{#if linkedSpace}
												<a href="https://mail.google.com/mail/u/0/#chat/space/{spaceRawId}" target="_blank" rel="noopener noreferrer" class="text-sm font-medium text-blue-700 hover:underline">{linkedSpace.displayName}</a>
													<p class="text-xs text-neutral-400">{spaceId}</p>
												{:else}
													<p class="text-sm font-medium">{spaceId}</p>
												{/if}
											<button onclick={() => openMemberGchatEditor(spaceId)} disabled={data.demo} class="text-xs text-blue-700 mt-1 hover:underline disabled:opacity-40 disabled:cursor-not-allowed">{m.page_profile_gchat_change_space()}</button>
											{:else}
												<p class="text-sm text-neutral-500">{m.page_profile_teams_gchat_space_none()}</p>
											<button onclick={() => openMemberGchatEditor()} disabled={data.demo} class="text-xs text-blue-700 mt-1 hover:underline disabled:opacity-40 disabled:cursor-not-allowed">{m.page_profile_gchat_link_btn()}</button>
											{/if}
										{:else}
											<!-- Editor — loads spaces lazily -->
											{#if !memberGchatLoaded}
												<p class="text-xs text-neutral-400">{m.btn_loading()}</p>
											{:else if !memberGchatConfigured}
												<p class="text-xs text-neutral-400 mt-1">{m.page_profile_teams_gchat_space_self_help()}</p>
											<button onclick={() => memberGchatEditing = false} class="text-xs text-neutral-500 mt-1 hover:underline">{m.btn_cancel()}</button>
											{:else}
												{@const connectedSpace = memberGchatSpaces.find((s) => s.name === userTeamSettings?.gchat_space_id)}
												{#if connectedSpace && memberGchatPending === userTeamSettings?.gchat_space_id}
													<!-- Show friendly name once spaces loaded -->
												{/if}
												<div class="flex items-center gap-2">
												<select bind:value={memberGchatPending} disabled={memberGchatSaving} class="border rounded px-2 py-1 text-sm flex-1 max-w-xs disabled:opacity-50">
														<option value="">{m.page_profile_gchat_space_none_option()}</option>

														{#if memberGchatSpaces.some((s) => s.bot_is_member)}
															<optgroup
																label={m.page_profile_gchat_space_group_bot_member()}
															>
																{#each memberGchatSpaces.filter((s) => s.bot_is_member) as space}
																	<option value={space.name}>{space.displayName}</option>
																{/each}
															</optgroup>
														{/if}

														{#if memberGchatSpaces.some((s) => s.can_auto_add && !s.bot_is_member)}
															<optgroup
																label={m.page_profile_gchat_space_group_auto_add()}
															>
																{#each memberGchatSpaces.filter((s) => s.can_auto_add && !s.bot_is_member) as space}
																	<option value={space.name}>{space.displayName}</option>
																{/each}
															</optgroup>
														{/if}
													</select>

													<button
														onclick={linkMemberGchatSpace}
														disabled={memberGchatSaving || memberGchatPending === (userTeamSettings?.gchat_space_id ?? '')}
														class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
													>{m.page_profile_gchat_link_btn()}</button>

													<button
														onclick={() => {
															memberGchatEditing = false;
															memberGchatPending = '';
														}}
														class="text-xs text-neutral-500 hover:underline"
													>{m.btn_cancel()}</button>
												</div>
												<p class="text-xs text-neutral-400 mt-2">{m.page_profile_teams_gchat_space_self_help()}</p>
											{/if}
											{#if memberGchatStatus === 'error'}
											<p class="text-xs text-red-600 mt-1">{memberGchatError || m.page_profile_gchat_link_error()}</p>
											{/if}
										{/if}
									</div>
								</div>
							{/if}
						</div>

					</div>
				{/if}
			{/if}

			<!-- Packages tab (users meeting package_manage_role) -->
		{:else if tab === 'packages' && canPackages}
			<PackagesTab {user} />

			<!-- Group settings tab (manager only) -->
		{:else if tab === 'group'}

			<!-- Broken article links: shown at the top only when there are active failures -->
			{#if hasActiveFailures}
				{@render brokenLinksSection()}
			{/if}

			<!-- Teams -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-1">{m.page_profile_teams_heading()}</h3>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_teams_help()}</p>
				{#if teamError}
				<div class="bg-red-50 border border-red-200 rounded p-2 mb-2 text-red-800 text-sm">{teamError}</div>
				{/if}
				<div class="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-3">
					{#each accessLevels as level}
						{@const teams = teamsByLevel(level)}
						<div class="border rounded-lg">
						<div class="px-3 py-1.5 bg-neutral-50 rounded-t-lg border-b">
								<span class="text-sm font-medium">{msg(`team_access_${level}`) ?? level}</span>
								<span class="text-xs text-neutral-400 ml-1">({teams.length})</span>
							</div>
							<div class="p-1.5 space-y-0.5 min-h-[48px]">
								{#each teams as team, i (team.id)}
									{#if i > 0 && team.type !== teams[i - 1].type}
										<div class="border-t my-1"></div>
									{/if}
									<button
										onclick={() => selectedTeamId = selectedTeamId === team.id ? null : team.id}
										class="w-full text-left px-2 py-1 rounded text-sm flex items-center gap-1.5 hover:bg-neutral-50"
										class:bg-blue-50={selectedTeamId === team.id}
										class:ring-1={selectedTeamId === team.id}
										class:ring-blue-300={selectedTeamId === team.id}
									>
										<span class="truncate flex-1">{team.name}</span>
										<span class="text-[10px] text-neutral-400 shrink-0">{msg(`team_type_${team.type}`) ?? team.type}</span>
									</button>
								{/each}
								{#if teams.length === 0}
									<p class="text-xs text-neutral-400 italic px-2 py-1">{m.page_profile_teams_empty()}</p>
								{/if}
							</div>
						</div>
					{/each}
				</div>

				<!-- Selected team controls -->
				{#if selectedTeamId}
					{@const team = allTeams.find((t) => t.id === selectedTeamId)}
					{#if team}
					<div class="border rounded-lg p-3 mb-3 bg-blue-50/50 space-y-2">
							<div class="flex flex-wrap items-center gap-2">
								{#if editingTeamId === team.id}
									<input
										type="text"
										bind:value={editingTeamName}
									onkeydown={(e) => { if (e.key === 'Enter') renameTeam(team.id); if (e.key === 'Escape') editingTeamId = null; }}
										class="border rounded px-2 py-1 text-sm flex-1 min-w-[150px]"
									/>
								<button onclick={() => renameTeam(team.id)} class="text-sm text-blue-700 underline">{m.btn_save()}</button>
								<button onclick={() => editingTeamId = null} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
								{:else}
									<span class="font-medium text-sm">{team.name}</span>
									<span class="text-xs text-neutral-400">{msg(`team_type_${team.type}`) ?? team.type}</span>
									{#if team.claim_mappings?.length > 0}
									<span class="text-xs text-neutral-400">— {team.claim_mappings[0].claim_scope}:{team.claim_mappings[0].claim_id}</span>
									{/if}
								{/if}
							</div>
							{#if editingTeamId !== team.id}
								<div class="flex flex-wrap items-center gap-2">
									<label class="flex items-center gap-1.5 text-sm">
										<span class="text-neutral-600">{m.page_profile_access_level_label()}</span>
										<select
											value={team.access_level}
											onchange={(e) => changeTeamLevel(team.id, e.currentTarget.value)}
											class="border rounded px-2 py-1 text-sm"
											aria-label={m.page_profile_change_access_aria()}
										>
											{#each accessLevels as l}
												<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
											{/each}
										</select>
									</label>
									{#if team.type === 'troop' && accessAtLeast(team.access_level, 'book')}
										<label class="flex items-center gap-1.5 text-sm">
											<span class="text-neutral-600">{m.page_profile_who_can_book_label()}</span>
											<select
												value={team.members_can_book ? 'members' : 'leaders'}
												onchange={(e) => changeMembersCanBook(team.id, e.currentTarget.value === 'members')}
												class="border rounded px-2 py-1 text-sm"
											>
												<option value="leaders">{m.page_profile_who_can_book_leaders()}</option>
												<option value="members">{m.page_profile_who_can_book_members()}</option>
											</select>
										</label>
									{/if}
								<button onclick={() => { editingTeamId = team.id; editingTeamName = team.name; }} class="text-sm text-blue-700 underline">{m.page_profile_btn_rename()}</button>
								<button onclick={() => deleteTeam(team.id, team.name)} class="text-sm text-red-600 underline">{m.btn_delete()}</button>
								</div>
								{#if team.type === 'troop' && accessAtLeast(team.access_level, 'book')}
									<p class="text-xs text-neutral-500">{m.page_profile_who_can_book_help()}</p>
								{/if}
							{/if}

							<!-- Team notification settings -->
							{#if editingTeamId !== team.id}
								<div class="border-t pt-3 mt-1">
									<h4 class="text-sm font-medium mb-2">{m.page_profile_team_notif_heading()}</h4>
									<DemoLock demo={data.demo}>
									{#if teamNotifSettings}
										{#if teamNotifMessage}
										<p class="text-sm mb-2 {teamNotifError ? 'text-red-600' : 'text-green-600'}">{teamNotifMessage}</p>
										{/if}
										<div class="space-y-3">
											<label class="flex flex-col gap-0.5">
												<span class="text-xs text-neutral-500">{m.page_profile_team_notif_broadcast_email()}</span>
												<div class="flex gap-2">
													<input
														type="email"
														value={teamNotifSettings.notification_email}
													oninput={(e) => { teamNotifSettings = { ...teamNotifSettings!, notification_email: e.currentTarget.value }; }}
														placeholder="team@example.com"
														class="border rounded px-2 py-1 text-sm w-full max-w-sm"
													/>
													<button
														onclick={() => saveTeamNotifSettings({ notification_email: teamNotifSettings!.notification_email })}
														disabled={teamNotifSaving}
														class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
													>{m.btn_save()}</button>
												</div>
												<span class="text-xs text-neutral-400">{m.page_profile_team_notif_broadcast_email_help()}</span>
											</label>

											<div>
												<p class="text-xs text-neutral-500 mb-1.5">{m.page_profile_team_notif_prefs_help()}</p>
												<table class="w-full text-sm border-collapse">
													<thead>
														<tr>
														<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
														<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap text-xs">{m.page_profile_teams_notif_col_gruppkanal()}</th>
														</tr>
													</thead>
													<tbody>
														<tr>
														<td colspan="2" class="py-1 text-xs font-semibold text-neutral-400 uppercase tracking-wide">{m.page_profile_notifs_bookings_group()}</td>
														</tr>
														{#each allBookingEvents as row}
															<tr class="border-t border-neutral-100">
																<td class="py-1.5 pr-3 text-sm">{row.label()}</td>
																<td class="py-1.5 px-2 text-center">
																	<input
																		type="checkbox"
																		checked={teamNotifSettings.notification_prefs[row.key]?.gruppkanal ?? true}
																		onchange={(e) => {
																			const prefs = { ...teamNotifSettings!.notification_prefs };
																			prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
																			saveTeamNotifSettings({ notification_prefs: prefs });
																		}}
																		class="h-4 w-4 accent-blue-700"
																	/>
																</td>
															</tr>
														{/each}
														<tr>
														<td colspan="2" class="pt-2 pb-1 text-xs font-semibold text-neutral-400 uppercase tracking-wide">{m.page_profile_notifs_issues_group()}</td>
														</tr>
														{#each allIssueEvents as row}
															<tr class="border-t border-neutral-100">
																<td class="py-1.5 pr-3 text-sm">{row.label()}</td>
																<td class="py-1.5 px-2 text-center">
																	<input
																		type="checkbox"
																		checked={teamNotifSettings.notification_prefs[row.key]?.gruppkanal ?? true}
																		onchange={(e) => {
																			const prefs = { ...teamNotifSettings!.notification_prefs };
																			prefs[row.key] = { ...prefs[row.key] ?? {}, gruppkanal: e.currentTarget.checked };
																			saveTeamNotifSettings({ notification_prefs: prefs });
																		}}
																		class="h-4 w-4 accent-blue-700"
																	/>
																</td>
															</tr>
														{/each}
													</tbody>
												</table>
											</div>
										</div>
									{:else}
										<p class="text-xs text-neutral-400">{m.btn_loading()}</p>
									{/if}
									</DemoLock>
								</div>
							{/if}
						</div>
					{/if}
				{/if}

				{#if showAddTeam}
					<div class="border rounded-lg p-3 space-y-2 mb-2">
						<div class="flex flex-wrap gap-2">
							<label class="flex flex-col gap-0.5 flex-1 min-w-[150px]">
								<span class="text-xs text-neutral-500">{m.page_profile_team_name_label()}</span>
							<input type="text" bind:value={newTeam.name} placeholder={m.page_profile_team_name_placeholder()} class="border rounded px-2 py-1 text-sm" />
							</label>
							<label class="flex flex-col gap-0.5">
								<span class="text-xs text-neutral-500">{m.page_profile_team_type_label()}</span>
							<select bind:value={newTeam.type} class="border rounded px-2 py-1 text-sm">
									<option value="troop">{m.page_profile_team_type_troop()}</option>
									<option value="role">{m.page_profile_team_type_role()}</option>
								</select>
							</label>
							<label class="flex flex-col gap-0.5">
								<span class="text-xs text-neutral-500">Åtkomstnivå</span>
							<select bind:value={newTeam.access_level} class="border rounded px-2 py-1 text-sm">
									{#each accessLevels as l}
										<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
									{/each}
								</select>
							</label>
						</div>
						<div class="flex flex-wrap gap-2">
							<label class="flex flex-col gap-0.5">
								<span class="text-xs text-neutral-500">{m.page_profile_scoutnet_id()}</span>
							<select bind:value={newTeam.claim_scope} class="border rounded px-2 py-1 text-sm">
									<option value="troop">{m.page_profile_team_type_troop()}</option>
									<option value="group">{m.page_profile_team_type_group_role()}</option>
								</select>
							</label>
							<label class="flex flex-col gap-0.5 flex-1 min-w-[100px]">
							<span class="text-xs text-neutral-500">{newTeam.claim_scope === 'troop' ? m.page_profile_troop_id() : m.page_profile_role_name()} <span class="text-neutral-400">{m.page_profile_from_scoutnet()}</span></span>
							<input type="text" bind:value={newTeam.claim_id} required placeholder={newTeam.claim_scope === 'troop' ? 'T.ex. 17443' : 'T.ex. it_manager'} class="border rounded px-2 py-1 text-sm" />
							</label>
						</div>
						<p class="text-xs text-neutral-400">{m.page_profile_scoutnet_id_help()}</p>
						<div class="flex gap-2">
						<button onclick={addTeam} class="text-sm bg-blue-700 text-white px-3 py-1 rounded">{m.btn_add()}</button>
						<button onclick={() => showAddTeam = false} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
						</div>
					</div>
				{:else}
				<button onclick={() => showAddTeam = true} class="text-sm text-blue-700 underline">{m.page_profile_btn_add_team()}</button>
				{/if}
			</section>

			<!-- Platform/system contact (deployment ADMIN_EMAIL) -->
			{#if groupSettings?.admin_email}
				<section class="mb-6 border rounded-lg p-4">
					<h3 class="font-medium mb-1">{m.page_settings_admin_contact_heading()}</h3>
					<p class="text-xs text-neutral-500 mb-2">{m.page_settings_admin_contact_desc()}</p>
					<a href="mailto:{groupSettings.admin_email}" class="text-sm text-blue-700 hover:underline break-all">{groupSettings.admin_email}</a>
				</section>
			{/if}

			<!-- Permissions -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-1">{m.page_profile_access_section()}</h3>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_access_help()}</p>
			<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
					{#each permissionConfig as perm}
					<label class="flex items-center justify-between gap-2 text-sm">
							<span>{perm.label}</span>
						<select bind:value={permForm[perm.key]} class="border rounded px-2 py-1 text-sm w-32">
								{#each allowedLevels(perm.min) as l}
									<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
								{/each}
							</select>
						</label>
					{/each}
				</div>

				<h4 class="text-sm font-medium mt-4 mb-2">{m.page_profile_default_levels_heading()}</h4>
				<p class="text-xs text-neutral-500 mb-2">{m.page_profile_default_levels_help()}</p>
			<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
					{#each defaultAccessConfig as cfg}
					<label class="flex items-center justify-between gap-2 text-sm">
							<span>{cfg.label}</span>
						<select bind:value={permForm[cfg.key]} class="border rounded px-2 py-1 text-sm w-32">
								{#each ['view', 'book', 'trusted', 'manager'] as l}
									<option value={l}>{msg(`team_access_${l}`) ?? l}</option>
								{/each}
							</select>
						</label>
					{/each}
				<label class="flex items-center justify-between gap-2 text-sm">
						<span>{m.page_profile_default_approval()}</span>
					<select bind:value={permForm['default_approval_level']} class="border rounded px-2 py-1 text-sm w-32">
							<option value="none">{m.article_approval_none()}</option>
							<option value="low">{m.article_approval_low()}</option>
							<option value="high">{m.article_approval_high()}</option>
						</select>
					</label>
				</div>

				<div class="flex items-center gap-3">
				<button onclick={savePermissions} disabled={permSaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">
					{permSaving ? m.btn_saving() : m.page_profile_btn_save_permissions()}
					</button>
					{#if permMessage}
					<span class="text-sm {permError ? 'text-red-600' : 'text-green-600'}">{permMessage}</span>
					{/if}
				</div>
			</section>

			<!-- Auto-archive timeouts -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-1">{m.page_profile_archive_section()}</h3>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_archive_help()}</p>
			<div class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2 mb-3">
				<label class="flex items-center justify-between gap-2 text-sm">
						<span>{m.page_profile_archive_draft_days()}</span>
					<input type="number" min="0" bind:value={draftArchiveDays} class="border rounded px-2 py-1 text-sm w-20" />
					</label>
				<label class="flex items-center justify-between gap-2 text-sm">
						<span>{m.page_profile_archive_rejected_days()}</span>
					<input type="number" min="0" bind:value={rejectedArchiveDays} class="border rounded px-2 py-1 text-sm w-20" />
					</label>
				</div>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_archive_zero_hint()}</p>
				<div class="flex items-center gap-3">
				<button onclick={saveArchiveSettings} disabled={archiveSaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">
					{archiveSaving ? m.btn_saving() : m.btn_save()}
				</button>
					{#if archiveMessage}
					<span class="text-sm {archiveError ? 'text-red-600' : 'text-green-600'}">{archiveMessage}</span>
					{/if}
				</div>
			</section>

			<!-- Locations -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_locations_heading()}</h3>
				<CrudList
					bind:items={locations}
					label={m.page_profile_location_label()}
					placeholder={m.page_profile_location_placeholder()}
					onCreate={(name) => api.createLocation({ name, sort_order: locations.length + 1 })}
					onUpdate={(id, name) => api.updateLocation(id, { name })}
					onDelete={(id) => api.deleteLocation(id)}
				/>
			</section>

			<!-- Categories -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_categories_heading()}</h3>
				<CrudList
					bind:items={categories}
					label={m.page_profile_category_label()}
					placeholder={m.page_profile_category_placeholder()}
					onCreate={(name) => api.createCategory({ name, sort_order: categories.length + 1 })}
					onUpdate={(id, name) => api.updateCategory(id, { name })}
					onDelete={(id) => api.deleteCategory(id)}
				/>
			</section>

			<!-- CSV export / import -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_import_heading()}</h3>
				<details class="mb-3 text-sm">
					<summary class="cursor-pointer text-neutral-600">{m.page_profile_import_help_toggle()}</summary>
					<div class="mt-2 space-y-3 text-neutral-700">
						<p>{m.page_profile_import_help_intro()}</p>
						<div>
							<p class="font-medium mb-1">{m.page_profile_import_help_columns_heading()}</p>
							<table class="w-full text-xs border-collapse">
								<tbody>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">commercial_name</td><td class="py-1">{m.page_profile_import_col_commercial_name()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">common_name</td><td class="py-1">{m.page_profile_import_col_common_name()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">count</td><td class="py-1">{m.page_profile_import_col_count()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">description</td><td class="py-1">{m.page_profile_import_col_description()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">instructions</td><td class="py-1">{m.page_profile_import_col_instructions()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">manager_notes</td><td class="py-1">{m.page_profile_import_col_manager_notes()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">location</td><td class="py-1">{m.page_profile_import_col_location()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">place</td><td class="py-1">{m.page_profile_import_col_place()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">tags</td><td class="py-1">{m.page_profile_import_col_tags()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">requires_approval</td><td class="py-1">{m.page_profile_import_col_requires_approval()}</td></tr>
								<tr class="border-t"><td class="py-1 pr-2 align-top font-mono whitespace-nowrap">individually_tracked</td><td class="py-1">{m.page_profile_import_col_individually_tracked()}</td></tr>
								</tbody>
							</table>
						</div>
						<p>
							{m.page_profile_import_help_example()}
						<a href="https://github.com/malarscouterna/scoutrustning/blob/main/docs/import-example.csv" target="_blank" rel="noopener noreferrer" class="text-blue-700 underline">{m.page_profile_import_help_example_link()}</a>
						</p>
					</div>
				</details>

				<div class="flex flex-col sm:flex-row sm:flex-wrap sm:items-center gap-2 mb-2">
					<button onclick={exportArticlesCsv} disabled={exportLoading} class="text-sm border border-neutral-300 bg-white text-neutral-700 px-3 py-1 rounded hover:bg-neutral-50 disabled:opacity-50">
						{exportLoading ? m.page_profile_import_exporting() : m.page_profile_import_export_btn()}
					</button>
					<input type="file" accept=".csv" onchange={handleImportFileSelect} class="text-sm file:mr-2 file:px-3 file:py-1 file:rounded file:border file:border-neutral-300 file:bg-white file:text-sm file:text-neutral-700 file:cursor-pointer hover:file:bg-neutral-50" />
					<button onclick={runPreviewImport} disabled={!importFile || importPreviewing} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
						{importPreviewing ? m.page_profile_import_previewing() : m.page_profile_import_btn_preview()}
					</button>
				</div>
				{#if exportError}
				<p class="text-sm text-red-600 mb-2">{exportError}</p>
				{/if}

				{#if importPreview}
				<div class="border rounded-lg p-3 text-sm space-y-3">
					<p class="text-neutral-700">
						{m.page_profile_import_summary({
							rows: String(importPreviewRows.length),
							created: String(importNewUnits),
							duplicates: String(importDuplicateRows.length),
							errors: String(importErrorRows.length)
						})}
					</p>

					{#if importDuplicateRows.length > 0}
					<div>
						<div class="flex flex-wrap items-center justify-between gap-2 mb-1">
							<span class="font-medium">{m.page_profile_import_duplicates_heading({ count: String(importDuplicateRows.length) })}</span>
							<label class="flex items-center gap-2 text-xs text-neutral-600">
								<span>{m.page_profile_import_bulk_label()}</span>
								<select
									value={importBulkAction}
									onchange={(e) => setAllImportActions((e.currentTarget as HTMLSelectElement).value as ImportAction)}
									class="border rounded px-1 py-1 text-xs bg-white"
								>
									<option value="skip">{m.page_profile_import_action_skip()}</option>
									<option value="update">{m.page_profile_import_action_update()}</option>
									<option value="create">{m.page_profile_import_action_create()}</option>
								</select>
							</label>
						</div>
						<ul class="divide-y divide-neutral-100 border rounded">
							{#each importDuplicateRows as row (row.row_number)}
							<li class="px-2 py-2 flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between sm:gap-3">
								<div class="min-w-0">
									<p class="truncate">
										{row.duplicate?.common_name ?? row.fields.common_name}
										<span class="text-neutral-400">·</span>
										{row.duplicate?.location ?? row.fields.location}
									</p>
									{#if row.duplicate && row.duplicate.existing_count !== row.count}
									<p class="text-xs text-orange-700">{m.page_profile_import_count_hint({ existing: String(row.duplicate.existing_count), file: String(row.count) })}</p>
									{/if}
									{#if row.duplicate?.changed_fields?.length}
									<p class="text-xs text-neutral-500">{m.page_profile_import_changed_fields({ fields: row.duplicate.changed_fields.map(importFieldLabel).join(', ') })}</p>
									{/if}
								</div>
								<select
									value={importActions[row.row_number] ?? 'skip'}
									onchange={(e) => setImportAction(row.row_number, (e.currentTarget as HTMLSelectElement).value as ImportAction)}
									aria-label={m.page_profile_import_row_action()}
									class="border rounded px-1 py-1 text-xs bg-white shrink-0"
								>
									<option value="skip">{m.page_profile_import_action_skip()}</option>
									<option value="update">{m.page_profile_import_action_update()}</option>
									<option value="create">{m.page_profile_import_action_create()}</option>
								</select>
							</li>
							{/each}
						</ul>
					</div>
					{/if}

					{#if importErrorRows.length > 0}
					<div>
						<p class="font-medium text-red-700 mb-1">{m.page_profile_import_errors_heading({ count: String(importErrorRows.length) })}</p>
						<ul class="text-xs text-red-700 space-y-0.5">
							{#each importErrorRows as row (row.row_number)}
							<li>{m.page_profile_import_error_row({ row: String(row.row_number), error: importErrorText(row.error) })}</li>
							{/each}
						</ul>
					</div>
					{/if}

					<div class="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
						<button onclick={resetImportPreview} disabled={importConfirming} class="text-sm border border-neutral-300 bg-white text-neutral-700 px-3 py-1 rounded hover:bg-neutral-50 disabled:opacity-50">
							{m.page_profile_import_cancel()}
						</button>
						<button
							onclick={confirmImport}
							disabled={importConfirming || importPlan.created + importPlan.updated === 0}
							class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
						>
							{importConfirming
								? m.page_profile_import_confirming()
								: m.page_profile_import_confirm({ created: String(importPlan.created), updated: String(importPlan.updated), skipped: String(importPlan.skipped) })}
						</button>
					</div>
				</div>
				{/if}

				{#if importError}
				<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm mt-2">{importError}</div>
				{/if}

				{#if importResult}
				<div class="bg-green-50 border border-green-200 rounded p-3 text-sm space-y-1 mt-2">
					<p class="text-green-800 font-medium">{m.page_profile_import_result({ count: String(importResult.created) })}</p>
					{#if importResult.updated > 0}
					<p class="text-green-800">{m.page_profile_import_updated({ updated: String(importResult.updated) })}</p>
					{/if}
					{#if importResult.units_added > 0}
					<p class="text-green-800">{m.page_profile_import_units_added({ units: String(importResult.units_added) })}</p>
					{/if}
					{#if importResult.skipped > 0}
					<p class="text-orange-700">{m.page_profile_import_skipped({ skipped: String(importResult.skipped) })}</p>
					{/if}
				</div>
				{/if}
			</section>

			<!-- Logo -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-1">{m.page_profile_logo_heading()}</h3>
				<DemoLock demo={data.demo}>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_logo_help()}</p>
				<div class="flex items-center gap-4">
					{#if groupSettings?.logo_url}
					<img src={groupSettings.logo_url} alt={m.page_profile_logo_heading()} class="h-16 max-w-[16rem] object-contain border rounded bg-white px-2" />
					{:else}
					<div class="h-16 w-40 border rounded bg-neutral-50 flex items-center justify-center text-neutral-300 text-xs">{m.page_profile_logo_none()}</div>
					{/if}
					<div class="flex flex-col gap-2">
						<div class="flex items-center gap-2">
						<input type="file" accept="image/*" onchange={handleLogoSelect} disabled={logoUploading} class="text-sm file:mr-2 file:px-3 file:py-1 file:rounded file:border file:border-neutral-300 file:bg-white file:text-sm file:text-neutral-700 file:cursor-pointer hover:file:bg-neutral-50" />
							{#if logoUploading}
								<span class="text-sm text-neutral-400">{m.page_profile_logo_uploading()}</span>
							{/if}
						</div>
						{#if groupSettings?.logo_url}
						<button onclick={removeLogo} disabled={logoUploading} class="text-sm text-red-600 hover:underline text-left disabled:opacity-50">
							{m.page_profile_logo_btn_remove()}
						</button>
						{/if}
					</div>
				</div>
				{#if logoError}
					<p class="text-xs text-red-600 mt-2">{logoError}</p>
				{/if}

				<div class="border-t mt-4 pt-4">
					<h4 class="text-sm font-medium mb-1">{m.page_profile_logo_square_heading()}</h4>
					<p class="text-xs text-neutral-500 mb-3">{m.page_profile_logo_square_help()}</p>
					<div class="flex items-center gap-4">
						{#if groupSettings?.logo_square_url}
						<img src={groupSettings.logo_square_url} alt={m.page_profile_logo_square_heading()} class="h-16 max-w-[8rem] object-contain border rounded bg-white px-2" />
						{:else}
						<div class="h-16 w-24 border rounded bg-neutral-50 flex items-center justify-center text-neutral-300 text-xs">{m.page_profile_logo_none()}</div>
						{/if}
						<div class="flex flex-col gap-2">
							<div class="flex items-center gap-2">
							<input type="file" accept="image/*" onchange={handleLogoSquareSelect} disabled={logoSquareUploading} class="text-sm file:mr-2 file:px-3 file:py-1 file:rounded file:border file:border-neutral-300 file:bg-white file:text-sm file:text-neutral-700 file:cursor-pointer hover:file:bg-neutral-50" />
								{#if logoSquareUploading}
									<span class="text-sm text-neutral-400">{m.page_profile_logo_uploading()}</span>
								{/if}
							</div>
							{#if groupSettings?.logo_square_url}
							<button onclick={removeLogoSquare} disabled={logoSquareUploading} class="text-sm text-red-600 hover:underline text-left disabled:opacity-50">
								{m.page_profile_logo_btn_remove()}
							</button>
							{/if}
						</div>
					</div>
					{#if logoSquareError}
						<p class="text-xs text-red-600 mt-2">{logoSquareError}</p>
					{/if}
				</div>
				</DemoLock>
			</section>

			<!-- Group language -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_language_label()}</h3>
				<div class="flex items-center gap-3">
				<label class="text-sm text-neutral-700" for="group-language">{m.page_profile_group_language_label()}</label>
				<select id="group-language" bind:value={groupLanguage} class="border rounded px-2 py-1 text-sm">
						<option value="sv">Svenska</option>
						<option value="en">English</option>
					</select>
				<button onclick={saveGroupLanguage} class="text-sm bg-blue-700 text-white px-3 py-1 rounded">{m.btn_save()}</button>
				{#if groupLanguageMessage}<span class="text-sm text-green-600">{groupLanguageMessage}</span>{/if}
				</div>
			</section>

			<!-- SMTP settings -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_notifications_heading()}</h3>
				<DemoLock demo={data.demo}>
				{#if settingsMessage}
				<div class="bg-green-50 border border-green-200 rounded p-2 mb-2 text-green-800 text-sm">{settingsMessage}</div>
				{/if}
				{#if settingsError}
				<div class="bg-red-50 border border-red-200 rounded p-2 mb-2 text-red-800 text-sm">{settingsError}</div>
				{/if}
				<div class="space-y-3">
					<!-- Read-only effective sender (applies to both system and custom SMTP) -->
					{#if groupSettings?.smtp_effective_source === 'none'}
						<p class="text-sm text-amber-700">{m.page_profile_smtp_none_configured()}</p>
					{:else}
						<p class="text-sm text-neutral-600">
							{m.page_profile_smtp_currently_using()}:
							<span class="font-medium">
								{#if groupSettings?.smtp_effective_source === 'custom'}
									{m.page_profile_smtp_source_custom()}{#if groupSettings?.smtp_host} ({groupSettings.smtp_host}){/if}
								{:else}
									{m.page_profile_smtp_source_system()}
								{/if}
							</span>
						</p>
						<p class="text-sm text-neutral-600 font-mono break-all">
							{#if groupSettings?.smtp_effective_from_name}
								{groupSettings.smtp_effective_from_name} &lt;{groupSettings?.smtp_effective_from}&gt;
							{:else}
								{groupSettings?.smtp_effective_from}
							{/if}
						</p>
					{/if}
					<p class="text-xs text-neutral-400">{m.page_profile_smtp_apply_hint()}</p>

					<label class="flex items-center gap-2 text-sm cursor-pointer">
						<input type="checkbox" bind:checked={useGroupSmtp} class="h-4 w-4 accent-blue-700" />
						{m.page_profile_smtp_use_group()}
					</label>

					{#if useGroupSmtp}
						<!-- Sender identity -->
						<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_email_from()}</span>
								<input type="email" bind:value={settingsForm.notification_email_from} placeholder="utrustning@example.com" class="border rounded px-2 py-1 text-sm w-full" />
							</label>
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_from_name()}</span>
								<input type="text" bind:value={settingsForm.notification_from_name} placeholder={groupSettings?.system_smtp_from_name ?? ''} class="border rounded px-2 py-1 text-sm w-full" />
							</label>
						</div>

						<!-- Server / port / TLS -->
						<div class="grid grid-cols-3 gap-2">
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_host()}</span>
								<input type="text" bind:value={settingsForm.smtp_host} placeholder="smtp.example.com" class="border rounded px-2 py-1 text-sm w-full min-w-0" />
							</label>
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_port()}</span>
								<input type="number" bind:value={settingsForm.smtp_port} min="1" max="65535" class="border rounded px-2 py-1 text-sm w-full min-w-0" />
							</label>
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_tls()}</span>
								<select bind:value={settingsForm.smtp_tls} class="border rounded px-2 py-1 text-sm w-full min-w-0">
									<option value="starttls">{m.page_profile_smtp_tls_starttls()}</option>
									<option value="tls">{m.page_profile_smtp_tls_tls()}</option>
								</select>
							</label>
						</div>

						<!-- Auth -->
						<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
							<label class="block min-w-0">
								<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_smtp_user()}</span>
								<input type="text" bind:value={settingsForm.smtp_user} placeholder="apikey" class="border rounded px-2 py-1 text-sm w-full" />
							</label>
							<div class="min-w-0">
								<label class="text-sm text-neutral-600 block mb-1" for="smtp-key">
									{m.page_profile_smtp_key()}
									{#if groupSettings?.smtp_key_set}
										<span class="text-neutral-400 ml-1">({groupSettings.smtp_key_masked})</span>
									{/if}
								</label>
								<input id="smtp-key" type="password" bind:value={settingsForm.smtp_key} placeholder={groupSettings?.smtp_key_set ? m.page_profile_leave_blank() : m.page_profile_smtp_enter()} class="border rounded px-2 py-1 text-sm w-full" />
							</div>
						</div>

						<p class="text-xs text-neutral-400">{m.page_profile_smtp_no_auth_hint()}</p>
					{/if}

					<div class="pt-2 border-t flex flex-wrap items-center gap-3">
						<button onclick={applySmtpSettings} disabled={smtpTesting} class="text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1 hover:bg-blue-100 disabled:opacity-50">
							{smtpTesting ? m.page_profile_notifs_send_test_sending() : m.page_profile_notifs_send_test()}
						</button>
						<span class="text-xs text-neutral-400">{user.email}</span>
					</div>
				</div>
				</DemoLock>
			</section>

			<!-- Custom notification domain -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-2">{m.page_profile_domain_heading()}</h3>
				<p class="text-sm text-neutral-600 mb-3">{m.page_profile_domain_help()}</p>
				{#if !groupSettings?.base_url_status || groupSettings.base_url_status === 'unset'}
					<p class="text-sm text-neutral-500 break-all">
						{#if groupSettings?.base_url_effective}
							{m.page_profile_domain_none({ url: groupSettings.base_url_effective })}
						{:else}
							{m.page_profile_domain_none_unset()}
						{/if}
					</p>
				{:else}
					<div class="space-y-2">
						<div class="flex flex-wrap items-center gap-2">
							<span class="text-sm font-mono break-all">{groupSettings.base_url}</span>
							{#if groupSettings.base_url_status === 'pending'}
								<span class="text-xs font-medium px-2 py-0.5 rounded bg-amber-100 text-amber-800">{m.page_profile_domain_status_pending()}</span>
							{:else if groupSettings.base_url_status === 'active'}
								<span class="text-xs font-medium px-2 py-0.5 rounded bg-green-100 text-green-800">{m.page_profile_domain_status_active()}</span>
							{:else if groupSettings.base_url_status === 'failing'}
								<span class="text-xs font-medium px-2 py-0.5 rounded bg-red-100 text-red-800">{m.page_profile_domain_status_failing()}</span>
							{/if}
						</div>
						{#if groupSettings.base_url_effective !== groupSettings.base_url || groupSettings.base_url_status !== 'active'}
							<p class="text-sm text-neutral-600 break-all">
								{m.page_profile_domain_effective({ url: groupSettings.base_url_effective })}
							</p>
						{/if}
						{#if groupSettings.base_url_checked_at}
							<p class="text-sm text-neutral-500">
								{m.page_profile_domain_last_checked({ time: new Date(groupSettings.base_url_checked_at).toLocaleString() })}
							</p>
						{/if}
						{#if groupSettings.base_url_last_error}
							<p class="text-sm text-red-600 break-all">
								{m.page_profile_domain_last_error({ error: groupSettings.base_url_last_error })}
							</p>
						{/if}
					</div>
				{/if}
			</section>

			<!-- Google Chat integration -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-3">{m.page_profile_gchat_heading()}</h3>
				<DemoLock demo={data.demo}>
				{#if groupSettings?.gchat_configured}
					<div class="flex items-center gap-3 mb-4">
						<span class="text-sm text-green-700 font-medium">{m.page_profile_gchat_connected_status()}</span>
						<span class="text-sm text-neutral-500">{m.page_profile_gchat_admin_email_label()}: {groupSettings.gchat_admin_email}</span>
						<button
							onclick={disconnectGChat}
							class="ml-auto text-sm text-red-600 border border-red-200 rounded px-3 py-1 hover:bg-red-50"
						>{m.page_profile_gchat_disconnect()}</button>
					</div>

					<!-- Team-space mapper (collapsible) -->
					<div class="border rounded">
						<button
							onclick={() => { gchatTeamMapperOpen = !gchatTeamMapperOpen; }}
							class="w-full flex items-center justify-between px-3 py-2 text-sm font-medium text-neutral-700 hover:bg-neutral-50"
						>
							{m.page_profile_gchat_team_mapper_heading()}
							<span class="text-neutral-400">{gchatTeamMapperOpen ? '▲' : '▼'}</span>
						</button>
						{#if gchatTeamMapperOpen}
							<div class="border-t p-3">
								{#if gchatTeams.length === 0}
									<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
								{:else}
									<table class="w-full text-sm">
										<thead>
											<tr>
												<th class="text-left py-1 pr-3 font-normal text-neutral-500">{m.page_profile_gchat_team_column()}</th>
												<th class="text-left py-1 font-normal text-neutral-500">{m.page_profile_gchat_space_column()}</th>
												<th></th>
											</tr>
										</thead>
										<tbody>
											{#each gchatTeams as gt}
												{@const pending = gchatTeamPending[gt.id] ?? gt.gchat_space_id}
												<tr class="border-t border-neutral-100">
													<td class="py-1.5 pr-3">{gt.name}</td>
													<td class="py-1.5 pr-2">
														<select
															value={pending}
														onchange={(e) => { gchatTeamPending = { ...gchatTeamPending, [gt.id]: e.currentTarget.value }; gchatTeamStatus = { ...gchatTeamStatus, [gt.id]: undefined as any }; }}
															disabled={gchatTeamSaving[gt.id]}
															class="border rounded px-2 py-1 text-sm w-full max-w-xs disabled:opacity-50"
														>
															<option value="">{m.page_profile_gchat_space_none_option()}</option>

															{#if gchatSpaces.some((s) => s.bot_is_member)}
																<optgroup
																	label={m.page_profile_gchat_space_group_bot_member()}
																>
																	{#each gchatSpaces.filter((s) => s.bot_is_member) as space}
																		<option value={space.name}>{space.displayName}</option>
																	{/each}
																</optgroup>
															{/if}

															{#if gchatSpaces.some((s) => s.can_auto_add && !s.bot_is_member)}
																<optgroup
																	label={m.page_profile_gchat_space_group_auto_add()}
																>
																	{#each gchatSpaces.filter((s) => s.can_auto_add && !s.bot_is_member) as space}
																		<option value={space.name}>{space.displayName}</option>
																	{/each}
																</optgroup>
															{/if}
														</select>
													</td>
													<td class="py-1.5 whitespace-nowrap">
														<button
															onclick={() => linkGchatTeamSpace(gt.id)}
															disabled={gchatTeamSaving[gt.id]}
															class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50"
														>{m.page_profile_gchat_link_btn()}</button>
														{#if gchatTeamStatus[gt.id] === 'success'}
															<span class="ml-2 text-sm text-green-700">{m.page_profile_gchat_link_success()}</span>
														{:else if gchatTeamStatus[gt.id] === 'error'}
														<span class="ml-2 text-sm text-red-600">{gchatTeamError[gt.id] || m.page_profile_gchat_link_error()}</span>
														{/if}
													</td>
												</tr>
											{/each}
										</tbody>
									</table>
									<p class="text-xs text-neutral-400 mt-3">{m.page_profile_gchat_manual_add_hint()}</p>
								{/if}
							</div>
						{/if}
					</div>
				{:else}
					<p class="text-sm text-neutral-500 mb-3">
						{m.page_profile_gchat_paste_hint()}
						<a href="/docs/gchat" target="_blank" class="text-blue-700 underline ml-1">{m.page_profile_gchat_setup_guide()}</a>
					</p>
					<label class="block mb-3" for="gchat-key-json">
						<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_gchat_paste_label()}</span>
						<textarea
							id="gchat-key-json"
							bind:value={gchatKeyJson}
							rows={3}
							class="border rounded px-2 py-1 text-sm w-full font-mono"
							placeholder='{"{"}  "type": "service_account", ...'
						></textarea>
					</label>
					<label class="block mb-3" for="gchat-admin-email">
						<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_gchat_admin_email_label()}</span>
						<input
							id="gchat-admin-email"
							type="email"
							bind:value={gchatAdminEmail}
							class="border rounded px-2 py-1 text-sm w-full"
							placeholder="admin@yourgroup.se"
						/>
					</label>
					{#if gchatError}
						<p class="text-sm text-red-600 mb-2">{gchatError}</p>
					{/if}
					<button
						onclick={connectGChat}
						disabled={gchatConnecting || !gchatKeyJson.trim() || !gchatAdminEmail.trim()}
						class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50"
					>{gchatConnecting ? m.page_profile_gchat_connecting() : m.page_profile_gchat_connect()}</button>
				{/if}
				</DemoLock>
			</section>

			<!-- Group notification defaults -->
			<section class="mb-6 border rounded-lg p-4">
				<h3 class="font-medium mb-1">{m.page_profile_notif_defaults_heading()}</h3>
				<p class="text-xs text-neutral-500 mb-3">{m.page_profile_notif_defaults_help()}</p>
				{#if groupNotifDefaultsMessage}
					<p class="text-sm mb-2 {groupNotifDefaultsError ? 'text-red-600' : 'text-green-600'}">{groupNotifDefaultsMessage}</p>
				{/if}

				<!-- Default Gruppkanal composition -->
				<div class="mb-5">
					<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_group_defaults_gruppkanal_heading()}</h4>
					<p class="text-xs text-neutral-400 mb-2">{m.page_profile_group_defaults_gruppkanal_help()}</p>
					{#each notifChannels as ch}
						<label class="flex items-center gap-2 mb-1 cursor-pointer">
							<input
								type="checkbox"
								checked={groupDefaultGruppkanalChannels.includes(ch)}
								onchange={(e) => {
									const updated = e.currentTarget.checked
										? [...groupDefaultGruppkanalChannels, ch]
										: groupDefaultGruppkanalChannels.filter((c) => c !== ch);
									saveGroupDefaults({ default_gruppkanal_channels: updated });
								}}
								class="h-4 w-4 accent-blue-700"
							/>
							<span class="text-sm text-neutral-700">
								{ch === 'email' ? m.page_profile_teams_gruppkanal_channel_email() : m.page_profile_teams_gruppkanal_channel_gchat()}
							</span>
						</label>
					{/each}
				</div>

				<!-- Per-event defaults table -->
				<div class="mb-3">
					<h4 class="text-sm font-medium text-neutral-700 mb-1">{m.page_profile_teams_notif_col_personal()}</h4>
					<p class="text-xs text-neutral-400">{m.page_profile_teams_notif_per_event_desc_with_channel()}</p>
				</div>
				<div class="overflow-x-auto">
					<table class="w-full text-sm border-collapse">
						<thead>
							<tr>
							<th class="text-left py-1 pr-3 font-normal text-neutral-500 w-full"></th>
							<th class="text-center py-1 px-2 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_personal()}</th>
							<th class="text-center py-1 px-3 font-normal text-neutral-500 whitespace-nowrap">{m.page_profile_teams_notif_col_gruppkanal()}</th>
							</tr>
						</thead>
						<tbody>
							<tr>
							<td colspan="3" class="py-1.5 text-xs font-semibold text-neutral-500 uppercase tracking-wide">{m.page_profile_notifs_bookings_group()}</td>
							</tr>
							{#each allBookingEvents.filter((r) => !managerOnlyKeys.has(r.key)) as row}
								{@const ep = groupNotifDefaults[row.key]}
								{@const sysEp = groupSysDefaults[row.key]}
								{@const policy = ep?.personal_email_policy ?? ''}
								{@const grEnabled = ep?.gruppkanal}
								<tr class="border-t border-neutral-100">
									<td class="py-1.5 pr-3">{row.label()}</td>
									<td class="py-1.5 px-2">
										{#if row.key === 'booking_rejected'}
											<div class="text-center text-neutral-400">–</div>
										{:else}
										<div class="flex gap-1 justify-center">
									{#each [['always', m.page_profile_teams_notif_personal_always()], ['if_no_broadcast', m.page_profile_group_defaults_notif_personal_prefer_broadcast()], ['never', m.page_profile_teams_notif_personal_never()]] as [val, label]}
												<button
													onclick={() => saveGroupDefaults({
														defaults: {
															...groupNotifDefaults,
															[row.key]: {
																...groupNotifDefaults[row.key] ?? {},
																personal_email_policy: val as 'always' | 'if_no_broadcast' | 'never'
															}
														}
													})}
													class="px-2 py-0.5 text-xs rounded border {(policy || sysEp?.personal_email_policy || 'if_no_broadcast') === val
														? 'bg-blue-700 text-white border-blue-700'
														: 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
												>{label}</button>
											{/each}
										</div>
										{/if}
									</td>
									<td class="py-1.5 px-3 text-center">
										<input
											type="checkbox"
											checked={grEnabled ?? sysEp?.gruppkanal ?? true}
											onchange={(e) => saveGroupDefaults({
												defaults: {
													...groupNotifDefaults,
													[row.key]: {
														...groupNotifDefaults[row.key] ?? {},
														gruppkanal: e.currentTarget.checked
													}
												}
											})}
											class="h-4 w-4 accent-blue-700"
										/>
									</td>
								</tr>
							{/each}
							<tr>
							<td colspan="3" class="pt-3 pb-1.5 text-xs font-semibold text-neutral-500 uppercase tracking-wide">{m.page_profile_notif_defaults_section_manager()}</td>
							</tr>

							{#each [
								...allBookingEvents.filter((r) => managerOnlyKeys.has(r.key)),
								...allIssueEvents
							] as row}
								{@const ep = groupNotifDefaults[row.key]}
								{@const sysEp = groupSysDefaults[row.key]}
								{@const policy = ep?.personal_email_policy ?? ''}
								{@const grEnabled = ep?.gruppkanal}
								<tr class="border-t border-neutral-100">
									<td class="py-1.5 pr-3">{row.label()}</td>
									<td class="py-1.5 px-2">
										<div class="flex gap-1 justify-center">
									{#each [['always', m.page_profile_teams_notif_personal_always()], ['if_no_broadcast', m.page_profile_group_defaults_notif_personal_prefer_broadcast()], ['never', m.page_profile_teams_notif_personal_never()]] as [val, label]}
												<button
													onclick={() => saveGroupDefaults({
														defaults: {
															...groupNotifDefaults,
															[row.key]: {
																...groupNotifDefaults[row.key] ?? {},
																personal_email_policy: val as 'always' | 'if_no_broadcast' | 'never'
															}
														}
													})}
													class="px-2 py-0.5 text-xs rounded border {(policy || sysEp?.personal_email_policy || 'if_no_broadcast') === val
														? 'bg-blue-700 text-white border-blue-700'
														: 'bg-white text-neutral-600 border-neutral-300 hover:border-blue-400'}"
												>{label}</button>
											{/each}
										</div>
									</td>
									<td class="py-1.5 px-3 text-center">
										<input
											type="checkbox"
											checked={grEnabled ?? sysEp?.gruppkanal ?? true}
											onchange={(e) => saveGroupDefaults({
												defaults: {
													...groupNotifDefaults,
													[row.key]: {
														...groupNotifDefaults[row.key] ?? {},
														gruppkanal: e.currentTarget.checked
													}
												}
											})}
											class="h-4 w-4 accent-blue-700"
										/>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<div class="mt-4 pt-3 border-t flex flex-wrap items-center gap-3">
					<button
						onclick={forceNotificationDefaults}
						disabled={forceDefaultsRunning}
						class="text-sm text-orange-700 border border-orange-200 bg-orange-50 rounded px-3 py-1.5 hover:bg-orange-100 disabled:opacity-50"
					>{forceDefaultsRunning ? m.btn_saving() : m.page_profile_notif_force_defaults_btn()}</button>
					<span class="text-xs text-neutral-400">{m.page_profile_notif_force_defaults_help()}</span>
				</div>
			</section>

			<!-- Broken article links: keep visible at the bottom when there are no active failures -->
			{#if !hasActiveFailures}
				{@render brokenLinksSection()}
			{/if}
		{/if}
	</div>
{/if}

{#snippet brokenLinksSection()}
	<section class="mb-6 border rounded-lg p-4">
		<div class="flex items-center justify-between mb-1">
			<h3 class="font-medium">{m.page_profile_links_section()}</h3>
			<button type="button" onclick={checkArticleLinks} disabled={checkingLinks} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
				{checkingLinks ? m.page_profile_links_checking() : m.page_profile_links_check_now()}
			</button>
		</div>
		<p class="text-xs text-neutral-500 mb-3">{m.page_profile_links_help()}</p>
		{#if linkCheckMessage}
			<p class="text-sm text-green-600 mb-2">{linkCheckMessage}</p>
		{/if}
		{#if linkCheckError}
			<p class="text-sm text-red-600 mb-2">{linkCheckError}</p>
		{/if}
		{#if brokenLinks.length === 0}
			<p class="text-sm text-neutral-500">{m.page_profile_links_empty()}</p>
		{:else}
			<ul class="space-y-2">
				{#each brokenLinks as link (link.id)}
					<li class="border border-neutral-200 rounded-lg p-3 space-y-1.5 text-sm {link.acknowledged ? 'text-neutral-400' : ''}">
						<div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
							{#if link.article_id}
								<a href={`/articles/${link.article_id}/edit`} class="font-medium text-blue-700 hover:underline break-words">{link.article_name}</a>
							{:else}
								<a href={`/browse?search=${encodeURIComponent(link.article_name)}`} class="font-medium text-blue-700 hover:underline break-words">{link.article_name}</a>
							{/if}
						</div>

						<div class="min-w-0">
							<a href={link.url} target="_blank" rel="noopener noreferrer" class="text-blue-700 hover:underline break-all">{link.label}</a>
							<p class="text-xs text-neutral-400 break-all">{link.url}</p>
						</div>

						<div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
							<span class="text-xs font-medium text-neutral-500">{m.page_profile_links_col_error()}:</span>
							<span class="text-neutral-600 break-words">
								{link.last_error}
								{#if link.last_http_status !== null}
									<span class="text-neutral-400"> ({link.last_http_status})</span>
								{/if}
							</span>
						</div>

						<div class="flex flex-wrap items-center justify-between gap-2">
							<span class="text-xs text-neutral-500">
								{m.page_profile_links_col_checked()}: {link.last_checked_at ? new Date(link.last_checked_at).toLocaleString() : m.page_profile_links_never()}
							</span>
							{#if link.acknowledged}
								<span class="flex items-center gap-2 shrink-0">
									<span class="text-xs text-neutral-400">{m.page_profile_links_acknowledged()}</span>
									<button type="button" onclick={() => undoLinkWorking(link.id)} class="text-xs text-blue-700 hover:underline">{m.page_profile_links_undo()}</button>
								</span>
							{:else}
								<button type="button" onclick={() => markLinkWorking(link.id)} class="text-xs text-blue-700 hover:underline shrink-0">{m.page_profile_links_mark_working()}</button>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/snippet}
