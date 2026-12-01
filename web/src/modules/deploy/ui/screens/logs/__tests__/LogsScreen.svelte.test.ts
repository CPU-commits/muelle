import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-svelte'
import { createQueryClient } from '@/shared/data/query'
import type { AppLogEvent, StreamAppLogsInput } from '../../../../domain'
import { makeService, makeStatus } from '../../../../domain/repositories/__fakes__/deployFixtures'
import LogsScreenView from './LogsScreenView.svelte'

const mocks = vi.hoisted(() => ({
	getAppStatus: vi.fn(),
	streamAppLogs: vi.fn(),
}))

vi.mock('@/modules/deploy/container', () => ({
	deployUseCases: {
		getAppStatus: mocks.getAppStatus,
		listDeploys: vi.fn(),
		getDeploy: vi.fn(),
		createDeploy: vi.fn(),
		rollback: vi.fn(),
		followDeployLog: vi.fn(),
		streamAppLogs: mocks.streamAppLogs,
	},
}))

/** Un stream que abre y queda abierto hasta que lo cortan. */
async function* openStream(
	_input: StreamAppLogsInput,
	signal: AbortSignal,
): AsyncGenerator<AppLogEvent> {
	yield { kind: 'open' }
	await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve()))
}

describe('LogsScreen', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		mocks.getAppStatus.mockResolvedValue(
			makeStatus([makeService({ name: 'api' }), makeService({ name: 'worker' })]),
		)
		mocks.streamAppLogs.mockImplementation(openStream)
	})

	it('el selector de deploy abre en "Deploy actual" y deja ver todos los deploys', async () => {
		const screen = await render(LogsScreenView, {
			client: createQueryClient({ retry: false }),
		})

		const scope = screen.getByRole('combobox', { name: 'Deploy', exact: true })
		await expect.element(scope).toHaveValue('current')
		const options = scope.getByRole('option')
		await expect.element(options.nth(0)).toHaveTextContent('Deploy actual')
		await expect.element(options.nth(1)).toHaveTextContent('Todos los deploys')
		expect(options.all()).toHaveLength(2)
		// Al lado del de servicio, que sigue igual.
		await expect.element(screen.getByRole('combobox', { name: 'Servicio' })).toHaveValue('api')
		await expect.element(screen.getByText('Esperando líneas del deploy actual…')).toBeVisible()
		expect(mocks.streamAppLogs.mock.calls[0]?.[0]).toMatchObject({ deploy: 'current' })

		await scope.selectOptions('Todos los deploys')

		await expect.element(scope).toHaveValue('all')
		await vi.waitFor(() => expect(mocks.streamAppLogs).toHaveBeenCalledTimes(2))
		expect(mocks.streamAppLogs.mock.calls[1]?.[0]).toMatchObject({
			service: 'api',
			deploy: 'all',
		})
		await expect.element(screen.getByText('Esperando líneas…')).toBeVisible()
	})
})
