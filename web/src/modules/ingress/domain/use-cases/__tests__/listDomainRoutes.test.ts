import { describe, expect, it } from 'vitest'
import { APP, makeDomain } from '../../repositories/__fakes__/domainFixtures'
import { InMemoryDomainRepository } from '../../repositories/__fakes__/inMemoryDomainRepository'
import { DomainNotFound } from '../../errors/ingressErrors'
import { asHostname } from '../../value-objects/hostname'
import { makeListDomainRoutes } from '../listDomainRoutes'

const HOST = asHostname('api.tudominio.cl')

describe('listDomainRoutes', () => {
	it('devuelve las reglas del dominio ordenadas por prefijo', async () => {
		const repo = new InMemoryDomainRepository()
		repo.domains = [makeDomain(HOST)]
		repo.storedRoutes.set(HOST, [
			{ pathPrefix: '/webhooks', app: 'extractor', service: 'extractor', port: 8080 },
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
		])

		const routes = await makeListDomainRoutes({ domains: repo })(APP, HOST)

		expect(routes.map((route) => route.pathPrefix)).toEqual(['/connections', '/webhooks'])
		expect(repo.calls).toEqual([`routes ${HOST}`])
	})

	it('un dominio sin reglas devuelve []', async () => {
		const repo = new InMemoryDomainRepository()
		repo.domains = [makeDomain(HOST)]
		expect(await makeListDomainRoutes({ domains: repo })(APP, HOST)).toEqual([])
	})

	it('un dominio que no existe es DomainNotFound', async () => {
		const repo = new InMemoryDomainRepository()
		await expect(makeListDomainRoutes({ domains: repo })(APP, HOST)).rejects.toBeInstanceOf(
			DomainNotFound,
		)
	})
})
