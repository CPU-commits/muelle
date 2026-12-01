import { createForm, revalidateLogic } from '@tanstack/svelte-form'
import { createMutation, useQueryClient } from '@tanstack/svelte-query'
import { untrack } from 'svelte'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { toast } from '@/shared/ui/stores'
import { ValidationError } from '@/shared/domain'
import { updateAppMutation } from '../../../data'
import {
	type App,
	type AppChanges,
	appRefOf,
	isValidLogRetentionDays,
	isValidLogRetentionDeploys,
} from '../../../domain'
import { catalogErrorMessage, serverFieldMessage } from '../../components/catalogMessages'

/** Los dos campos, como texto (como los escribe la persona). */
export interface LogRetentionValues {
	deploys: string
	days: string
}

type RetentionField = keyof LogRetentionValues

// El campo del formulario de cada campo del dominio que puede nombrar un 422.
const FORM_FIELDS: Readonly<Record<string, RetentionField>> = {
	logRetentionDeploys: 'deploys',
	logRetentionDays: 'days',
}

interface ServerError {
	readonly message: string
	/** El valor que tenía el campo cuando el backend lo rechazó. */
	readonly value: string
}

const valuesOf = (app: App): LogRetentionValues => ({
	deploys: String(app.logRetentionDeploys),
	days: String(app.logRetentionDays),
})

// Vacío o mal escrito es NaN, y la regla lo rechaza con su mensaje de rango.
function toNumber(raw: string): number {
	const text = raw.trim()
	return text === '' ? Number.NaN : Number(text)
}

/**
 * "Retención de logs" de Configuración (contrato §2.13), en los dos tipos de app: conservar
 * los últimos N deploys y borrar los logs de más de X días. Se guarda sola, con su botón:
 * el PATCH lleva solo estas reglas, que no son un cambio de configuración (no dejan cambios
 * pendientes ni piden un deploy). La aplica el job de cada hora.
 */
export class LogRetentionViewModel {
	formError = $state<string | null>(null)
	#serverErrors = $state.raw<Partial<Record<RetentionField, ServerError>>>({})

	readonly form
	readonly #app: () => App
	readonly #client = useQueryClient()
	readonly #update = createMutation(() => updateAppMutation(this.#client))
	readonly #pristine

	constructor(app: () => App) {
		this.#app = app
		// Valida al guardar y, después, en cada cambio (como las tarjetas del spec).
		const form = createForm(() => ({
			defaultValues: untrack(() => valuesOf(app())),
			validationLogic: revalidateLogic(),
			validators: {
				onDynamic: ({ value }: { value: LogRetentionValues }) => this.#validate(value),
			},
			onSubmit: async ({ value }: { value: LogRetentionValues }) => {
				const saved = await this.#save(value)
				if (saved) form.reset(valuesOf(saved))
			},
		}))
		this.form = form
		this.#pristine = form.useSelector((state) => state.isDefaultValue)
	}

	get isPending(): boolean {
		return this.#update.isPending
	}

	/** La tarjeta tiene cambios sin guardar. */
	get isDirty(): boolean {
		return !this.#pristine.current
	}

	/**
	 * El error del backend para un campo, mientras siga con el valor que se rechazó: al
	 * editarlo, desaparece.
	 */
	serverError = (field: RetentionField, value: string): string | null => {
		const error = this.#serverErrors[field]
		return error && error.value === value ? error.message : null
	}

	#validate(values: LogRetentionValues): { fields: Record<string, string> } | undefined {
		const fields: Record<string, string> = {}
		if (!isValidLogRetentionDeploys(toNumber(values.deploys))) {
			fields.deploys = m.catalog_error_retention_deploys()
		}
		if (!isValidLogRetentionDays(toNumber(values.days))) {
			fields.days = m.catalog_error_retention_days()
		}
		return Object.keys(fields).length > 0 ? { fields } : undefined
	}

	/** Devuelve la app guardada, o null si no hubo nada que guardar o falló. */
	async #save(values: LogRetentionValues): Promise<App | null> {
		this.formError = null
		this.#serverErrors = {}
		const app = this.#app()
		const deploys = toNumber(values.deploys)
		const days = toNumber(values.days)
		// Solo lo que cambió: lo demás de la app no viaja.
		const changes: AppChanges = {
			...(deploys === app.logRetentionDeploys ? {} : { logRetentionDeploys: deploys }),
			...(days === app.logRetentionDays ? {} : { logRetentionDays: days }),
		}
		if (Object.keys(changes).length === 0) {
			toast.info(m.catalog_config_no_changes())
			return null
		}
		try {
			const saved = await this.#update.mutateAsync({ ref: appRefOf(app), changes })
			toast.success(m.catalog_retention_saved(), m.catalog_retention_saved_body())
			return saved
		} catch (error) {
			const field =
				error instanceof ValidationError && error.field
					? FORM_FIELDS[error.field]
					: undefined
			if (field && error instanceof ValidationError && error.field) {
				this.#serverErrors = {
					[field]: {
						message: serverFieldMessage(error.field, error.message),
						value: values[field],
					},
				}
				return null
			}
			this.formError = catalogErrorMessage(error)
			return null
		}
	}
}
