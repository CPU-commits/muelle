import { beforeEach, describe, expect, it, vi } from 'vitest'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { toast } from '@/shared/ui/stores'
import { ValidationError } from '@/shared/domain'
import { type App, AppNotFound, appRefFrom } from '../../../../domain'
import {
	fakeComposeApp,
	fakeServiceApp,
} from '../../../../domain/repositories/__fakes__/inMemoryCatalogRepository'
import { mountViewModel } from '../../../__tests__/mountViewModel'
import { LogRetentionViewModel } from '../LogRetention.viewModel.svelte.ts'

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

// Desplegada y al día: guardar la retención no la deja con cambios pendientes.
const service = fakeServiceApp('auditfy', 'staging', 'api', {
	logRetentionDeploys: 10,
	logRetentionDays: 30,
	lastDeployedAt: new Date('2026-10-02T00:00:00.000Z'),
})
const compose = fakeComposeApp('aumi-agents', 'staging', 'agents')
const ref = appRefFrom('auditfy', 'staging', 'api')

const mount = (app: App = service) => mountViewModel(() => new LogRetentionViewModel(() => app))

const errorsOf = (vm: LogRetentionViewModel, field: 'deploys' | 'days') =>
	vm.form.getFieldMeta(field)?.errors ?? []

describe('LogRetentionViewModel', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		// Como el backend: la retención no es un cambio de configuración.
		mocks.updateApp.mockImplementation(async ({ changes }: { changes: object }) => ({
			...service,
			...changes,
		}))
	})

	it('arranca con la retención guardada de la app, sin cambios', async () => {
		const vm = await mount()

		expect(vm.form.state.values).toEqual({ deploys: '10', days: '30' })
		expect(vm.isDirty).toBe(false)
		expect(vm.formError).toBeNull()
	})

	it('guardar manda solo las dos reglas, nada de configuración, y no habla de deploy pendiente', async () => {
		const success = vi.spyOn(toast, 'success')
		const vm = await mount()

		vm.form.setFieldValue('deploys', ' 5 ')
		vm.form.setFieldValue('days', '7')
		expect(vm.isDirty).toBe(true)
		await vm.form.handleSubmit()

		expect(mocks.updateApp).toHaveBeenCalledTimes(1)
		expect(mocks.updateApp).toHaveBeenCalledWith({
			ref,
			changes: { logRetentionDeploys: 5, logRetentionDays: 7 },
		})
		expect(success).toHaveBeenCalledWith(
			m.catalog_retention_saved(),
			m.catalog_retention_saved_body(),
		)
		expect(success).not.toHaveBeenCalledWith(expect.anything(), m.catalog_config_saved_body())
		// Lo guardado es el punto de partida: ya no hay cambios.
		expect(vm.form.state.values).toEqual({ deploys: '5', days: '7' })
		expect(vm.isDirty).toBe(false)
	})

	it('manda solo la regla que cambió', async () => {
		const vm = await mount()

		vm.form.setFieldValue('days', '0')
		await vm.form.handleSubmit()

		expect(mocks.updateApp).toHaveBeenCalledWith({ ref, changes: { logRetentionDays: 0 } })
	})

	it('en una app compose también: el YAML no viaja', async () => {
		const vm = await mount(compose)

		vm.form.setFieldValue('deploys', '3')
		await vm.form.handleSubmit()

		expect(mocks.updateApp).toHaveBeenCalledWith({
			ref: appRefFrom('aumi-agents', 'staging', 'agents'),
			changes: { logRetentionDeploys: 3 },
		})
	})

	it('sin cambios no llama al backend y lo dice', async () => {
		const info = vi.spyOn(toast, 'info')
		const vm = await mount()

		await vm.form.handleSubmit()

		expect(mocks.updateApp).not.toHaveBeenCalled()
		expect(info).toHaveBeenCalledWith(m.catalog_config_no_changes())
	})

	it('valida los rangos del backend antes de mandar: deploys de 0 a 100', async () => {
		const vm = await mount()

		for (const value of ['101', '-1', '2.5', '']) {
			vm.form.setFieldValue('deploys', value)
			await vm.form.handleSubmit()
			expect(errorsOf(vm, 'deploys'), value).toContain(m.catalog_error_retention_deploys())
		}
		expect(mocks.updateApp).not.toHaveBeenCalled()

		for (const value of ['0', '100']) {
			vm.form.setFieldValue('deploys', value)
			await vm.form.handleSubmit()
			expect(errorsOf(vm, 'deploys'), value).toEqual([])
			expect(mocks.updateApp).toHaveBeenLastCalledWith({
				ref,
				changes: { logRetentionDeploys: Number(value) },
			})
		}
	})

	it('valida los rangos del backend antes de mandar: días de 0 a 365', async () => {
		const vm = await mount()

		for (const value of ['366', '-1']) {
			vm.form.setFieldValue('days', value)
			await vm.form.handleSubmit()
			expect(errorsOf(vm, 'days'), value).toContain(m.catalog_error_retention_days())
			expect(errorsOf(vm, 'deploys')).toEqual([])
		}
		expect(mocks.updateApp).not.toHaveBeenCalled()

		for (const value of ['0', '365']) {
			vm.form.setFieldValue('days', value)
			await vm.form.handleSubmit()
			expect(mocks.updateApp).toHaveBeenLastCalledWith({
				ref,
				changes: { logRetentionDays: Number(value) },
			})
		}
	})

	it('un 422 del backend va a su campo, traducido, hasta que se edita', async () => {
		mocks.updateApp.mockRejectedValue(
			new ValidationError('debe estar entre 0 y 365', 'logRetentionDays'),
		)
		const vm = await mount()

		vm.form.setFieldValue('days', '90')
		await vm.form.handleSubmit()

		expect(vm.serverError('days', '90')).toBe(m.catalog_error_retention_days())
		expect(vm.serverError('days', '91')).toBeNull()
		expect(vm.serverError('deploys', '10')).toBeNull()
		expect(vm.formError).toBeNull()
		expect(vm.isDirty).toBe(true)
	})

	it('otro error va arriba de la tarjeta', async () => {
		mocks.updateApp.mockRejectedValue(new AppNotFound())
		const vm = await mount()

		vm.form.setFieldValue('deploys', '20')
		await vm.form.handleSubmit()

		expect(vm.formError).toBe(m.catalog_error_app_not_found())
	})
})
