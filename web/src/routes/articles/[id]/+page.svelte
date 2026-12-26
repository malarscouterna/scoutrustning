<script lang="ts">
	import { createApiClient, type ArticleEvent, type EquipmentPackage } from '#lib/api/client.ts';
	import { productName } from '#lib/articles.ts';
	import { groupKey, inBookingCounts } from '#lib/catalog.ts';
	import { translateError } from '#lib/errors.ts';
	import { msg } from '#lib/msg.ts';
	import { articleStatusColors, articleEventTypeColors } from '#lib/styles.ts';
	import { hasRole, canBook, canManagePackages } from '#lib/user.ts';
	import { page } from '$app/state';
	import { refreshAll } from '$app/navigation';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import ReportIssueSheet from '#lib/components/ReportIssueSheet.svelte';
	import IssueCard from '#lib/components/IssueCard.svelte';
	import ArticleEventHistory from '#lib/components/ArticleEventHistory.svelte';
	import ImageViewer from '#lib/components/ImageViewer.svelte';
	import ImageUpload from '#lib/components/ImageUpload.svelte';
	import ImageAttachInput from '#lib/components/ImageAttachInput.svelte';
	import ArticleLinks from '#lib/components/ArticleLinks.svelte';
	import AddToPackageSheet from '#lib/components/AddToPackageSheet.svelte';
	import PackageLineEditor from '#lib/components/PackageLineEditor.svelte';
	import PackageViewDialog from '#lib/components/PackageViewDialog.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	let isManager = $derived(hasRole(page.data.user, 'equipment_manager'));
	let user = $derived(page.data.user);
	let article = $derived(data.article);
	let groupArticles = $derived(data.groupArticles);
	let isQuantityTracked = $derived(!article.individually_tracked && groupArticles !== null);
	let statusOverride = $state<string | null>(null);
	let effectiveStatus = $derived(statusOverride ?? article.status);
	let imageIds = $state<string[]>([]);

	$effect(() => {
		imageIds = article.image_ids ?? [];
	});

	// Packages (the user may see) that contain this product at this location.
	let product = $derived(productName(article));
	let containingPackages = $derived(
		data.packages
			.map((pkg) => ({
				pkg,
				line: pkg.items.find((i) => i.commercial_name === product && i.location_id === article.location_id)
			}))
			.filter((entry): entry is { pkg: EquipmentPackage; line: NonNullable<typeof entry.line> } => entry.line !== undefined)
	);
	let productArchived = $derived(
		isQuantityTracked && groupArticles
			? groupArticles.every((a) => a.status === 'archived')
			: article.status === 'archived'
	);
	let canAddToPackage = $derived(canManagePackages(page.data.user) && !productArchived);
	let addingToPackage = $state(false);
	let viewingPackageId = $state<string | null>(null);
	let viewingPackage = $derived(data.packages.find((p) => p.id === viewingPackageId) ?? null);
	// Changing an existing line is allowed for archived products too.
	let viewingLine = $derived(containingPackages.find((e) => e.pkg.id === viewingPackageId)?.line ?? null);
	let packageMessage = $state('');

	async function packageLineSaved(pkg: EquipmentPackage, removed: boolean) {
		await refreshAll();
		if (removed) viewingPackageId = null;
		packageMessage = removed
			? m.package_line_removed({ kit: pkg.name })
			: m.package_line_quantity_saved({ kit: pkg.name });
		setTimeout(() => (packageMessage = ''), 4000);
	}

	let reporting = $state(false);
	let message = $state('');
	let addingToCart = $state(false);
	let canBookArticles = $derived(canBook(page.data.user));

	// How many of this product the active booking already holds.
	let inBooking = $state(0);
	let addError = $state('');

	$effect(() => {
		const _ = cart.refreshSignal;
		const id = cart.id;
		const key = groupKey({ commercial_name: product, location_id: article.location_id });
		inBooking = 0;
		addError = '';
		if (!id) return;
		let cancelled = false;
		api
			.getBooking(id)
			.then(({ items }) => {
				if (!cancelled) inBooking = inBookingCounts(items).get(key) ?? 0;
			})
			.catch(() => { /* the count is only informative */ });
		return () => {
			cancelled = true;
		};
	});

	async function addToCart() {
		if (!cart.id) return;
		addingToCart = true;
		addError = '';
		try {
			await api.addBookingItems(cart.id, product, 1, article.location_name);
			message = m.page_article_added_to_booking();
			cart.refresh(); // Notify FloatingCart to reload
			setTimeout(() => message = '', 3000);
		} catch (e) {
			addError = translateError(e);
		}
		addingToCart = false;
	}

	// Group status summary for quantity tracked
	let statusSummary = $derived.by(() => {
		if (!groupArticles) return [];
		const counts = new Map<string, number>();
		for (const a of groupArticles) {
			counts.set(a.status, (counts.get(a.status) ?? 0) + 1);
		}

		const order = [
			'ok',
			'reported_usable',
			'incoming',
			'reported_unusable',
			'under_repair',
			'lost',
			'archived'
		];

		return order.filter((s) => counts.has(s)).map((s) => ({ status: s, count: counts.get(s)! }));
	});

	// Aggregated purchase info for quantity tracked
	let purchaseOverview = $derived.by(() => {
		if (!groupArticles) return null;
		const dates = groupArticles.filter((a) => a.purchase_date).map((a) => a.purchase_date!);
		const prices = groupArticles.filter((a) => a.purchase_price).map((a) => a.purchase_price!);
		if (dates.length === 0 && prices.length === 0) return null;
		const uniqueDates = [...new Set(dates)].sort();
		const uniquePrices = [...new Set(prices)].sort();
		return { dates: uniqueDates, prices: uniquePrices };
	});

	// Group events: loading state
	let groupEvents = $state<ArticleEvent[]>([]);
	let groupEventsHasMore = $state(false);
	let groupEventsLoading = $state(true);
	let groupEventsShowAll = $state(false);

	async function loadGroupEvents(limit?: number) {
		groupEventsLoading = true;
		try {
			const result = await api.listArticleGroupEvents(article.id, limit);
			groupEvents = result.events;
			groupEventsHasMore = result.has_more;
			groupEventsShowAll = !limit;
		} catch {
			// ignore
		} finally {
			groupEventsLoading = false;
		}
	}

	$effect(() => {
		if (isQuantityTracked) {
			loadGroupEvents(6);
		}
	});

	function formatEventMeta(event: ArticleEvent): string {
		const meta = event.metadata ?? {};
		if (meta.old_count && meta.new_count) return `${meta.old_count} → ${meta.new_count}`;
		if (meta.new_status && meta.old_status) {
			return `${msg(`article_status_${meta.old_status}`) ?? meta.old_status} → ${msg(`article_status_${meta.new_status}`) ?? meta.new_status}`;
		}
		return '';
	}

	interface CollapsedEvent {
		event: ArticleEvent;
		count: number;
	}

	function collapseEvents(events: ArticleEvent[]): CollapsedEvent[] {
		const result: CollapsedEvent[] = [];
		for (const e of events) {
			const prev = result[result.length - 1];
			if (prev
				&& e.event_type !== 'note'
				&& prev.event.event_type === e.event_type
				&& prev.event.actor_name === e.actor_name
				&& formatEventMeta(prev.event) === formatEventMeta(e)
				&& Math.abs(new Date(prev.event.created_at).getTime() - new Date(e.created_at).getTime()) < 60_000
			) {
				prev.count++;
			} else {
				result.push({ event: e, count: 1 });
			}
		}
		return result;
	}

	let collapsedGroupEvents = $derived(collapseEvents(groupEvents));

	let noteText = $state('');
	let noteSaving = $state(false);
	let noteImageIds = $state<string[]>([]);
	let historyKey = $state(0);

	async function addNote() {
		if (!noteText.trim()) return;
		noteSaving = true;
		try {
			await api.addArticleNote(article.id, noteText.trim(), noteImageIds.length ? noteImageIds : undefined);
			noteText = '';
			noteImageIds = [];
			if (isQuantityTracked) {
				await loadGroupEvents(groupEventsShowAll ? undefined : 6);
			} else {
				historyKey++;
			}
		} catch {
			// ignore
		} finally {
			noteSaving = false;
		}
	}

	function handleIssueReported() {
		reporting = false;
		message = m.page_browse_issue_reported();
		setTimeout(() => message = '', 4000);
	}
</script>

<div class="max-w-2xl mx-auto p-4">
	{#if cart.active && canBookArticles}
		<div class="mt-3">
			<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
			<scout-button
				type="button"
				variant="primary"
				disabled={addingToCart ? true : undefined}
				onclick={addToCart}
			>
				{addingToCart ? '...' : m.page_article_btn_add_to_booking()}
			</scout-button>
			{#if inBooking > 0}
				<p class="text-sm font-medium text-blue-700 mt-1">{m.booking_already_count({ count: String(inBooking) })}</p>
			{/if}
			{#if addError}
				<p class="text-sm text-red-700 mt-1" role="alert">{addError}</p>
			{/if}
		</div>
	{/if}

	{#if message}
		<div class="bg-green-50 border border-green-200 rounded p-3 mt-4 text-green-800 text-sm">{message}</div>
	{/if}

	<div class="mt-4 mb-6">
		{#if imageIds.length > 0}
			<div class="mb-4">
				<ImageViewer
					imageIds={imageIds}
					alt={article.commercial_name || article.common_name}
					commercialName={article.commercial_name}
					locationId={article.location_id}
					showMeta
					userId={user?.member_id ?? ''}
					isManager={isManager}
				/>
			</div>
		{/if}
		{#if article.commercial_name && article.location_id}
			<ImageUpload
				commercialName={article.commercial_name}
				locationId={article.location_id}
				imageIds={imageIds}
				userName={user?.name ?? ''}
				userGroup={user?.group_name ?? ''}
				onUpdate={(ids) => imageIds = ids}
			/>
		{/if}
		<div class="flex flex-wrap items-center gap-3 mb-2">
			{#if isQuantityTracked}
				<h1 class="text-heading-sm font-bold">{article.commercial_name || article.common_name}</h1>
			{:else}
				<h1 class="text-heading-sm font-bold">{article.common_name}</h1>
				<span class="text-sm px-2 py-0.5 rounded {articleStatusColors[effectiveStatus] ?? 'bg-neutral-100'}">
					{msg(`article_status_${effectiveStatus}`) ?? effectiveStatus}
				</span>
			{/if}
		</div>

		{#if !isQuantityTracked && article.commercial_name}
			<p class="text-neutral-600 mb-1">{article.commercial_name}</p>
		{/if}

		<div class="flex flex-wrap gap-x-4 gap-y-1 text-sm text-neutral-500 mb-4">
			<span>{article.category_name}</span>
			<span>{article.location_name}</span>
			{#if article.place}
				<span>{article.place}</span>
			{/if}
		</div>

		{#if isQuantityTracked && groupArticles}
			<div class="mb-4">
				<h2 class="text-sm font-medium text-neutral-600 mb-1">{m.lbl_status()} ({groupArticles.length} {m.common_unit_count()})</h2>
				<div class="flex flex-wrap gap-2">
					{#each statusSummary as { status, count }}
						<span class="text-xs px-2 py-0.5 rounded {articleStatusColors[status] ?? 'bg-neutral-100'}">
							{count} {msg(`article_status_${status}`) ?? status}
						</span>
					{/each}
				</div>
			</div>
		{/if}

		{#if article.description}
			<div class="mb-4">
				<h2 class="text-sm font-medium text-neutral-600 mb-1">{m.lbl_description()}</h2>
				<p class="text-sm">{article.description}</p>
			</div>
		{/if}

		{#if article.instructions}
			<div class="mb-4">
				<h2 class="text-sm font-medium text-neutral-600 mb-1">{m.lbl_instructions()}</h2>
				<p class="text-sm">{article.instructions}</p>
			</div>
		{/if}

		{#if article.links?.length}
			<section class="mb-4">
				<ArticleLinks links={article.links} />
			</section>
		{/if}

		{#if packageMessage}
			<p class="bg-green-50 border border-green-200 rounded p-2 mb-4 text-green-800 text-sm" role="status">{packageMessage}</p>
		{/if}

		{#if containingPackages.length > 0}
			<section class="mb-4">
				<h2 class="text-sm font-medium text-neutral-600 mb-1">{m.page_article_in_packages()}</h2>
				<ul class="flex flex-wrap gap-2">
					{#each containingPackages as { pkg, line } (pkg.id)}
						<li>
							<button
								type="button"
								onclick={() => (viewingPackageId = pkg.id)}
								class="inline-flex items-center gap-1.5 rounded-full border border-neutral-300 px-3 py-1 text-xs text-neutral-700 hover:bg-neutral-50"
							>
								<span>{pkg.name}</span>
								<span class="text-neutral-500">× {line.quantity}</span>
							</button>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		<div class="flex flex-wrap gap-x-6 gap-y-2 text-sm text-neutral-500 mb-4">
			<span>{article.individually_tracked ? m.page_article_tracking_individual() : m.page_article_tracking_count()}</span>
			<span>{m.page_article_approval_label()} {msg(`article_approval_${article.approval_level}`) ?? article.approval_level}</span>
			{#if isQuantityTracked && purchaseOverview}
				{#if purchaseOverview.dates.length > 0}
					<span>{m.page_article_purchased_label()} {purchaseOverview.dates.join(', ')}</span>
				{/if}
				{#if purchaseOverview.prices.length > 0}
					<span>{purchaseOverview.prices.join(', ')} kr</span>
				{/if}
			{:else}
				{#if article.purchase_date}
					<span>{m.page_article_purchased_label()} {article.purchase_date}</span>
				{/if}
				{#if article.purchase_price}
					<span>{article.purchase_price} kr</span>
				{/if}
			{/if}
		</div>

		{#if isManager && article.manager_notes}
			<div class="mb-4 bg-amber-50 border border-amber-200 rounded p-3">
				<h2 class="text-sm font-medium text-amber-800 mb-1">{m.page_article_internal_notes()}</h2>
				<p class="text-sm text-amber-900">{article.manager_notes}</p>
			</div>
		{/if}

		<div class="flex flex-wrap gap-2 mb-6">
			<button onclick={() => reporting = !reporting} class="text-sm text-blue-700 underline">
				{reporting ? m.btn_cancel() : m.page_article_btn_report()}
			</button>
			{#if canAddToPackage}
				<button type="button" onclick={() => (addingToPackage = true)} class="text-sm text-blue-700 underline">{m.package_add_btn()}</button>
			{/if}
			{#if isManager}
				<a href="/articles/{article.id}/edit{isQuantityTracked ? '?group=true' : ''}" class="inline-flex items-center gap-1 text-xs text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-2 py-1 hover:bg-neutral-100">{m.page_article_edit_heading()} ›</a>
				{#if article.individually_tracked}
					<a href="/articles/new?from={encodeURIComponent(article.commercial_name)}&location={article.location_id}" class="inline-flex items-center gap-1 text-xs text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-2 py-1 hover:bg-neutral-100">{m.page_browse_btn_add_another()}</a>
				{/if}
			{/if}
		</div>

		{#if addingToPackage && user}
			<AddToPackageSheet
				{user}
				commercialName={product}
				locationId={article.location_id}
				locationName={article.location_name}
				onSaved={() => void refreshAll()}
				onClose={() => (addingToPackage = false)}
			/>
		{/if}

		{#if viewingPackage}
			<PackageViewDialog pkg={viewingPackage} onClose={() => (viewingPackageId = null)}>
				{#snippet actions()}
					{#if viewingPackage && viewingLine && canManagePackages(page.data.user)}
						<PackageLineEditor
							packageId={viewingPackage.id}
							packageName={viewingPackage.name}
							commercialName={product}
							locationId={article.location_id}
							locationName={article.location_name}
							quantity={viewingLine.quantity}
							onSaved={packageLineSaved}
						/>
					{/if}
				{/snippet}
			</PackageViewDialog>
		{/if}

		<ReportIssueSheet
			articleId={article.id}
			articleName={article.common_name || article.commercial_name}
			open={reporting}
			isQuantityTracked={isQuantityTracked}
			groupTotal={groupArticles?.filter((a) => a.status !== 'archived').length ?? 0}
			onReported={handleIssueReported}
			onClose={() => reporting = false}
		/>
	</div>

	<div class="flex gap-2 mb-2">
		<input
			type="text"
			bind:value={noteText}
			placeholder={m.page_article_comment_placeholder()}
			onkeydown={(e) => e.key === 'Enter' && addNote()}
			class="border rounded px-2 py-1.5 text-sm flex-1"
		/>
		<button onclick={addNote} disabled={noteSaving || !noteText.trim()} class="text-sm bg-blue-600 text-white px-3 py-1.5 rounded hover:bg-blue-700 disabled:opacity-50">
			{noteSaving ? '...' : m.btn_save()}
		</button>
	</div>
	<div class="mb-4">
		<ImageAttachInput bind:imageIds={noteImageIds} />
	</div>

	{#if data.activeIssues.length > 0}
		<div class="mb-4">
			<h2 class="font-medium mb-2">{m.page_article_active_issues()}</h2>
			<div class="space-y-2">
				{#each data.activeIssues as issue}
					<IssueCard issue={issue} />
				{/each}
			</div>
		</div>
	{/if}

	<h2 class="font-medium mb-2">{m.page_article_history_heading()}</h2>
	{#if isQuantityTracked}
		{#if groupEventsLoading}
			<p class="text-xs text-neutral-400 py-1">{m.article_history_loading()}</p>
		{:else if groupEvents.length === 0}
			<p class="text-xs text-neutral-400 py-1">{m.article_history_empty()}</p>
		{:else}
			<div class="space-y-1.5 mt-1">
				{#each collapsedGroupEvents as { event, count }}
					<div class="text-xs">
						<div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
							<span class="text-neutral-400 shrink-0">{new Date(event.created_at).toLocaleDateString('sv')}</span>
							<span class="font-medium {articleEventTypeColors[event.event_type] ?? 'text-neutral-700'}">{msg(`event_type_${event.event_type}`) ?? event.event_type}{#if count > 1} ×{count}{/if}</span>
							{#if formatEventMeta(event)}<span class="text-neutral-500">{formatEventMeta(event)}</span>{/if}
							<span class="text-neutral-400 shrink-0">{event.actor_name}</span>
						</div>
						{#if event.description}
							<p class="text-neutral-600 mt-0.5 pl-0.5">{event.description}</p>
						{/if}
					</div>
				{/each}
			</div>
			{#if groupEventsHasMore && !groupEventsShowAll}
				<button
					class="text-xs text-blue-600 hover:text-blue-800 mt-2 cursor-pointer"
					onclick={() => loadGroupEvents()}
				>
					{m.article_history_show_all()}
				</button>
			{/if}
		{/if}
	{:else}
		{#key historyKey}
			<ArticleEventHistory articleId={article.id} />
		{/key}
	{/if}
</div>
