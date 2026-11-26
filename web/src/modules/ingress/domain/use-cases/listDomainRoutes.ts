import { type DomainRoute, sortRoutes } from '../entities/domainRoute'
import type { IngressDeps } from '../repositories/domainRepository'
import type { AppRef } from '../value-objects/appRef'
import type { Hostname } from '../value-objects/hostname'

export type ListDomainRoutes = (
	app: AppRef,
	hostname: Hostname,
	signal?: AbortSignal,
) => Promise<readonly DomainRoute[]>

/** Las reglas de ruta de un dominio, por prefijo. */
export function makeListDomainRoutes({ domains }: IngressDeps): ListDomainRoutes {
	return async (app, hostname, signal) => sortRoutes(await domains.routes(app, hostname, signal))
}
