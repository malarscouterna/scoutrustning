import { browser } from '$app/env';

const STORAGE_KEY = 'active-booking-id';

let activeBookingId = $state<string | null>(null);
let refreshVersion = $state(0);
let hydrated = false;
// Set while a page holds unsaved edits of a booking.
let beforeSubmit: { bookingId: string; run: () => Promise<string> } | null = null;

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
	},
	/** Registers what must succeed before this booking is submitted; returns the unregister call. */
	onBeforeSubmit(bookingId: string, run: () => Promise<string>) {
		const registered = { bookingId, run };
		beforeSubmit = registered;
		return () => {
			if (beforeSubmit === registered) beforeSubmit = null;
		};
	},
	/** Why the active booking must not be submitted yet, or '' when it may. */
	async submitBlocker() {
		return beforeSubmit?.bookingId === activeBookingId ? beforeSubmit.run() : '';
	}
};
