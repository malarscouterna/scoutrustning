<script lang="ts">
	import { createApiClient, type Article, type ArticleEvent } from '#lib/api/client.ts';
	import ArticleEventHistory from '#lib/components/ArticleEventHistory.svelte';
	import ArticleLinks from '#lib/components/ArticleLinks.svelte';
	import ImageViewer from '#lib/components/ImageViewer.svelte';
	import { ARTICLE_STATUS_ORDER } from '#lib/articles.ts';
	import { isPreApproved, sortArticlesForDisplay, type EquipmentGroup } from '#lib/equipment.ts';
	import { articleStatusColors } from '#lib/styles.ts';
	import { msg } from '#lib/msg.ts';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		group: EquipmentGroup;
		/** Whether to render the gallery at all. */
		showImage: boolean;
		/** Skip the first image, which is already shown on the grid card. */
		skipFirstImage?: boolean;
		/** Show the category/location/approval/availability metadata line. */
		showMetadata?: boolean;
		cartActive?: boolean;
		cartAvailable?: number;
		/** How many of the group the active booking holds, and which articles it has. */
		inCart?: number;
		cartArticleIds?: Set<string>;
		access: string;
		managerMode: boolean;
		isManager: boolean;
		selectedArticles: Set<string>;
		onToggleSelectArticle: (id: string) => void;
		onReport: (article: {
			id: string;
			name: string;
			isQuantityTracked?: boolean;
			groupTotal?: number;
		}) => void;
	}

	let {
		group,
		showImage,
		skipFirstImage = false,
		showMetadata = false,
		cartActive = false,
		cartAvailable = 0,
		inCart = 0,
		cartArticleIds = new Set<string>(),
		access,
		managerMode,
		isManager,
		selectedArticles,
		onToggleSelectArticle,
		onReport
	}: Props = $props();

	const api = createApiClient();
	const dateLocale = page.data.user?.language === 'en' ? 'en-GB' : 'sv-SE';

	let showHistoryFor = $state<string | null>(null);
	let showIssueHistoryFor = $state<string | null>(null);
	let issueHistory = $state<Map<string, { events: ArticleEvent[]; loading: boolean }>>(new Map());
	let latestComments = $state<Map<string, string>>(new Map());
	let expandedDescription = $state(false);

	let representative = $derived(group.articles[0]);
	let galleryImageIds = $derived(
		skipFirstImage
			? (representative?.image_ids?.slice(1) ?? [])
			: (representative?.image_ids ?? [])
	);
	let hasTextInfo = $derived(
		!!(
			representative?.description ||
			representative?.instructions ||
			(representative?.links?.length ?? 0) > 0 ||
			(isManager && representative?.manager_notes)
		)
	);
	let approvalPill = $derived.by(() => {
		if (cartActive) {
			return isPreApproved(group.approvalLevel, access)
				? {
						label: m.page_browse_approval_preapproved(),
						className: 'bg-green-100 text-green-800'
					}
				: {
						label: m.page_browse_approval_requires(),
						className: 'bg-red-100 text-red-800'
					};
		}
		if (group.approvalLevel === 'high') {
			return {
				label: m.page_browse_approval_dot_high(),
				className: 'bg-red-100 text-red-800'
			};
		}
		if (group.approvalLevel === 'low') {
			return {
				label: m.page_browse_approval_dot_low(),
				className: 'bg-orange-100 text-orange-800'
			};
		}
		return {
			label: m.page_browse_approval_dot_none(),
			className: 'bg-green-100 text-green-800'
		};
	});
	let availabilityBadgeClass = $derived(
		group.individuallyTracked ? 'bg-blue-600 text-white' : 'bg-blue-100 text-blue-800'
	);
	let availabilityText = $derived(
		cartActive
			? [
					inCart > 0 ? m.booking_already_count({ count: String(inCart) }) : '',
					m.availability_remaining_count({ count: String(cartAvailable) })
				]
					.filter(Boolean)
					.join(' · ')
			: group.individuallyTracked
				? m.page_browse_available_individual({
						available: String(group.availableCount),
						total: String(group.nonArchivedCount)
					})
				: m.page_browse_available_quantity({
						available: String(group.availableCount),
						total: String(group.nonArchivedCount)
					})
	);

	let stateRows = $derived(groupByState(group.articles));
	let sortedArticles = $derived(sortArticlesForDisplay(group.articles));

	onMount(() => {
		void fetchLatestComments();
	});

	async function fetchLatestComments() {
		const needsFetch = group.articles.filter(
			(article) => article.status !== 'ok' && !latestComments.has(article.id)
		);

		const results = await Promise.all(
			needsFetch.map(async (article) => {
				try {
					const { events } = await api.listArticleEvents(article.id);
					const issueEvent = events.find(
						(event) => event.event_type === 'issue_reported' || event.event_type === 'status_change'
					);
					return [article.id, issueEvent?.description ?? ''] as const;
				} catch {
					return [article.id, ''] as const;
				}
			})
		);
		const next = new Map(latestComments);
		for (const [id, comment] of results) {
			if (comment) next.set(id, comment);
		}
		latestComments = next;
	}

	async function toggleIssueHistory(
		articleId: string,
		groupMode = false,
		groupArticleId = articleId
	) {
		if (showIssueHistoryFor === articleId) {
			showIssueHistoryFor = null;
			return;
		}
		showIssueHistoryFor = articleId;
		if (issueHistory.has(articleId)) return;
		const next = new Map(issueHistory);
		next.set(articleId, { events: [], loading: true });
		issueHistory = next;
		try {
			const { events } = groupMode
				? await api.listArticleGroupEvents(groupArticleId)
				: await api.listArticleEvents(articleId);
			// Show events since the last time status was set to ok (current issue cycle).
			const filtered: ArticleEvent[] = [];
			for (const event of events) {
				const metadata = event.metadata ?? {};
				if (metadata.new_status === 'ok') break;
				filtered.push(event);
			}
			const updated = new Map(issueHistory);
			updated.set(articleId, { events: filtered, loading: false });
			issueHistory = updated;
		} catch {
			const updated = new Map(issueHistory);
			updated.set(articleId, { events: [], loading: false });
			issueHistory = updated;
		}
	}

	function formatDate(iso: string): string {
		// Pin the zone so SSR and the browser render the same date for date-only
		// values (which parse as UTC midnight) and so users in other zones do not
		// see the previous day.
		return new Date(iso).toLocaleDateString(dateLocale, {
			day: 'numeric',
			month: 'short',
			timeZone: 'Europe/Stockholm'
		});
	}

	function bookingLabel(article: Article): string | null {
		// The booking's own reservation must not read as someone else's.
		if (cartActive && cartArticleIds.has(article.id)) return m.booking_this_booking();
		if (!article.current_booking_id) {
			// Draft/submitted reservations are deliberately not exposed through
			// current_booking_*, but they still make the unit unavailable. Explain
			// the missing availability without revealing the pending team.
			if (
				article.is_available_on === false &&
				(article.status === 'ok' || article.status === 'reported_usable')
			) {
				return m.page_browse_booking_reserved_pending();
			}
			return null;
		}
		const team = article.current_booking_team_name ?? m.page_browse_unknown_team();
		const endDate = article.current_booking_end_date
			? formatDate(article.current_booking_end_date)
			: '?';
		if (article.current_booking_status === 'picked_up') {
			return m.page_browse_booking_loaned({ team, date: endDate });
		}
		return m.page_browse_booking_reserved({ team, date: endDate });
	}

	function expectedDateLabel(article: Article): string | null {
		if (!article.expected_available_date) return null;
		if (article.status === 'incoming') {
			return m.page_browse_expected_delivery({ date: formatDate(article.expected_available_date) });
		}
		if (article.status === 'under_repair') {
			return m.page_browse_expected_repair({ date: formatDate(article.expected_available_date) });
		}
		return null;
	}

	interface StateRow {
		key: string;
		status: string;
		count: number;
		bookingInfo: string | null;
		expectedDate: string | null;
		articleIds: string[];
	}

	function groupByState(items: Article[]): StateRow[] {
		const map = new Map<string, StateRow>();
		for (const article of items) {
			const booking = bookingLabel(article);
			const expected = expectedDateLabel(article);
			const key = `${article.status}||${booking ?? ''}||${expected ?? ''}`;
			const existing = map.get(key);
			if (existing) {
				existing.count++;
				existing.articleIds.push(article.id);
			} else {
				map.set(key, {
					key,
					status: article.status,
					count: 1,
					bookingInfo: booking,
					expectedDate: expected,
					articleIds: [article.id]
				});
			}
		}
		return [...map.values()].sort((a, b) => {
			const ai = ARTICLE_STATUS_ORDER.indexOf(
				a.status as (typeof ARTICLE_STATUS_ORDER)[number]
			);
			const bi = ARTICLE_STATUS_ORDER.indexOf(
				b.status as (typeof ARTICLE_STATUS_ORDER)[number]
			);
			if (ai !== bi) return ai - bi;
			const aBooked = a.bookingInfo ? 1 : 0;
			const bBooked = b.bookingInfo ? 1 : 0;
			return aBooked - bBooked;
		});
	}
</script>

{#if showMetadata}
	<p class="mb-2 flex flex-wrap items-center gap-2 text-xs text-neutral-500">
		<span>{group.categoryName} · {group.locationName}</span>
		<span class="rounded px-1.5 py-0.5 {approvalPill.className}">{approvalPill.label}</span>
		<span class="rounded px-1.5 py-0.5 {availabilityBadgeClass}">{availabilityText}</span>
	</p>
{/if}
{#if showImage && galleryImageIds.length > 0}
	<div class="mb-2">
		<ImageViewer
			imageIds={galleryImageIds}
			alt={representative.commercial_name || representative.common_name}
			commercialName={representative.commercial_name}
			locationId={representative.location_id}
		/>
	</div>
{/if}
{#if group.individuallyTracked}
	<div class="divide-y divide-neutral-200 text-sm">
		{#each sortedArticles as article (article.id)}
			<div class="py-2">
				<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
					{#if managerMode}
						<input
							type="checkbox"
							checked={selectedArticles.has(article.id)}
							onclick={() => onToggleSelectArticle(article.id)}
							class="shrink-0"
							aria-label={article.common_name}
						/>
					{/if}
					<a href="/articles/{article.id}" class="inline-flex items-center gap-1 text-xs font-medium text-blue-700 border border-blue-200 bg-blue-50 rounded px-2 py-0.5 hover:bg-blue-100">{article.common_name} ›</a>
					<span class="text-xs text-neutral-500">{article.place || '—'}</span>
					{#if article.status !== 'ok' || article.current_booking_id}
						<button
							type="button"
							onclick={() => toggleIssueHistory(article.id)}
							class="inline-block px-2 py-0.5 rounded text-xs cursor-pointer {articleStatusColors[article.status] ?? 'bg-neutral-100'}"
						>
							{msg(`article_status_${article.status}`) ?? article.status}
						</button>
					{:else}
						<span class="inline-block px-2 py-0.5 rounded text-xs {articleStatusColors[article.status] ?? 'bg-neutral-100'}">
							{msg(`article_status_${article.status}`) ?? article.status}
						</span>
					{/if}
					<span class="ml-auto flex gap-2 shrink-0">
						{#if isManager}
							<a href="/articles/{article.id}/edit" class="inline-flex items-center gap-1 text-xs text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-2 py-0.5 hover:bg-neutral-100">{m.page_browse_btn_edit_article()}</a>
						{/if}
						<button
							type="button"
							onclick={() => onReport({ id: article.id, name: article.common_name })}
							class="text-xs text-blue-700 underline"
						>
							{m.page_browse_btn_report()}
						</button>
						<button
							type="button"
							onclick={() => (showHistoryFor = showHistoryFor === article.id ? null : article.id)}
							class="text-xs text-neutral-500 underline"
						>
							{m.page_browse_btn_history()}
						</button>
					</span>
				</div>
				{#if bookingLabel(article)}
					<p class="text-xs text-purple-700 mt-0.5">{bookingLabel(article)}</p>
				{/if}
				{#if expectedDateLabel(article)}
					<p class="text-xs text-blue-600 mt-0.5">({expectedDateLabel(article)})</p>
				{/if}
				{#if latestComments.has(article.id) && showIssueHistoryFor !== article.id}
					<p class="text-xs text-neutral-500 mt-0.5 italic">“{latestComments.get(article.id)}”</p>
				{/if}
				{#if showIssueHistoryFor === article.id}
					{@const history = issueHistory.get(article.id)}
					{#if history?.loading}
						<p class="text-xs text-neutral-400 mt-1">{m.btn_loading()}</p>
					{:else if history && history.events.length > 0}
						<div class="mt-1 space-y-1">
							{#each history.events as event (event.id)}
								<div class="text-xs text-neutral-600">
									<span class="text-neutral-400">{new Date(event.created_at).toLocaleDateString(dateLocale, { timeZone: 'Europe/Stockholm' })} — {event.actor_name}</span>
									{#if event.description}<p class="italic mt-0.5">“{event.description}”</p>{/if}
								</div>
							{/each}
						</div>
					{/if}
				{/if}
			</div>
			{#if showHistoryFor === article.id}
				<div class="py-2">
					<ArticleEventHistory articleId={article.id} />
				</div>
			{/if}
		{/each}
	</div>
	{#if isManager}
		<div class="flex gap-2 pt-2 pb-1">
			{#if representative}
				<a
					href="/articles/new?from={encodeURIComponent(group.commercialName)}&location={representative.location_id}"
					class="inline-flex items-center gap-1 text-xs text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-2 py-1 hover:bg-neutral-100"
				>
					{m.page_browse_btn_add_another()}
				</a>
			{/if}
		</div>
	{/if}
	{#if hasTextInfo}
		{@render textInfo()}
	{/if}
{:else}
	<div class="space-y-1 py-1 text-sm">
		{#each stateRows as row (row.key)}
			{@const comment = row.articleIds.map((id) => latestComments.get(id)).find((value) => value)}
			{@const representativeId = row.articleIds[0]}
			<div class="flex items-start gap-2">
				{#if row.status !== 'ok' || row.bookingInfo}
					<button
						type="button"
						onclick={() => toggleIssueHistory(representativeId, true, group.representativeId)}
						class="inline-block px-2 py-0.5 rounded text-xs cursor-pointer {articleStatusColors[row.status] ?? 'bg-neutral-100'}"
					>
						×{row.count} {msg(`article_status_${row.status}`) ?? row.status}
					</button>
				{:else}
					<span class="inline-block px-2 py-0.5 rounded text-xs {articleStatusColors[row.status] ?? 'bg-neutral-100'}">
						×{row.count} {msg(`article_status_${row.status}`) ?? row.status}
					</span>
				{/if}
				<div class="min-w-0">
					{#if row.bookingInfo}
						<span class="text-xs text-purple-700">{row.bookingInfo}</span>
					{/if}
					{#if row.expectedDate}
						<span class="text-xs text-blue-600">({row.expectedDate})</span>
					{/if}
					{#if comment && showIssueHistoryFor !== representativeId}
						<p class="text-xs text-neutral-500 italic">“{comment}”</p>
					{/if}
					{#if showIssueHistoryFor === representativeId}
						{@const history = issueHistory.get(representativeId)}
						{#if history?.loading}
							<p class="text-xs text-neutral-400">{m.btn_loading()}</p>
						{:else if history && history.events.length > 0}
							<div class="space-y-1">
								{#each history.events as event (event.id)}
									<div class="text-xs text-neutral-600">
										<span class="text-neutral-400">{new Date(event.created_at).toLocaleDateString(dateLocale, { timeZone: 'Europe/Stockholm' })} — {event.actor_name}</span>
										{#if event.description}<p class="italic mt-0.5">“{event.description}”</p>{/if}
									</div>
								{/each}
							</div>
						{/if}
					{/if}
				</div>
			</div>
		{/each}
		<div class="flex flex-wrap items-center gap-2 pt-1">
			<a href="/articles/{group.representativeId}" class="inline-flex items-center gap-1 text-xs text-blue-700 border border-blue-200 bg-blue-50 rounded px-2 py-1 hover:bg-blue-100">{m.page_browse_btn_view_article()}</a>
			<button
				type="button"
				onclick={() =>
					onReport({
						id: group.representativeId,
						name: group.commercialName,
						isQuantityTracked: true,
						groupTotal: group.nonArchivedCount
					})}
				class="text-xs text-blue-700 underline"
			>
				{m.page_browse_btn_report()}
			</button>
			{#if isManager}
				<a href="/articles/{group.representativeId}/edit?group=true" class="inline-flex items-center gap-1 text-xs text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-2 py-1 hover:bg-neutral-100">{m.page_browse_btn_edit_article()}</a>
			{/if}
		</div>
	</div>
	{#if hasTextInfo}
		{@render textInfo()}
	{/if}
{/if}

{#snippet textInfo()}
	<div class="mb-2 space-y-1 text-xs text-neutral-600">
		{#if representative?.description}
			<button
				type="button"
				onclick={() => (expandedDescription = !expandedDescription)}
				class="text-left cursor-pointer max-w-full"
			>
				<span class={expandedDescription ? 'block' : 'line-clamp-2'}>{representative.description}</span>
			</button>
		{/if}
		{#if representative?.instructions}
			<button
				type="button"
				onclick={() => (expandedDescription = !expandedDescription)}
				class="text-left cursor-pointer max-w-full"
			>
				<span class="font-medium text-neutral-500">{m.lbl_instructions_colon()}</span>
				<span class={['mt-0.5', expandedDescription ? 'block' : 'line-clamp-2']}>{representative.instructions}</span>
			</button>
		{/if}
		<ArticleLinks links={representative?.links ?? []} />
		{#if isManager && representative?.manager_notes}
			<div class="bg-amber-50 border border-amber-200 rounded p-2">
				<span class="font-medium text-amber-700">{m.page_browse_internal_note()}</span>
				<p class="mt-0.5 text-amber-900">{representative.manager_notes}</p>
			</div>
		{/if}
	</div>
{/snippet}
