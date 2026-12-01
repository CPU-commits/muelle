import { type IncomingRoute, sortIncomingRoutes } from '../entities/incomingRoute'
import type { IngressDeps } from '../repositories/domainRepository'
import type { AppRef } from '../value-objects/appRef'

export type ListIncomingRoutes = (
	app: AppRef,
	signal?: AbortSignal,
) => Promise<readonly IncomingRoute[]>

/** Las reglas de dominios de otras apps que van a esta, por hostname y prefijo. */
export function makeListIncomingRoutes({ domains }: IngressDeps): ListIncomingRoutes {
	return async (app, signal) => sortIncomingRoutes(await domains.incomingRoutes(app, signal))
}
