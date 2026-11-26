import {
	type DomainRoute,
	parseRouteDrafts,
	type RouteDraft,
	sortRoutes,
} from '../entities/domainRoute'
import type { IngressDeps } from '../repositories/domainRepository'
import type { AppRef } from '../value-objects/appRef'
import type { Hostname } from '../value-objects/hostname'

export interface ReplaceDomainRoutesInput {
	readonly app: AppRef
	readonly hostname: Hostname
	/** Todas las reglas que quedan; `[]` las borra. */
	readonly routes: readonly RouteDraft[]
}

export type ReplaceDomainRoutes = (
	input: ReplaceDomainRoutesInput,
) => Promise<readonly DomainRoute[]>

/**
 * "Guardar" las rutas: reemplaza todas. Un prefijo inválido o repetido, una fila sin app o
 * con un servicio o puerto inválido no llega al backend (`ValidationError` de su campo,
 * `routes[i].prefix`…). Que la app, el servicio y el puerto existan lo valida muelle.
 */
export function makeReplaceDomainRoutes({ domains }: IngressDeps): ReplaceDomainRoutes {
	return async ({ app, hostname, routes }) =>
		sortRoutes(await domains.replaceRoutes(app, hostname, parseRouteDrafts(routes)))
}
