declare global {
	namespace App {
		interface PageState {
			/** The team dialog was opened from the list, so closing it can go back. */
			teamDialog?: boolean;
		}
	}
}

export {};
