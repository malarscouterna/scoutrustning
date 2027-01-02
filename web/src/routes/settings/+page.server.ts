import { redirect } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';

// Emails and bookmarks link to /settings, so it has to keep working.
export const load: PageServerLoad = ({ url }) => {
	throw redirect(307, `/settings/profile${url.search}`);
};
