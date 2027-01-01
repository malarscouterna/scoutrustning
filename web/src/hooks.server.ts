import { redirect } from '@sveltejs/kit';
import { sequence, type Handle } from '@sveltejs/kit/hooks';
import { authHandle } from './auth';
import { paraglideMiddleware } from '#lib/paraglide/server.js';
import { getTextDirection } from '#lib/paraglide/runtime.js';

const API_URL = process.env.API_URL || 'http://localhost:8080';
const DEV_MODE = process.env.DEV_MODE === 'true';
const DEMO_MODE = process.env.DEMO_MODE === 'true';
// The persona-switcher mechanism is needed whenever either flag is set - demo mode uses
// it too, just with the OIDC lock (no auto-fallback persona) layered on top below.
const PERSONAS_ENABLED = DEV_MODE || DEMO_MODE;
const PERSONA_COOKIE = 'dev-persona';
const DEFAULT_PERSONA = 'leader-yggdrasil';
const ACTIVE_GROUP_COOKIE = 'active-group-id';

// adapter-node enforces BODY_SIZE_LIMIT (locked at 30M in web/Dockerfile) by
// erroring the request body stream while it is being proxied. Without this the
// failure surfaces as a generic 500; return a clean 413 the client can translate.
function payloadTooLargeResponse(): Response {
	return new Response(JSON.stringify({ error: 'file_too_large' }), {
		status: 413,
		headers: { 'content-type': 'application/json' }
	});
}

function isPayloadTooLarge(err: unknown): boolean {
	const e = err as
		| { status?: number; cause?: { status?: number; message?: string }; message?: string }
		| null;
	if (!e) return false;
	if (e.status === 413 || e.cause?.status === 413) return true;
	const message = `${e.message ?? ''} ${e.cause?.message ?? ''}`;
	return message.includes('BODY_SIZE_LIMIT') || message.includes('Payload Too Large');
}

function isPublicPath(pathname: string): boolean {
	return pathname.startsWith('/auth/') || pathname === '/welcome' || pathname === '/guide' || pathname === '/gdpr';
}

// Public API endpoints must reach the Go API without a session. They are
// deliberately a narrow allowlist: everything else under /api/ keeps the
// normal login redirect. The reachability marker (/api/health) and the public
// group logo depend on this.
function isPublicApiPath(pathname: string): boolean {
	return pathname === '/api/health' || pathname.startsWith('/api/v1/public/');
}

type AuthResult =
	| { status: 'ok'; token: string }
	| { status: 'error' } // session exists but token is broken — needs signout
	| { status: 'none' }; // no session at all

async function getAuthResult(event: any): Promise<AuthResult> {
	try {
		const session = await event.locals.auth?.();
		if (!session) return { status: 'none' };
		if ((session as any).error) return { status: 'error' };
		const token = (session as any).accessToken;
		if (!token) return { status: 'error' };
		return { status: 'ok', token };
	} catch {
		return { status: 'none' };
	}
}

function clearSessionAndRedirect(event: any, callbackUrl: string): never {
	// Delete all Auth.js session cookies via SvelteKit's cookie API.
	// SvelteKit applies these deletions to the outgoing redirect response,
	// including chunked token cookies (.0, .1, ...) that manual header
	// manipulation might miss.
	for (const cookie of event.cookies.getAll()) {
		if (cookie.name.includes('authjs')) {
			event.cookies.delete(cookie.name, { path: '/' });
		}
	}
	throw redirect(302, `/welcome?callbackUrl=${encodeURIComponent(callbackUrl)}`);
}

const appHandle: Handle = async ({ event, resolve }) => {
	// Dev mode: POST /dev/persona — set or clear the active persona cookie
	if (PERSONAS_ENABLED && event.url.pathname === '/dev/persona' && event.request.method === 'POST') {
		const { persona } = await event.request.json();
		const maxAge = 60 * 60 * 24 * 30;
		const cookie = persona
			? `${PERSONA_COOKIE}=${persona}; Path=/; Max-Age=${maxAge}; SameSite=Lax`
			: `${PERSONA_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax`;
		return new Response(JSON.stringify({ ok: true }), {
			status: 200,
			headers: {
				'Content-Type': 'application/json',
				'Set-Cookie': cookie
			}
		});
	}

	// POST /group/switch — set or clear the active-group cookie server-side.
	// httpOnly + Secure (outside dev) so no page/component ever writes this
	// cookie directly, matching how the dev-persona cookie is handled.
	if (event.url.pathname === '/group/switch' && event.request.method === 'POST') {
		const { groupId } = await event.request.json();
		const maxAge = 60 * 60 * 24 * 365;
		const secureAttr = DEV_MODE ? '' : '; Secure';
		const cookie = groupId
			? `${ACTIVE_GROUP_COOKIE}=${groupId}; Path=/; Max-Age=${maxAge}; HttpOnly; SameSite=Lax${secureAttr}`
			: `${ACTIVE_GROUP_COOKIE}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax${secureAttr}`;
		return new Response(JSON.stringify({ ok: true }), {
			status: 200,
			headers: {
				'Content-Type': 'application/json',
				'Set-Cookie': cookie
			}
		});
	}

	// Skip auth for public paths
	if (isPublicPath(event.url.pathname)) {
		return resolve(event);
	}

	// Determine auth state
	const publicApi = isPublicApiPath(event.url.pathname);
	let authMode: 'persona' | 'oidc' | 'none' = 'none';
	let personaKey: string | undefined;
	let accessToken: string | null = null;

	if (PERSONAS_ENABLED) {
		personaKey = event.cookies.get(PERSONA_COOKIE);
		if (personaKey) {
			if (DEMO_MODE) {
				// Demo: persona cookie only valid with an OIDC session
				const auth = await getAuthResult(event);
				if (auth.status === 'ok') {
					accessToken = auth.token;
					authMode = 'persona';
				} else if (auth.status === 'error') {
					event.cookies.delete(PERSONA_COOKIE, { path: '/' });
					if (!publicApi) clearSessionAndRedirect(event,event.url.pathname + event.url.search);
				} else {
					// Stale persona cookie without OIDC - clear it and redirect to login
					event.cookies.delete(PERSONA_COOKIE, { path: '/' });
					if (!publicApi) {
						const callbackUrl = event.url.pathname + event.url.search;
						throw redirect(302, `/welcome?callbackUrl=${encodeURIComponent(callbackUrl)}`);
					}
				}
			} else {
				authMode = 'persona';
			}
		} else {
			const auth = await getAuthResult(event);
			if (auth.status === 'ok') {
				if (DEMO_MODE) {
					// Demo: auto-assign a default persona for logged-in users without a selection
					event.cookies.set(PERSONA_COOKIE, DEFAULT_PERSONA, { path: '/', httpOnly: false, secure: false, sameSite: 'lax' });
					personaKey = DEFAULT_PERSONA;
					accessToken = auth.token;
					authMode = 'persona';
				} else {
					accessToken = auth.token;
					authMode = 'oidc';
				}
			} else if (auth.status === 'error') {
				if (!publicApi) clearSessionAndRedirect(event,event.url.pathname + event.url.search);
			} else if (DEMO_MODE) {
				// Demo: require OIDC login
				if (!publicApi) {
					const callbackUrl = event.url.pathname + event.url.search;
					throw redirect(302, `/welcome?callbackUrl=${encodeURIComponent(callbackUrl)}`);
				}
			} else {
				// Dev fallback: set default persona
				event.cookies.set(PERSONA_COOKIE, DEFAULT_PERSONA, { path: '/', maxAge: 60 * 60 * 24 * 30 });
				personaKey = DEFAULT_PERSONA;
				authMode = 'persona';
			}
		}
	} else {
		const auth = await getAuthResult(event);
		if (auth.status === 'ok') {
			accessToken = auth.token;
			authMode = 'oidc';
		} else if (auth.status === 'error') {
			if (!publicApi) clearSessionAndRedirect(event,event.url.pathname + event.url.search);
		} else {
			// Production: redirect to login — stale cookie cleanup handled by the outer wrapper
			if (!publicApi) {
				const callbackUrl = event.url.pathname + event.url.search;
				throw redirect(302, `/welcome?callbackUrl=${encodeURIComponent(callbackUrl)}`);
			}
		}
	}

	// Proxy /api/* to Go API
	if (event.url.pathname.startsWith('/api/')) {
		const target = `${API_URL}${event.url.pathname}${event.url.search}`;
		const headers = new Headers(event.request.headers);

		// Strip auth and identity headers from client — only the server decides these
		headers.delete('Authorization');
		headers.delete('X-Dev-Role-Override');
		headers.delete('X-Language');
		headers.delete('X-Active-Group-Id');
		// Test-only claim injection header accepted by the Go dev/demo middleware.
		// It must never come from the browser: forged claims would let a client
		// pick any group or role (e.g. an empty group_id to bypass the join gate).
		headers.delete('X-Dev-Claims');

		if (authMode === 'persona') {
			headers.set('X-Dev-Role-Override', personaKey!);
		} else if (authMode === 'oidc' && accessToken) {
			headers.set('Authorization', `Bearer ${accessToken}`);
		}

		const activeGroupId = event.cookies.get(ACTIVE_GROUP_COOKIE);
		if (activeGroupId) {
			headers.set('X-Active-Group-Id', activeGroupId);
		}

		let res: Response;
		try {
			res = await fetch(target, {
				method: event.request.method,
				headers,
				body: event.request.method !== 'GET' && event.request.method !== 'HEAD'
					? event.request.body
					: undefined,
				// @ts-expect-error duplex needed for streaming body
				duplex: 'half'
			});
		} catch (err) {
			if (isPayloadTooLarge(err)) {
				return payloadTooLargeResponse();
			}
			throw err;
		}

		// If the API says the group doesn't exist, the 403 response passes through.
		// The layout redirects unmapped users to / so page load functions won't hit this.
		return new Response(res.body, {
			status: res.status,
			statusText: res.statusText,
			headers: res.headers
		});
	}

	return resolve(event);
};

const hasOIDC = !!(process.env.AUTH_KEYCLOAK_ID && process.env.AUTH_KEYCLOAK_SECRET && process.env.AUTH_KEYCLOAK_ISSUER);

const paraglideHandle: Handle = ({ event, resolve }) =>
	paraglideMiddleware(event.request, ({ request: localizedRequest, locale }) =>
		resolve({ ...event, request: localizedRequest }, {
			transformPageChunk: ({ html }) =>
				html.replace('%lang%', locale).replace('%dir%', getTextDirection(locale))
		})
	);

const innerHandle: Handle = hasOIDC
	? sequence(authHandle, paraglideHandle, appHandle)
	: sequence(paraglideHandle, appHandle);

// Outer wrapper: post-processes all responses, including thrown redirects.
// throw redirect() propagates as a JS exception and bypasses normal response
// processing — we catch it here so we can inspect and modify the response.
// If a redirect to /welcome happens while the browser still holds a stale
// Auth.js session cookie, we append deletion headers to break the loop.
export const handle: Handle = async ({ event, resolve }) => {
	// Health check for the web server alone. It answers before auth and language
	// handling and does not ask the API, so an API outage never restarts web.
	if (event.url.pathname === '/healthz') {
		return new Response('ok', { headers: { 'cache-control': 'no-store' } });
	}

	let response: Response;
	try {
		response = await innerHandle({ event, resolve });
	} catch (thrown: unknown) {
		// SvelteKit's redirect() throws a Redirect object with status + location.
		// Convert it to a real Response so we can post-process it below.
		if (thrown && typeof thrown === 'object' && 'status' in thrown && 'location' in thrown) {
			const r = thrown as { status: number; location: string };
			response = new Response(null, { status: r.status, headers: { Location: r.location } });
		} else {
			throw thrown;
		}
	}

	const requestCookies = event.request.headers.get('cookie') ?? '';
	const location = response.headers.get('location') ?? '';
	const redirectingToLogin = response.status >= 300 && response.status < 400 && location.includes('/welcome');

	if (redirectingToLogin) {
		// Auth.js splits large JWTs across multiple chunked cookies (.0, .1, ...).
		// We must delete ALL chunk variants — deleting only the base name leaves chunks
		// intact, Auth.js reconstructs the session from them, and the loop repeats.
		const cookieNames = requestCookies.split(';').map((c) => c.trim().split('=')[0]);
		const sessionCookieNames = cookieNames.filter((n) => n.includes('authjs.session-token'));
		if (sessionCookieNames.length > 0) {
			const headers = new Headers(response.headers);
			for (const name of sessionCookieNames) {
				const isSecure = name.startsWith('__Secure-');
				const attrs = isSecure
					? 'Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure'
					: 'Path=/; Max-Age=0; HttpOnly; SameSite=Lax';
				headers.append('Set-Cookie', `${name}=; ${attrs}`);
			}
			// Also clear the callback-url cookie to avoid stale redirects
			headers.append('Set-Cookie', '__Secure-authjs.callback-url=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure');
			headers.append('Set-Cookie', 'authjs.callback-url=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax');
			return new Response(null, { status: response.status, headers });
		}
	}

	return response;
};
