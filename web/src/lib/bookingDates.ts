// The date rules the API enforces (api/internal/handler/booking_dates.go), so
// the forms can explain a problem before anything is sent.
import * as m from '#lib/paraglide/messages.js';

const MAX_BOOKING_YEARS = 3;

/** Today's date in Sweden as YYYY-MM-DD, which is what the API compares against. */
export function todayInSweden(): string {
	return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Stockholm' }).format(new Date());
}

function shiftYears(date: string, years: number): string {
	const [year, month, day] = date.split('-').map(Number);
	// Date.UTC rolls 29 February over to 1 March, as Go's AddDate does.
	return new Date(Date.UTC(year + years, month - 1, day)).toISOString().slice(0, 10);
}

/** The dates a booking being edited already has; keeping one is always allowed. */
export interface SavedDates {
	start: string;
	end: string;
}

/** min/max for the date inputs. */
export function bookingDateLimits(isManager: boolean, saved?: SavedDates) {
	const today = todayInSweden();
	const earliest = isManager ? shiftYears(today, -MAX_BOOKING_YEARS) : today;
	const min = saved?.start && saved.start < earliest ? saved.start : earliest;
	return { min, max: shiftYears(today, MAX_BOOKING_YEARS) };
}

/** What is wrong with the dates entered so far, or '' when nothing is. */
export function bookingDateProblem(
	start: string,
	end: string,
	isManager: boolean,
	saved?: SavedDates
): string {
	const today = todayInSweden();
	const earliest = shiftYears(today, -MAX_BOOKING_YEARS);
	const latest = shiftYears(today, MAX_BOOKING_YEARS);
	const newStart = start === saved?.start ? '' : start;
	const newEnd = end === saved?.end ? '' : end;
	if ([newStart, newEnd].some((date) => date && (date < earliest || date > latest))) {
		return m.error_date_too_distant({ years: String(MAX_BOOKING_YEARS) });
	}
	if (newStart && !isManager && newStart < today) return m.error_start_date_in_past();
	if (start && end && end < start) return m.error_end_date_must_be_after_start_date();
	return '';
}
