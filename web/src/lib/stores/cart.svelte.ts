import { browser } from '$app/env';

const STORAGE_KEY = 'active-booking-id';

let activeBookingId = $state<string | null>(null);
let refreshVersion = $state(0);
let hydrated = false;

export const cart = {
	get id() {
		return activeBookingId;
	},
	get active() {
		return activeBookingId !== null;
	},
	get refreshSignal() {
		return refreshVersion;
	},
	/** Restore the persisted cart once, on the client after hydration. */
	hydrate() {
		if (hydrated || !browser) return;
		hydrated = true;
		const stored = localStorage.getItem(STORAGE_KEY);
		if (stored) activeBookingId = stored;
	},
	activate(bookingId: string) {
		hydrated = true;
		activeBookingId = bookingId;
		if (browser) localStorage.setItem(STORAGE_KEY, bookingId);
	},
	clear() {
		hydrated = true;
		activeBookingId = null;
		if (browser) localStorage.removeItem(STORAGE_KEY);
	},
	refresh() {
		refreshVersion++;
	}
};
