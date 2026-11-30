<script lang="ts">
	import BookPage from '#lib/components/BookPage.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

{#key data.existing?.booking.id ?? 'new'}
	<BookPage {data} />
{/key}
