import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { http } from 'msw'
import { api, apiError } from '@/mocks/api'
import { adminDb } from '@/mocks/db/admin'
import { authDb, MOCK_USERNAME } from '@/mocks/db/auth'
import { catalogDb } from '@/mocks/db/catalog'
import { ingressDb } from '@/mocks/db/ingress'
import { server } from '@/mocks/server'
import { ForbiddenError, NotFoundError, UnexpectedError } from '@/shared/domain'
import { ingressUseCases } from '../container'
import { type AppRef, asHostname } from '../domain'

// Las rutas entrantes de una app (contrato §3.2, `GET {app}/incoming-routes`), de punta a
// punta del módulo contra el backend simulado de src/mocks/handlers/ingress.ts.
const API: AppRef = { project: 'auditfy', stage: 'staging', app: 'api' }
const NATS: AppRef = { ...API, app: 'nats' }
const API_HOST = asHostname('api-staging.tudominio.cl')
const WEBHOOKS_HOST = asHostname('webhooks-staging.tudominio.cl')
const INCOMING_PATH = api('/projects/auditfy/stages/staging/apps/nats/incoming-routes')

const toNats = (pathPrefix: string) => ({ pathPrefix, app: 'nats', service: 'nats', port: '8222' })

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(async () => {
	authDb.reset({ session: { username: MOCK_USERNAME, mfaPending: false, badCodes: 0 } })
	ingressDb.reset({ provisionMs: 30 })
	adminDb.reset()
	catalogDb.reset()
	// Siembra los dominios del diseño de api.
	await ingressUseCases.listDomains(API)
})
afterEach(() => server.resetHandlers())
afterAll(() => server.close())

describe('rutas entrantes de una app', () => {
	it('una app que no recibe reglas devuelve []', async () => {
		expect(await ingressUseCases.listIncomingRoutes(NATS)).toEqual([])
	})

	it('devuelve las reglas de los dominios de otras apps que van a esta, por hostname y prefijo', async () => {
		await ingressUseCases.replaceDomainRoutes({
			app: API,
			hostname: WEBHOOKS_HOST,
			routes: [toNats('/events')],
		})
		await ingressUseCases.replaceDomainRoutes({
			app: API,
			hostname: API_HOST,
			routes: [
				toNats('/monitor'),
				toNats('/connections'),
				{ pathPrefix: '/metrics', app: 'api', service: 'api', port: '9100' },
			],
		})

		expect(await ingressUseCases.listIncomingRoutes(NATS)).toEqual([
			{
				hostname: API_HOST,
				app: 'api',
				pathPrefix: '/connections',
				service: 'nats',
				port: 8222,
			},
			{ hostname: API_HOST, app: 'api', pathPrefix: '/monitor', service: 'nats', port: 8222 },
			{
				hostname: WEBHOOKS_HOST,
				app: 'api',
				pathPrefix: '/events',
				service: 'nats',
				port: 8222,
			},
		])
		// Las reglas de sus propios dominios no son entrantes: se ven en sus tarjetas.
		expect(await ingressUseCases.listIncomingRoutes(API)).toEqual([])
	})

	it('una regla borrada (o su dominio) deja de ser entrante', async () => {
		await ingressUseCases.replaceDomainRoutes({
			app: API,
			hostname: API_HOST,
			routes: [toNats('/monitor')],
		})
		await ingressUseCases.removeDomain({ app: API, hostname: API_HOST })

		expect(await ingressUseCases.listIncomingRoutes(NATS)).toEqual([])
	})

	it('una app que no existe es NotFoundError', async () => {
		await expect(
			ingressUseCases.listIncomingRoutes({ ...API, app: 'no-existe' }),
		).rejects.toBeInstanceOf(NotFoundError)
	})

	// El panel va embebido con el backend (contrato §5.5): sin la ruta, es una ruta mal armada
	// del panel, como en cualquier otro endpoint.
	it('404 no_route es un error inesperado, no una app que falta', async () => {
		server.use(http.get(INCOMING_PATH, () => apiError(404, 'no_route', 'no existe la ruta')))
		const error = await ingressUseCases
			.listIncomingRoutes(NATS)
			.catch((caught: unknown) => caught)
		expect(error).toBeInstanceOf(UnexpectedError)
		expect(error).not.toBeInstanceOf(NotFoundError)
	})

	it('un 403 token_not_allowed es ForbiddenError', async () => {
		server.use(
			http.get(INCOMING_PATH, () => apiError(403, 'token_not_allowed', 'solo con sesión')),
		)
		await expect(ingressUseCases.listIncomingRoutes(NATS)).rejects.toBeInstanceOf(
			ForbiddenError,
		)
	})
})
