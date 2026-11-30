import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-svelte'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { UnavailableError } from '@/shared/domain'
import { asHostname } from '../../../../domain'
import { APP } from '../../../../domain/repositories/__fakes__/domainFixtures'
import IncomingRoutesHarness from './IncomingRoutesHarness.svelte'

const mocks = vi.hoisted(() => ({ listIncomingRoutes: vi.fn() }))
vi.mock('@/modules/ingress/container', () => ({ ingressUseCases: mocks }))

const WEBHOOKS = {
	hostname: asHostname('api.aumi.cl'),
	app: 'backend',
	pathPrefix: '/webhooks',
	service: 'extractor',
	port: 8080,
}

// Lo del markup: la sección con su título, cada fila con la regla, de dónde viene y el link
// para editarla. El comportamiento lo prueba el test del viewModel.
describe('IncomingRoutes', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		mocks.listIncomingRoutes.mockResolvedValue([WEBHOOKS])
	})

	it('cada regla dice a dónde va, en qué app se configuró y lleva a editarla ahí', async () => {
		const screen = await render(IncomingRoutesHarness, { props: APP })
		const section = screen.getByRole('region', { name: m.ingress_incoming_title() })

		await expect.element(section).toHaveTextContent('api.aumi.cl/webhooks')
		await expect.element(section).toHaveTextContent('extractor:8080')
		await expect
			.element(section)
			.toHaveTextContent(m.ingress_incoming_owner({ app: 'backend' }))
		const edit = section.getByRole('link', {
			name: m.ingress_incoming_edit_label({ route: 'api.aumi.cl/webhooks', app: 'backend' }),
		})
		await expect.element(edit).toHaveTextContent(m.ingress_incoming_edit({ app: 'backend' }))
		await expect
			.element(edit)
			.toHaveAttribute('href', '/projects/auditfy/stages/staging/apps/backend/domains')
	})

	it('sin rutas entrantes no dibuja nada', async () => {
		mocks.listIncomingRoutes.mockResolvedValue([])
		const screen = await render(IncomingRoutesHarness, { props: APP })

		await vi.waitFor(() => expect(mocks.listIncomingRoutes).toHaveBeenCalled())
		await expect
			.element(screen.getByRole('region', { name: m.ingress_incoming_title() }))
			.not.toBeInTheDocument()
	})

	it('un error queda en la sección, con Reintentar', async () => {
		mocks.listIncomingRoutes.mockRejectedValue(
			new UnavailableError('caído', { reason: 'server' }),
		)
		const screen = await render(IncomingRoutesHarness, { props: APP })
		const section = screen.getByRole('region', { name: m.ingress_incoming_title() })

		await expect.element(section).toHaveTextContent(m.ingress_incoming_load_error())
		await expect.element(section.getByRole('button', { name: m.common_retry() })).toBeVisible()
	})
})
