<script lang="ts">
	import {
		createApiClient,
		ApiError,
		type ImportAction,
		type ImportConfirmResponse,
		type ImportPreviewResponse
	} from '#lib/api/client.ts';
	import { downloadBlob } from '#lib/download.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';

	const api = createApiClient();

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
</script>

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
