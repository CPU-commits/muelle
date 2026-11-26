import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-svelte'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { asHostname } from '../../../../domain'
import { APP } from '../../../../domain/repositories/__fakes__/domainFixtures'
import DomainRoutesHarness from './DomainRoutesHarness.svelte'

const mocks = vi.hoisted(() => ({ listDomainRoutes: vi.fn(), replaceDomainRoutes: vi.fn() }))
vi.mock('@/modules/ingress/container', () => ({ ingressUseCases: mocks }))
const catalog = vi.hoisted(() => ({ listCatalog: vi.fn() }))
vi.mock('@/modules/catalog/container', () => ({ catalogUseCases: catalog }))

const HOST = asHostname('api-staging.tudominio.cl')

// Solo lo del markup: cada campo de una fila tiene nombre propio (el número de la fila) y
// su error queda asociado al campo. El comportamiento lo prueba el test del viewModel.
describe('DomainRoutes', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		mocks.listDomainRoutes.mockResolvedValue([
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
		])
		catalog.listCatalog.mockResolvedValue([])
	})

	it('el error del prefijo queda asociado a su campo, con el nombre de la fila', async () => {
		// `target` es también una opción de `render`: las props van en `props`.
		const screen = await render(DomainRoutesHarness, {
			props: { ...APP, hostname: HOST, target: 'api:3000' },
		})

		await expect
			.element(
				screen.getByRole('list', { name: m.ingress_routes_list_label({ hostname: HOST }) }),
			)
			.toHaveTextContent('/connections')
		await screen.getByRole('button', { name: m.ingress_routes_edit() }).click()

		const prefix = screen.getByRole('textbox', {
			name: m.ingress_routes_field_label({ field: m.ingress_routes_prefix(), number: 1 }),
		})
		await prefix.fill('/a/')
		await screen.getByRole('button', { name: m.common_save() }).click()

		await expect.element(prefix).toHaveAttribute('aria-invalid', 'true')
		await expect
			.element(prefix)
			.toHaveAccessibleDescription(m.ingress_route_prefix_trailing_slash())
		await expect
			.element(
				screen.getByRole('button', { name: m.ingress_routes_remove_row({ number: 1 }) }),
			)
			.toBeVisible()
		expect(mocks.replaceDomainRoutes).not.toHaveBeenCalled()
	})
})
