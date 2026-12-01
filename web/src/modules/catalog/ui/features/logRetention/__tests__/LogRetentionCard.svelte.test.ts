import { beforeEach, describe, expect, it, vi } from 'vitest'
import { page } from 'vitest/browser'
import { render } from 'vitest-browser-svelte'
import { createQueryClient } from '@/shared/data/query'
import { fakeComposeApp } from '../../../../domain/repositories/__fakes__/inMemoryCatalogRepository'
import LogRetentionHarness from './LogRetentionHarness.svelte'

const mocks = vi.hoisted(() => ({ updateApp: vi.fn() }))

vi.mock('@/modules/catalog/container', () => ({
	catalogUseCases: {
		listCatalog: vi.fn(),
		createProject: vi.fn(),
		renameProject: vi.fn(),
		deleteProject: vi.fn(),
		createStage: vi.fn(),
		deleteStage: vi.fn(),
		getApp: vi.fn(),
		createApp: vi.fn(),
		updateApp: mocks.updateApp,
		deleteApp: vi.fn(),
	},
}))

const app = fakeComposeApp('aumi-agents', 'staging', 'agents')

const show = () => render(LogRetentionHarness, { client: createQueryClient({ retry: false }), app })

describe('LogRetentionCard', () => {
	beforeEach(() => {
		vi.clearAllMocks()
	})

	it('muestra las dos reglas con su ayuda y cómo se aplican', async () => {
		await show()

		await expect.element(page.getByRole('heading', { name: 'Retención de logs' })).toBeVisible()
		await expect
			.element(
				page.getByText(
					'Se borra lo que no cumpla cualquiera de las dos. Se aplica cada hora y no requiere deploy.',
				),
			)
			.toBeVisible()
		const deploys = page.getByLabelText('Conservar los últimos N deploys')
		const days = page.getByLabelText('Borrar los logs de más de X días')
		await expect.element(deploys).toHaveValue(0)
		await expect.element(days).toHaveValue(0)
		await expect.element(deploys).toHaveAccessibleDescription('0 = sin límite')
		await expect.element(days).toHaveAccessibleDescription('0 = sin límite')
		await expect.element(page.getByRole('button', { name: 'Guardar' })).toBeVisible()
	})

	it('un valor fuera de rango no se manda: el error reemplaza la ayuda de su campo', async () => {
		await show()

		await page.getByLabelText('Borrar los logs de más de X días').fill('366')
		await page.getByRole('button', { name: 'Guardar' }).click()

		const days = page.getByLabelText('Borrar los logs de más de X días')
		await expect.element(days).toHaveAccessibleDescription('Debe estar entre 0 y 365.')
		await expect.element(days).toHaveAttribute('aria-invalid', 'true')
		await expect
			.element(page.getByLabelText('Conservar los últimos N deploys'))
			.toHaveAccessibleDescription('0 = sin límite')
		expect(mocks.updateApp).not.toHaveBeenCalled()
	})
})
