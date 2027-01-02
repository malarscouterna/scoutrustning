import type { Attachment } from 'svelte/attachments';

const HOLD_MS = 350;
const SLOP_PX = 8;

export interface PressDragOptions {
	/** The pointer moved to x, y; also called once when the drag starts. */
	onmove: (x: number, y: number) => void;
	/** Released at x, y. */
	ondrop: (x: number, y: number) => void;
	/** The drag ended, with or without a drop. */
	onend: () => void;
}

/**
 * Drags an element by mouse, or by press and hold on a touch screen, where a
 * quick swipe still scrolls. Native drag and drop is not used because it
 * behaves differently between phones.
 */
export function pressDrag(options: () => PressDragOptions): Attachment<HTMLElement> {
	return (el) => {
		let pointer: number | null = null;
		let dragging = false;
		let startX = 0;
		let startY = 0;
		let x = 0;
		let y = 0;
		let timer: ReturnType<typeof setTimeout> | undefined;

		function begin() {
			dragging = true;
			navigator.vibrate?.(10);
			options().onmove(x, y);
		}

		function finish() {
			clearTimeout(timer);
			window.removeEventListener('pointermove', move);
			window.removeEventListener('pointerup', up);
			window.removeEventListener('pointercancel', finish);
			window.removeEventListener('keydown', key, true);
			pointer = null;
			if (!dragging) return;
			dragging = false;
			// The release may also click the element, which should not open it.
			const swallow = (e: Event) => {
				e.preventDefault();
				e.stopPropagation();
			};
			window.addEventListener('click', swallow, { capture: true, once: true });
			setTimeout(() => window.removeEventListener('click', swallow, true), 50);
			options().onend();
		}

		function move(e: PointerEvent) {
			if (e.pointerId !== pointer) return;
			x = e.clientX;
			y = e.clientY;
			if (dragging) return options().onmove(x, y);
			if (Math.hypot(x - startX, y - startY) < SLOP_PX) return;
			if (e.pointerType === 'mouse') begin();
			else finish();
		}

		function up(e: PointerEvent) {
			if (e.pointerId !== pointer) return;
			if (dragging) options().ondrop(e.clientX, e.clientY);
			finish();
		}

		function key(e: KeyboardEvent) {
			if (e.key === 'Escape' && dragging) finish();
		}

		function down(e: PointerEvent) {
			if (pointer !== null || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey) return;
			pointer = e.pointerId;
			startX = x = e.clientX;
			startY = y = e.clientY;
			if (e.pointerType !== 'mouse') timer = setTimeout(begin, HOLD_MS);
			window.addEventListener('pointermove', move);
			window.addEventListener('pointerup', up);
			window.addEventListener('pointercancel', finish);
			window.addEventListener('keydown', key, true);
		}

		// Keeps the page from scrolling, which would cancel the pointer. It only
		// works from a listener that is not passive and was there from the start.
		const touchmove = (e: TouchEvent) => dragging && e.preventDefault();
		// A long press on a link otherwise opens the browser's own menu.
		const contextmenu = (e: Event) => timer !== undefined && pointer !== null && e.preventDefault();
		const dragstart = (e: Event) => e.preventDefault();

		el.addEventListener('pointerdown', down);
		el.addEventListener('touchmove', touchmove, { passive: false });
		el.addEventListener('contextmenu', contextmenu);
		el.addEventListener('dragstart', dragstart);
		return () => {
			finish();
			el.removeEventListener('pointerdown', down);
			el.removeEventListener('touchmove', touchmove);
			el.removeEventListener('contextmenu', contextmenu);
			el.removeEventListener('dragstart', dragstart);
		};
	};
}
