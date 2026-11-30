import { beforeEach, describe, expect, it, vi } from 'vitest'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { toasts } from '@/shared/ui/stores'
import { describeError } from '@/shared/ui'
import { UnavailableError, ValidationError } from '@/shared/domain'
import { asHostname, type DomainRoute, routeFieldKey } from '../../../../domain'
import { APP } from '../../../../domain/repositories/__fakes__/domainFixtures'
import { mountViewModel } from '../../../__tests__/mountViewModel'
import { DomainRoutesViewModel } from '../DomainRoutes.viewModel.svelte.ts'

const mocks = vi.hoisted(() => ({
	listDomainRoutes: vi.fn(),
	replaceDomainRoutes: vi.fn(),
	getProxyStatus: vi.fn(),
}))
vi.mock('@/modules/ingress/container', () => ({ ingressUseCases: mocks }))

// Las apps del stage salen del árbol del catálogo: se mockea su container, no la red.
const catalog = vi.hoisted(() => ({ listCatalog: vi.fn() }))
vi.mock('@/modules/catalog/container', () => ({ catalogUseCases: catalog }))

const HOST = asHostname('api-staging.tudominio.cl')
const CONNECTIONS: DomainRoute = {
	pathPrefix: '/connections',
	app: 'extractor',
	service: 'extractor',
	port: 8080,
}
const WEBHOOKS: DomainRoute = { ...CONNECTIONS, pathPrefix: '/webhooks' }

const app = (slug: string, services: { name: string; ports: number[] }[]) => ({
	slug,
	services,
})
const TREE = [
	{
		project: { slug: 'auditfy' },
		stages: [
			{
				stage: { slug: 'staging' },
				apps: [
					app('api', [{ name: 'api', ports: [3000] }]),
					app('extractor', [{ name: 'extractor', ports: [8080] }]),
					app('agents', [
						{ name: 'gateway', ports: [8080, 9090] },
						{ name: 'runner', ports: [] },
					]),
				],
			},
			{ stage: { slug: 'production' }, apps: [app('solo-prod', [])] },
		],
	},
	{
		project: { slug: 'otro' },
		stages: [{ stage: { slug: 'staging' }, apps: [app('ajena', [])] }],
	},
]

async function mounted() {
	const { vm } = await mountViewModel(
		() => new DomainRoutesViewModel(() => ({ ...APP, hostname: HOST, target: 'api:3000' })),
	)
	await vi.waitFor(() => expect(vm.routes.isSuccess).toBe(true))
	return vm
}

describe('DomainRoutesViewModel', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		mocks.listDomainRoutes.mockResolvedValue([CONNECTIONS, WEBHOOKS])
		catalog.listCatalog.mockResolvedValue(TREE)
	})

	it('carga las reglas del dominio', async () => {
		const vm = await mounted()

		expect(mocks.listDomainRoutes).toHaveBeenCalledWith(APP, HOST, expect.anything())
		expect(vm.list).toEqual([CONNECTIONS, WEBHOOKS])
		expect(vm.editing).toBe(false)
	})

	it('separa las reglas que van a otras apps de las que van a la misma, con el link a cada app', async () => {
		const metrics: DomainRoute = {
			pathPrefix: '/metrics',
			app: 'api',
			service: 'api',
			port: 9100,
		}
		mocks.listDomainRoutes.mockResolvedValue([CONNECTIONS, metrics, WEBHOOKS])
		const vm = await mounted()

		expect(vm.groups).toEqual({ otherApps: [CONNECTIONS, WEBHOOKS], sameApp: [metrics] })
		// Los Dominios de la app destino, en el mismo proyecto y stage.
		expect(vm.appDomainsHref('extractor')).toBe(
			'/projects/auditfy/stages/staging/apps/extractor/domains',
		)
	})

	it('editar: las filas son las reglas; agregar, cambiar y quitar filas; cancelar no guarda', async () => {
		const vm = await mounted()

		vm.startEdit()
		expect(vm.drafts).toEqual([
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: '8080' },
			{ pathPrefix: '/webhooks', app: 'extractor', service: 'extractor', port: '8080' },
		])

		vm.addRow()
		vm.setField(2, 'prefix', '/events')
		vm.setField(2, 'app', 'agents')
		vm.setField(2, 'service', 'gateway')
		vm.setField(2, 'port', '9090')
		vm.removeRow(0)
		expect(vm.drafts.map((draft) => draft.pathPrefix)).toEqual(['/webhooks', '/events'])

		vm.cancel()
		expect(vm.editing).toBe(false)
		expect(mocks.replaceDomainRoutes).not.toHaveBeenCalled()
		// Volver a editar parte de lo guardado, no de lo que se descartó.
		vm.startEdit()
		expect(vm.drafts.map((draft) => draft.pathPrefix)).toEqual(['/connections', '/webhooks'])
	})

	it('sin reglas, editar arranca con una fila vacía', async () => {
		mocks.listDomainRoutes.mockResolvedValue([])
		const vm = await mounted()

		expect(vm.list).toEqual([])
		vm.startEdit()
		expect(vm.drafts).toEqual([{ pathPrefix: '', app: '', service: '', port: '' }])
	})

	it('sugiere las apps del mismo stage, y los servicios y puertos de la app de cada fila', async () => {
		const vm = await mounted()
		vm.startEdit()
		await vi.waitFor(() => expect(vm.appSuggestions).toEqual(['api', 'extractor', 'agents']))

		vm.setField(1, 'app', 'agents')
		expect(vm.serviceSuggestions(1)).toEqual(['gateway', 'runner'])
		vm.setField(1, 'service', 'gateway')
		expect(vm.portSuggestions(1)).toEqual(['8080', '9090'])
		vm.setField(1, 'app', 'no-existe')
		expect(vm.serviceSuggestions(1)).toEqual([])
	})

	it('valida en el cliente (prefijo y repetidos) sin llamar al backend', async () => {
		const vm = await mounted()
		vm.startEdit()
		vm.setField(0, 'prefix', '/a//b')
		vm.setField(1, 'prefix', '/x')
		vm.addRow()
		vm.setField(2, 'prefix', '/x')
		vm.setField(2, 'app', '')
		vm.setField(2, 'port', '0')

		await vm.save()

		expect(mocks.replaceDomainRoutes).not.toHaveBeenCalled()
		expect(vm.editing).toBe(true)
		expect(vm.errorFor(0, 'prefix')).toBe(m.ingress_route_prefix_double_slash())
		expect(vm.errorFor(1, 'prefix')).toBeNull()
		expect(vm.errorFor(2, 'prefix')).toBe(m.ingress_route_prefix_duplicate())
		expect(vm.errorFor(2, 'app')).toBe(m.ingress_route_app_required())
		expect(vm.errorFor(2, 'service')).toBe(m.ingress_target_service())
		expect(vm.errorFor(2, 'port')).toBe(m.ingress_target_port())

		// Corregir un campo borra su error.
		vm.setField(0, 'prefix', '/a/b')
		expect(vm.errorFor(0, 'prefix')).toBeNull()
	})

	it('guardar reemplaza todas, sale de la edición y avisa', async () => {
		const saved = [CONNECTIONS]
		mocks.replaceDomainRoutes.mockResolvedValue(saved)
		mocks.getProxyStatus.mockResolvedValue(null)
		const vm = await mounted()
		vm.startEdit()
		vm.removeRow(1)

		await vm.save()

		expect(mocks.replaceDomainRoutes).toHaveBeenCalledWith({
			app: APP,
			hostname: HOST,
			routes: [
				{
					pathPrefix: '/connections',
					app: 'extractor',
					service: 'extractor',
					port: '8080',
				},
			],
		})
		expect(vm.editing).toBe(false)
		expect(vm.list).toEqual(saved)
		expect(toasts.items.map((item) => item.title)).toContain(
			m.ingress_routes_saved({ hostname: HOST }),
		)
	})

	it('guardar sin filas borra todas', async () => {
		mocks.replaceDomainRoutes.mockResolvedValue([])
		const vm = await mounted()
		vm.startEdit()
		vm.removeRow(0)
		vm.removeRow(0)

		await vm.save()

		expect(mocks.replaceDomainRoutes).toHaveBeenCalledWith({
			app: APP,
			hostname: HOST,
			routes: [],
		})
		expect(vm.list).toEqual([])
	})

	it('el 422 del backend se muestra en el campo de su fila y sigue editando', async () => {
		mocks.replaceDomainRoutes.mockRejectedValue(
			new ValidationError(
				'no hay una app "fantasma" en auditfy/staging',
				routeFieldKey(1, 'app'),
			),
		)
		const vm = await mounted()
		vm.startEdit()
		vm.setField(1, 'app', 'fantasma')

		await vm.save()

		expect(vm.editing).toBe(true)
		expect(vm.errorFor(1, 'app')).toBe('No hay una app "fantasma" en auditfy/staging')
		expect(vm.formError).toBeNull()
	})

	it('otro error del backend va arriba del editor', async () => {
		const error = new UnavailableError('caído', { reason: 'network' })
		mocks.replaceDomainRoutes.mockRejectedValue(error)
		const vm = await mounted()
		vm.startEdit()

		await vm.save()

		expect(vm.editing).toBe(true)
		expect(vm.formError).toBe(describeError(error))
	})

	it('si las reglas no cargan, muestra el error y deja reintentar', async () => {
		mocks.listDomainRoutes.mockRejectedValueOnce(new UnavailableError('caído'))
		const { vm } = await mountViewModel(
			() => new DomainRoutesViewModel(() => ({ ...APP, hostname: HOST, target: 'api:3000' })),
		)
		await vi.waitFor(() => expect(vm.loadError).not.toBeNull())

		vm.retryLoad()
		await vi.waitFor(() => expect(vm.list).toEqual([CONNECTIONS, WEBHOOKS]))
	})

	it('si falla una recarga mientras se edita, el editor sigue con lo escrito', async () => {
		const vm = await mounted()
		vm.startEdit()
		vm.setField(0, 'prefix', '/cambiado')
		mocks.listDomainRoutes.mockRejectedValueOnce(new UnavailableError('caído'))

		void vm.routes.refetch()
		await vi.waitFor(() => expect(vm.routes.isError).toBe(true))

		// Con reglas ya cargadas, el error de una recarga no es un error de carga.
		expect(vm.loadError).toBeNull()
		expect(vm.editing).toBe(true)
		expect(vm.drafts[0]?.pathPrefix).toBe('/cambiado')
		expect(vm.list).toEqual([CONNECTIONS, WEBHOOKS])
	})
})
