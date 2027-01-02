import { readFileSync, existsSync } from 'fs';
import { resolve } from 'path';
import { redirect } from '@sveltejs/kit';
import type { LayoutServerLoad } from './$types';
import type { User } from '#lib/user.ts';
import { decodeJwtPayload } from '#lib/jwt.ts';

const DEV_MODE = process.env.DEV_MODE === 'true';
const DEMO_MODE = process.env.DEMO_MODE === 'true';
// The persona-switcher mechanism is needed whenever either flag is set - demo mode uses
// it too, just with the OIDC lock (no auto-fallback persona) layered on top below.
const PERSONAS_ENABLED = DEV_MODE || DEMO_MODE;
const PERSONA_COOKIE = 'dev-persona';
const DEFAULT_PERSONA = 'leader-yggdrasil';

const PERSONAS_PATHS = [
	resolve(process.cwd(), 'dev-personas.json'),
	resolve(process.cwd(), '..', 'dev-personas.json'),
];

interface DevPersona {
	member_id: string;
	name: string;
	email: string;
	groups: Record<string, string[]>;
	roleless_teams?: Record<string, string[]>;
}

let cachedPersonas: Record<string, DevPersona> | null = null;

function loadPersonas(): Record<string, DevPersona> {
	if (cachedPersonas) return cachedPersonas;
	for (const p of PERSONAS_PATHS) {
		if (existsSync(p)) {
			try {
				const data = JSON.parse(readFileSync(p, 'utf-8'));
				cachedPersonas = data.personas;
				return cachedPersonas!;
			} catch { /* try next */ }
		}
	}
	return {};
}

// Fetch the resolved user from the Go API via /api/v1/me.
// The API resolves teams + access levels from the DB.
async function fetchMe(fetchFn: typeof globalThis.fetch): Promise<User | null> {
	try {
		const res = await fetchFn('/api/v1/me');
		if (!res.ok) return null;
		return await res.json();
	} catch {
		return null;
	}
}

function setLangCookie(cookies: import('@sveltejs/kit').Cookies, lang: string) {
	// 'paraglide_lang' is the cookie name Paraglide reads in its handle hook
	cookies.set('paraglide_lang', lang, { path: '/', httpOnly: false, secure: false, sameSite: 'lax', maxAge: 60 * 60 * 24 * 365 });
}

export const load: LayoutServerLoad = async ({ cookies, locals, url, fetch: skFetch, depends }) => {
	// Reloaded by pages that change what the user object shows, e.g. a team name.
	depends('app:user');

	if (PERSONAS_ENABLED) {
		const personaCookie = cookies.get(PERSONA_COOKIE);
		const personas = loadPersonas();

		if (personaCookie && personas[personaCookie]) {
			if (DEMO_MODE) {
				// Demo: persona cookie only valid with an OIDC session
				const session = await locals.auth?.() as any;
				if (!session?.accessToken || session?.error) {
					cookies.delete(PERSONA_COOKIE, { path: '/' });
					return { user: null, dev: null, demo: true, oidcName: null };
				}
			}
			// Persona selected - fetch resolved user from API
			const user = await fetchMe(skFetch);
			if (user) setLangCookie(cookies, user.language);
			return {
				user,
				dev: { personas, currentPersona: personaCookie },
				demo: DEMO_MODE,
				oidcName: null
			};
		}

		// No persona cookie — try OIDC session
		const session = await locals.auth?.() as any;
		if (session?.accessToken && !session?.error) {
			const user = await fetchMe(skFetch);
			if (user) {
				setLangCookie(cookies, user.language);
				return { user, dev: { personas, currentPersona: null }, demo: DEMO_MODE, oidcName: null };
			}
			if (DEMO_MODE) {
				// Demo: auto-assign default persona for unmapped OIDC users so they can explore
				cookies.set(PERSONA_COOKIE, DEFAULT_PERSONA, { path: '/', httpOnly: false, secure: false, sameSite: 'lax' });
				const personaUser = await fetchMe(skFetch);
				if (personaUser) {
					setLangCookie(cookies, personaUser.language);
					return { user: personaUser, dev: { personas, currentPersona: DEFAULT_PERSONA }, demo: true, oidcName: null };
				}
			}
			// Logged in via OIDC but group not found — show friendly message + persona switcher in demo
			const oidcName = extractNameFromToken(session.accessToken);
			if (url.pathname !== '/welcome' && url.pathname !== '/join') throw redirect(302, '/welcome');
			return { user: null, dev: PERSONAS_ENABLED ? { personas, currentPersona: null } : null, demo: DEMO_MODE, oidcName };
		}

		if (DEMO_MODE) {
			return { user: null, dev: null, demo: true, oidcName: null };
		}

		// Dev fallback to default persona — set cookie so hooks proxy sends it
		cookies.set(PERSONA_COOKIE, DEFAULT_PERSONA, { path: '/', httpOnly: false, secure: false, sameSite: 'lax' });
		const user = await fetchMe(skFetch);
		if (user) setLangCookie(cookies, user.language);
		return {
			user,
			dev: { personas, currentPersona: DEFAULT_PERSONA },
			demo: false,
			oidcName: null
		};
	}

	// Production
	const session = await locals.auth?.() as any;
	if (!session?.accessToken || session?.error) {
		return { user: null, dev: null, demo: false, oidcName: null };
	}
	const user = await fetchMe(skFetch);
	if (!user) {
		const oidcName = extractNameFromToken(session.accessToken);
		if (oidcName && url.pathname !== '/welcome' && url.pathname !== '/join') throw redirect(302, '/welcome');
		return { user: null, dev: null, demo: false, oidcName: oidcName ?? null };
	}
	setLangCookie(cookies, user.language);
	return { user, dev: null, demo: false, oidcName: null };
};

function extractNameFromToken(token: string): string | null {
	return decodeJwtPayload(token)?.name || null;
}
