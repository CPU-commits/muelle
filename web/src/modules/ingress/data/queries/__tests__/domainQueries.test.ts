import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/shared/data/query'
import { asHostname, type DomainRoute } from '../../../domain'
import { APP } from '../../../domain/repositories/__fakes__/domainFixtures'
import { ingressKeys, removeDomainMutation } from '../domainQueries'

const mocks = vi.hoisted(() => ({ removeDomain: vi.fn() }))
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
