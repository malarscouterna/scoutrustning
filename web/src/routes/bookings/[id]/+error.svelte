<script lang="ts">
	import { page } from '$app/state';
	import * as m from '#lib/paraglide/messages.js';

	let heading = $derived(page.status === 404 ? m.error_not_found() : m.page_booking_no_access_heading());
	let body = $derived(
		page.status === 403
			? m.page_booking_no_access()
			: page.status === 404
				? m.error_booking_not_found()
				: m.error_generic()
	);
</script>

<div class="max-w-4xl mx-auto p-4">
	<h1 class="text-heading-sm font-bold mb-2">{heading}</h1>
	<p class="text-neutral-600 mb-4">{body}</p>
	<a href="/bookings" class="text-sm text-blue-700 underline">{m.page_bookings_heading()}</a>
</div>
