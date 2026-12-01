import type { AppDomain, DomainChanges, NewDomain } from '../entities/appDomain'
import type { DomainRoute } from '../entities/domainRoute'
import type { IncomingRoute } from '../entities/incomingRoute'
import type { AppRef } from '../value-objects/appRef'
import type { Hostname } from '../value-objects/hostname'

// El PUERTO del módulo: los dominios de una app (Fase 3, spec §8, §9 y §10).
export interface DomainRepository {
	list(app: AppRef, signal?: AbortSignal): Promise<readonly AppDomain[]>
	/** `HostnameTaken` si el hostname ya existe en muelle. */
	create(app: AppRef, domain: NewDomain): Promise<AppDomain>
	update(app: AppRef, hostname: Hostname, changes: DomainChanges): Promise<AppDomain>
	remove(app: AppRef, hostname: Hostname): Promise<void>
	/** Toma el registro que ya existía en Cloudflare (§9). `NothingToAdopt` si no hay. */
	adopt(app: AppRef, hostname: Hostname): Promise<AppDomain>
	/** Reintenta el DNS y la verificación del certificado. */
	retry(app: AppRef, hostname: Hostname): Promise<AppDomain>
	/** Las reglas de ruta del dominio (`[]` sin reglas). `DomainNotFound` si no es de la app. */
	routes(app: AppRef, hostname: Hostname, signal?: AbortSignal): Promise<readonly DomainRoute[]>
	/** Reemplaza todas las reglas (`[]` las borra) y devuelve las que quedaron. */
	replaceRoutes(
		app: AppRef,
		hostname: Hostname,
		routes: readonly DomainRoute[],
	): Promise<readonly DomainRoute[]>
	/** Las reglas de dominios de otras apps cuyo destino es esta (`[]` sin ninguna). */
	incomingRoutes(app: AppRef, signal?: AbortSignal): Promise<readonly IncomingRoute[]>
}

export interface IngressDeps {
	readonly domains: DomainRepository
}
