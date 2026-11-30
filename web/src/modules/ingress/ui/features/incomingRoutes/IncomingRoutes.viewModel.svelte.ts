import { createQuery, type CreateQueryResult } from '@tanstack/svelte-query'
import { resolve } from '$app/paths'
import { incomingRoutesQuery } from '../../../data'
import { type AppRef, formatTarget, incomingAddress, type IncomingRoute } from '../../../domain'

export interface IncomingRoutesProps {
	readonly project: string
	readonly stage: string
	/** La app destino: la que muestra la sección. */
	readonly app: string
}

/** Una fila: `api.aumi.cl/webhooks → extractor:8080`, configurada en `backend`. */
export interface IncomingRouteRow {
	readonly key: string
	readonly address: string
	readonly target: string
	/** La app dueña del dominio, donde se edita la regla. */
	readonly owner: string
	/** Los Dominios de la app dueña. */
	readonly editHref: string
}

// "Rutas entrantes" (contrato §3.2): las reglas de los dominios de otras apps que mandan
// tráfico a esta, de solo lectura, con un link para editarlas en la app dueña. Sin reglas o
// mientras carga no se muestra; un error queda en la sección, con Reintentar (no ocupa la
// pantalla: los dominios propios siguen a la vista).
export class IncomingRoutesViewModel {
	readonly #props: () => IncomingRoutesProps
	readonly routes: CreateQueryResult<readonly IncomingRoute[], Error>

	constructor(props: () => IncomingRoutesProps) {
		this.#props = props
		this.routes = createQuery(() => incomingRoutesQuery(this.ref))
	}

	get ref(): AppRef {
		const { project, stage, app } = this.#props()
		return { project, stage, app }
	}

	/**
	 * Solo si todavía no hay reglas: con las reglas cargadas, una recarga que falla deja la
	 * lista como estaba.
	 */
	get loadError(): unknown {
		return this.routes.data === undefined ? this.routes.error : null
	}

	get rows(): readonly IncomingRouteRow[] {
		const { project, stage } = this.#props()
		return (this.routes.data ?? []).map((route) => ({
			key: incomingAddress(route),
			address: incomingAddress(route),
			target: formatTarget({ service: route.service, port: route.port }),
			owner: route.app,
			editHref: resolve('/(app)/projects/[p]/stages/[s]/apps/[a]/domains', {
				p: project,
				s: stage,
				a: route.app,
			}),
		}))
	}

	get visible(): boolean {
		return this.rows.length > 0 || this.loadError !== null
	}

	retryLoad = (): void => {
		void this.routes.refetch()
	}
}
