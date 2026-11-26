import { describe, expect, it } from 'vitest'
import { ValidationError } from '@/shared/domain'
import { APP, makeDomain } from '../../repositories/__fakes__/domainFixtures'
import { InMemoryDomainRepository } from '../../repositories/__fakes__/inMemoryDomainRepository'
import { asHostname } from '../../value-objects/hostname'
import { makeReplaceDomainRoutes } from '../replaceDomainRoutes'

const HOST = asHostname('api.tudominio.cl')
const EXTRACTOR = { app: 'extractor', service: 'extractor', port: '8080' }

function setup() {
	const repo = new InMemoryDomainRepository()
	repo.domains = [makeDomain(HOST)]
	repo.storedRoutes.set(HOST, [{ pathPrefix: '/viejo', app: 'api', service: 'api', port: 3000 }])
	return { repo, replace: makeReplaceDomainRoutes({ domains: repo }) }
}

describe('replaceDomainRoutes', () => {
	it('reemplaza todas las reglas y las devuelve ordenadas', async () => {
		const { repo, replace } = setup()

		const routes = await replace({
			app: APP,
			hostname: HOST,
			routes: [
				{ pathPrefix: '/webhooks', ...EXTRACTOR },
				{ pathPrefix: '/connections', ...EXTRACTOR },
			],
		})

		expect(routes).toEqual([
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
			{ pathPrefix: '/webhooks', app: 'extractor', service: 'extractor', port: 8080 },
		])
		expect(repo.storedRoutes.get(HOST)?.map((route) => route.pathPrefix)).toEqual([
			'/webhooks',
			'/connections',
		])
	})

	it('[] borra todas', async () => {
		const { repo, replace } = setup()
		expect(await replace({ app: APP, hostname: HOST, routes: [] })).toEqual([])
		expect(repo.storedRoutes.get(HOST)).toEqual([])
	})

	it('un prefijo inválido o repetido no llega al repositorio', async () => {
		const { repo, replace } = setup()

		await expect(
			replace({ app: APP, hostname: HOST, routes: [{ pathPrefix: '/a//b', ...EXTRACTOR }] }),
		).rejects.toMatchObject({ field: 'routes[0].prefix', message: 'no puede tener //' })
		await expect(
			replace({
				app: APP,
				hostname: HOST,
				routes: [
					{ pathPrefix: '/x', ...EXTRACTOR },
					{ pathPrefix: '/x', ...EXTRACTOR },
				],
			}),
		).rejects.toBeInstanceOf(ValidationError)
		expect(repo.calls).toEqual([])
		expect(repo.storedRoutes.get(HOST)).toHaveLength(1)
	})
})
