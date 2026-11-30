import type { Hostname } from '../value-objects/hostname'

// Las rutas entrantes de una app (contrato §3.2: `GET {app}/incoming-routes`): las reglas de
// los dominios de OTRAS apps del stage cuyo destino es esta app. Se configuran y se editan
// en la app dueña del dominio; acá solo se leen.

export interface IncomingRoute {
	/** El dominio que tiene la regla. */
	readonly hostname: Hostname
	/** El slug de la app dueña del dominio (donde se edita la regla). */
	readonly app: string
	readonly pathPrefix: string
	/** El servicio y el puerto de esta app al que va lo que coincide con la regla. */
	readonly service: string
	readonly port: number
}

/** Lo que coincide con la regla, como se escribe: `api.aumi.cl/webhooks`. */
export function incomingAddress(route: IncomingRoute): string {
	return `${route.hostname}${route.pathPrefix}`
}

/** Por hostname y después por prefijo, como las devuelve el backend (orden de bytes). */
export function sortIncomingRoutes(routes: readonly IncomingRoute[]): IncomingRoute[] {
	const compare = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0)
	return [...routes].sort(
		(a, b) => compare(a.hostname, b.hostname) || compare(a.pathPrefix, b.pathPrefix),
	)
}
