import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { adminDb } from '@/mocks/db/admin'
import { authDb, MOCK_USERNAME } from '@/mocks/db/auth'
import { catalogDb } from '@/mocks/db/catalog'
import { ingressDb } from '@/mocks/db/ingress'
import { server } from '@/mocks/server'
import { http as client } from '@/shared/data/http/client'
import { ApiError } from '@/shared/data/http/errors'
import { ConflictError, ValidationError } from '@/shared/domain'
import { appRefFrom, catalogUseCases } from '@/modules/catalog'
import { ingressUseCases } from '../container'
import { type AppRef, asHostname, DomainNotFound } from '../domain'

// Las reglas de ruta de un dominio, de punta a punta del módulo (caso de uso, repositorio,
// datasource, schema Zod y mapper) contra el backend simulado de src/mocks/handlers/ingress.ts.
const APP: AppRef = { project: 'auditfy', stage: 'staging', app: 'api' }
const HOST = asHostname('api-staging.tudominio.cl')
const ROUTES_PATH = `/projects/auditfy/stages/staging/apps/api/domains/${HOST}/routes`

const nats = (pathPrefix: string) => ({ pathPrefix, app: 'nats', service: 'nats', port: '4222' })

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(async () => {
	authDb.reset({ session: { username: MOCK_USERNAME, mfaPending: false, badCodes: 0 } })
	ingressDb.reset({ provisionMs: 30 })
	adminDb.reset()
	catalogDb.reset()
	// Siembra los dominios del diseño de la app.
	await ingressUseCases.listDomains(APP)
})
afterEach(() => server.resetHandlers())
afterAll(() => server.close())

describe('rutas de un dominio', () => {
	it('un dominio sin reglas devuelve []', async () => {
		expect(await ingressUseCases.listDomainRoutes(APP, HOST)).toEqual([])
	})

	it('PUT reemplaza todas las reglas y GET las devuelve ordenadas por prefijo', async () => {
		const saved = await ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [nats('/webhooks'), nats('/connections'), nats('/api/v1/connections')],
		})
		expect(saved.map((route) => route.pathPrefix)).toEqual([
			'/api/v1/connections',
			'/connections',
			'/webhooks',
		])
		expect(saved[0]).toEqual({
			pathPrefix: '/api/v1/connections',
			app: 'nats',
			service: 'nats',
			port: 4222,
		})

		// Reemplaza, no agrega.
		await ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [nats('/events')],
		})
		const listed = await ingressUseCases.listDomainRoutes(APP, HOST)
		expect(listed.map((route) => route.pathPrefix)).toEqual(['/events'])

		// [] las borra.
		await ingressUseCases.replaceDomainRoutes({ app: APP, hostname: HOST, routes: [] })
		expect(await ingressUseCases.listDomainRoutes(APP, HOST)).toEqual([])
	})

	it('una app que no está en el stage: 422 en el campo app de esa fila', async () => {
		const result = ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [
				nats('/ok'),
				{ pathPrefix: '/x', app: 'fantasma', service: 'web', port: '80' },
			],
		})
		await expect(result).rejects.toBeInstanceOf(ValidationError)
		await expect(result).rejects.toMatchObject({
			field: 'routes[1].app',
			message: 'no hay una app "fantasma" en auditfy/staging',
		})
		expect(await ingressUseCases.listDomainRoutes(APP, HOST)).toEqual([])
	})

	it('en una app de formulario el servicio es el slug: 422 en el campo service', async () => {
		const result = ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [{ pathPrefix: '/x', app: 'nats', service: 'otro', port: '4222' }],
		})
		await expect(result).rejects.toMatchObject({
			field: 'routes[0].service',
			message: 'en una app de formulario tiene que ser "nats", el nombre de la app',
		})
	})

	it('el mock valida el prefijo y los repetidos como el backend', async () => {
		const put = (routes: unknown) => client.put(ROUTES_PATH, { body: { routes } })
		const route = { app: 'nats', target_service: 'nats', target_port: 4222 }

		await expect(put([{ ...route, path_prefix: '/a//b' }])).rejects.toMatchObject({
			status: 422,
			code: 'invalid',
			message: 'routes[0].path_prefix: no puede tener //',
		})
		await expect(
			put([
				{ ...route, path_prefix: '/a' },
				{ ...route, path_prefix: '/a' },
			]),
		).rejects.toMatchObject({ message: 'routes[1].path_prefix: está repetido' })
		// Los espacios de Go (`unicode.IsSpace`): U+0085 sí, U+FEFF no.
		await expect(put([{ ...route, path_prefix: '/a\u0085b' }])).rejects.toMatchObject({
			status: 422,
			message: 'routes[0].path_prefix: no puede tener ?, #, *, {, } ni espacios',
		})
		await expect(put([{ ...route, path_prefix: '/a\ufeffb' }])).resolves.toBeDefined()
		// `routes` ausente o null: el mismo texto que el backend.
		for (const body of [{}, { routes: null }]) {
			const missing = client.put(ROUTES_PATH, { body })
			await expect(missing).rejects.toBeInstanceOf(ApiError)
			await expect(missing).rejects.toMatchObject({
				status: 422,
				code: 'invalid',
				message: 'routes: es obligatorio: [] borra todas las reglas',
			})
		}
	})

	it('una app que es destino de una regla no se borra', async () => {
		const nats = appRefFrom('auditfy', 'staging', 'nats')
		// Sin dominios propios: lo único que la retiene es la regla.
		for (const domain of await ingressUseCases.listDomains(nats)) {
			await ingressUseCases.removeDomain({ app: nats, hostname: domain.hostname })
		}
		await ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [{ pathPrefix: '/events', app: 'nats', service: 'nats', port: '4222' }],
		})

		const blocked = catalogUseCases.deleteApp(nats)
		await expect(blocked).rejects.toBeInstanceOf(ConflictError)
		await expect(blocked).rejects.toMatchObject({ name: 'AppHasDomains' })

		// Sin la regla, se borra.
		await ingressUseCases.replaceDomainRoutes({ app: APP, hostname: HOST, routes: [] })
		await expect(catalogUseCases.deleteApp(nats)).resolves.toBeUndefined()
	})

	it('un dominio de otra app es DomainNotFound', async () => {
		const other: AppRef = { ...APP, app: 'nats' }
		await expect(ingressUseCases.listDomainRoutes(other, HOST)).rejects.toBeInstanceOf(
			DomainNotFound,
		)
		await expect(
			ingressUseCases.replaceDomainRoutes({ app: other, hostname: HOST, routes: [] }),
		).rejects.toBeInstanceOf(DomainNotFound)
	})

	it('borrar el dominio borra sus reglas', async () => {
		await ingressUseCases.replaceDomainRoutes({
			app: APP,
			hostname: HOST,
			routes: [nats('/connections')],
		})
		await ingressUseCases.removeDomain({ app: APP, hostname: HOST })
		await ingressUseCases.addDomain({
			app: APP,
			hostname: HOST,
			target: 'api:3000',
			proxied: false,
		})

		expect(await ingressUseCases.listDomainRoutes(APP, HOST)).toEqual([])
	})
})
