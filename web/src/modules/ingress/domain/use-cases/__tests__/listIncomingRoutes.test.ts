import { describe, expect, it } from 'vitest'
import { APP } from '../../repositories/__fakes__/domainFixtures'
import { InMemoryDomainRepository } from '../../repositories/__fakes__/inMemoryDomainRepository'
import type { IncomingRoute } from '../../entities/incomingRoute'
import { asHostname } from '../../value-objects/hostname'
import { makeListIncomingRoutes } from '../listIncomingRoutes'

const route = (hostname: string, pathPrefix: string): IncomingRoute => ({
	hostname: asHostname(hostname),
	app: 'backend',
	pathPrefix,
	service: 'api',
	port: 3000,
})

describe('listIncomingRoutes', () => {
	it('devuelve las rutas entrantes de la app por hostname y después por prefijo', async () => {
		const repo = new InMemoryDomainRepository()
		repo.incoming = [
			route('api.aumi.cl', '/webhooks'),
			route('admin.aumi.cl', '/hooks'),
			route('api.aumi.cl', '/connections'),
		]

		const routes = await makeListIncomingRoutes({ domains: repo })(APP)

		expect(routes.map((item) => `${item.hostname}${item.pathPrefix}`)).toEqual([
			'admin.aumi.cl/hooks',
			'api.aumi.cl/connections',
			'api.aumi.cl/webhooks',
		])
		expect(repo.calls).toEqual(['incomingRoutes api'])
	})

	it('una app que no recibe reglas devuelve []', async () => {
		const repo = new InMemoryDomainRepository()
		expect(await makeListIncomingRoutes({ domains: repo })(APP)).toEqual([])
	})
})
