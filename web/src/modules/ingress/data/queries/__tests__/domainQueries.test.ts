import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/shared/data/query'
import { asHostname, type DomainRoute } from '../../../domain'
import { APP } from '../../../domain/repositories/__fakes__/domainFixtures'
import { ingressKeys, removeDomainMutation, replaceDomainRoutesMutation } from '../domainQueries'

const mocks = vi.hoisted(() => ({ removeDomain: vi.fn(), replaceDomainRoutes: vi.fn() }))
vi.mock('@/modules/ingress/container', () => ({ ingressUseCases: mocks }))

const HOST = asHostname('api-staging.tudominio.cl')
const OTHER = asHostname('webhooks-staging.tudominio.cl')
const RULE: DomainRoute = {
	pathPrefix: '/connections',
	app: 'extractor',
	service: 'extractor',
	port: 8080,
}

describe('removeDomainMutation', () => {
	it('borrar un dominio saca sus reglas del cache: volver a agregarlo no muestra las viejas', async () => {
		const client = createQueryClient({ retry: false })
		client.setQueryData(ingressKeys.routes(APP, HOST), [RULE])
		client.setQueryData(ingressKeys.routes(APP, OTHER), [RULE])

		await removeDomainMutation(client).onSuccess(undefined, { app: APP, hostname: HOST })

		expect(client.getQueryData(ingressKeys.routes(APP, HOST))).toBeUndefined()
		// Las de otro dominio quedan.
		expect(client.getQueryData(ingressKeys.routes(APP, OTHER))).toEqual([RULE])
	})
})

// Las reglas de un dominio son las rutas entrantes de otras apps del stage (contrato §3.2):
// guardarlas o borrar el dominio deja viejas las de todas, no solo las de esta app.
describe('rutas entrantes después de un cambio de reglas', () => {
	const EXTRACTOR = { ...APP, app: 'extractor' }

	function clientWithIncoming() {
		const client = createQueryClient({ retry: false })
		client.setQueryData(ingressKeys.incomingRoutes(APP), [])
		client.setQueryData(ingressKeys.incomingRoutes(EXTRACTOR), [])
		client.setQueryData(ingressKeys.domains(EXTRACTOR), [])
		return client
	}

	const invalidated = (client: ReturnType<typeof createQueryClient>, key: readonly unknown[]) =>
		client.getQueryState(key)?.isInvalidated

	it('guardar las reglas marca viejas las rutas entrantes de todas las apps', async () => {
		const client = clientWithIncoming()

		await replaceDomainRoutesMutation(client).onSuccess([RULE], {
			app: APP,
			hostname: HOST,
			routes: [],
		})

		expect(invalidated(client, ingressKeys.incomingRoutes(APP))).toBe(true)
		expect(invalidated(client, ingressKeys.incomingRoutes(EXTRACTOR))).toBe(true)
		// Lo de otras apps que no depende de las reglas queda como estaba.
		expect(invalidated(client, ingressKeys.domains(EXTRACTOR))).toBe(false)
		expect(client.getQueryData(ingressKeys.routes(APP, HOST))).toEqual([RULE])
	})

	it('borrar un dominio marca viejas las rutas entrantes de todas las apps', async () => {
		const client = clientWithIncoming()

		await removeDomainMutation(client).onSuccess(undefined, { app: APP, hostname: HOST })

		expect(invalidated(client, ingressKeys.incomingRoutes(EXTRACTOR))).toBe(true)
		expect(invalidated(client, ingressKeys.domains(EXTRACTOR))).toBe(false)
	})
})
