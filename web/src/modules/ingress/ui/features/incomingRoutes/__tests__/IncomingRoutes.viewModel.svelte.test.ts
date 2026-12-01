import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ForbiddenError, UnavailableError, UnexpectedError } from '@/shared/domain'
import { asHostname, type IncomingRoute } from '../../../../domain'
import { APP } from '../../../../domain/repositories/__fakes__/domainFixtures'
import { mountViewModel } from '../../../__tests__/mountViewModel'
import { IncomingRoutesViewModel } from '../IncomingRoutes.viewModel.svelte.ts'

const mocks = vi.hoisted(() => ({ listIncomingRoutes: vi.fn() }))
vi.mock('@/modules/ingress/container', () => ({ ingressUseCases: mocks }))

const WEBHOOKS: IncomingRoute = {
	hostname: asHostname('api.aumi.cl'),
	app: 'backend',
	pathPrefix: '/webhooks',
	service: 'extractor',
	port: 8080,
}

async function mounted() {
	const { vm } = await mountViewModel(() => new IncomingRoutesViewModel(() => APP))
	await vi.waitFor(() => expect(vm.routes.isPending).toBe(false))
	return vm
}

describe('IncomingRoutesViewModel', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		mocks.listIncomingRoutes.mockResolvedValue([WEBHOOKS])
	})

	it('muestra cada regla con su app dueña y el link para editarla allá', async () => {
		const vm = await mounted()

		expect(mocks.listIncomingRoutes).toHaveBeenCalledWith(APP, expect.anything())
		expect(vm.visible).toBe(true)
		expect(vm.loadError).toBeNull()
		expect(vm.rows).toEqual([
			{
				key: 'api.aumi.cl/webhooks',
				address: 'api.aumi.cl/webhooks',
				target: 'extractor:8080',
				owner: 'backend',
				editHref: '/projects/auditfy/stages/staging/apps/backend/domains',
			},
		])
	})

	it('sin rutas entrantes no se muestra', async () => {
		mocks.listIncomingRoutes.mockResolvedValue([])
		const vm = await mounted()

		expect(vm.visible).toBe(false)
		expect(vm.rows).toEqual([])
	})

	it('mientras carga no se muestra', async () => {
		mocks.listIncomingRoutes.mockReturnValue(new Promise(() => {}))
		const { vm } = await mountViewModel(() => new IncomingRoutesViewModel(() => APP))

		expect(vm.visible).toBe(false)
	})

	// El panel va con el backend entero y usa la sesión: ningún error esconde la sección.
	it.each([
		['una ruta mal armada (404 no_route)', new UnexpectedError('La ruta no existe en muelle')],
		['un 403', new ForbiddenError('solo con sesión')],
	])('%s se muestra en la sección, como cualquier error', async (_case, error) => {
		mocks.listIncomingRoutes.mockRejectedValue(error)
		const vm = await mounted()

		expect(vm.visible).toBe(true)
		expect(vm.loadError).toBe(error)
		expect(vm.rows).toEqual([])
	})

	it('otro error se muestra en la sección, y Reintentar la vuelve a pedir', async () => {
		const error = new UnavailableError('muelle no responde', { reason: 'server' })
		mocks.listIncomingRoutes.mockRejectedValueOnce(error)
		const vm = await mounted()

		expect(vm.visible).toBe(true)
		expect(vm.loadError).toBe(error)
		expect(vm.rows).toEqual([])

		vm.retryLoad()

		await vi.waitFor(() => expect(vm.rows).toHaveLength(1))
		expect(vm.loadError).toBeNull()
		expect(mocks.listIncomingRoutes).toHaveBeenCalledTimes(2)
	})
})
