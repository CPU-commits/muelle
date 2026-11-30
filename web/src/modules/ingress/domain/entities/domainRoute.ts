import { ValidationError } from '@/shared/domain'
import { isServiceName } from '../value-objects/domainTarget'
import {
	PATH_PREFIX_TEXT,
	type PathPrefixProblem,
	pathPrefixProblem,
} from '../value-objects/pathPrefix'

// Las reglas de ruta de un dominio (contrato: `GET|PUT {app}/domains/{hostname}/routes`):
// lo que pide `pathPrefix`, o algo debajo de `pathPrefix/`, va a `service:port` de la app
// `app`, que es del mismo proyecto y stage que el dominio. Gana el prefijo más largo y la
// ruta llega completa. Lo que no coincide con ninguna va al destino del dominio.

export interface DomainRoute {
	readonly pathPrefix: string
	/** El slug de la app destino, del mismo proyecto y stage. */
	readonly app: string
	readonly service: string
	readonly port: number
}

/** Una fila del editor, tal como se escribe (el puerto es texto). */
export interface RouteDraft {
	readonly pathPrefix: string
	readonly app: string
	readonly service: string
	readonly port: string
}

export const EMPTY_ROUTE_DRAFT: RouteDraft = { pathPrefix: '', app: '', service: '', port: '' }

export function draftOf(route: DomainRoute): RouteDraft {
	return {
		pathPrefix: route.pathPrefix,
		app: route.app,
		service: route.service,
		port: String(route.port),
	}
}

export type RouteField = 'prefix' | 'app' | 'service' | 'port'

export const ROUTE_FIELDS: readonly RouteField[] = ['prefix', 'app', 'service', 'port']

/** Por qué una fila no sirve: los del prefijo, un prefijo repetido, o un campo inválido. */
export type RouteProblemKind = PathPrefixProblem | 'duplicate' | 'required' | 'invalid'

export interface RouteProblem {
	readonly index: number
	readonly field: RouteField
	readonly problem: RouteProblemKind
}

/** El nombre del campo de una fila en un `ValidationError`: `routes[2].prefix`. */
export function routeFieldKey(index: number, field: RouteField): string {
	return `routes[${String(index)}].${field}`
}

const FIELD_KEY = /^routes\[(\d+)\]\.(prefix|app|service|port)$/

export function parseRouteFieldKey(
	key: string | undefined,
): { index: number; field: RouteField } | null {
	const match = key ? FIELD_KEY.exec(key) : null
	if (!match) return null
	return { index: Number(match[1]), field: match[2] as RouteField }
}

const PORT = /^\d{1,5}$/

function portOf(raw: string): number | null {
	const value = raw.trim()
	if (!PORT.test(value)) return null
	const port = Number(value)
	return port >= 1 && port <= 65535 ? port : null
}

/**
 * Todos los problemas de las filas, en orden (fila por fila, campo por campo). Un prefijo
 * válido que ya apareció en una fila anterior es `duplicate` (el backend marca la segunda).
 */
export function routeDraftProblems(drafts: readonly RouteDraft[]): RouteProblem[] {
	const seen = new Set<string>()
	const problems: RouteProblem[] = []
	drafts.forEach((draft, index) => {
		const prefixProblem = pathPrefixProblem(draft.pathPrefix)
		if (prefixProblem) {
			problems.push({ index, field: 'prefix', problem: prefixProblem })
		} else if (seen.has(draft.pathPrefix)) {
			problems.push({ index, field: 'prefix', problem: 'duplicate' })
		} else {
			seen.add(draft.pathPrefix)
		}
		if (draft.app.trim() === '') problems.push({ index, field: 'app', problem: 'required' })
		if (!isServiceName(draft.service.trim())) {
			problems.push({ index, field: 'service', problem: 'invalid' })
		}
		if (portOf(draft.port) === null) problems.push({ index, field: 'port', problem: 'invalid' })
	})
	return problems
}

// El texto de cada problema para el `ValidationError` (logs, y si llega sin traducir). Los
// del prefijo y el repetido son los del backend.
function problemText({ field, problem }: RouteProblem): string {
	if (field === 'prefix') {
		return problem === 'duplicate'
			? 'está repetido'
			: PATH_PREFIX_TEXT[problem as PathPrefixProblem]
	}
	if (field === 'app') return 'es obligatoria'
	if (field === 'service') return 'no es un nombre de servicio válido'
	return 'debe estar entre 1 y 65535'
}

/** Las filas como reglas; el primer problema sale como `ValidationError` de su campo. */
export function parseRouteDrafts(drafts: readonly RouteDraft[]): DomainRoute[] {
	const [first] = routeDraftProblems(drafts)
	if (first)
		throw new ValidationError(problemText(first), routeFieldKey(first.index, first.field))
	return drafts.map((draft) => ({
		pathPrefix: draft.pathPrefix,
		app: draft.app.trim(),
		service: draft.service.trim(),
		port: portOf(draft.port) ?? 0,
	}))
}

/** Por prefijo, como las devuelve el backend (orden de bytes, no de idioma). */
export function sortRoutes(routes: readonly DomainRoute[]): DomainRoute[] {
	return [...routes].sort((a, b) =>
		a.pathPrefix < b.pathPrefix ? -1 : a.pathPrefix > b.pathPrefix ? 1 : 0,
	)
}

/** Las reglas de un dominio de `app`, separadas por destino. */
export interface RoutesByApp {
	/** Las que derivan a otra app del stage. */
	readonly otherApps: readonly DomainRoute[]
	/** Las que van a otro servicio (o puerto) de la misma app. */
	readonly sameApp: readonly DomainRoute[]
}

/** Separa las reglas de un dominio de `app` según su app destino, sin cambiar el orden. */
export function routesByApp(routes: readonly DomainRoute[], app: string): RoutesByApp {
	return {
		otherApps: routes.filter((route) => route.app !== app),
		sameApp: routes.filter((route) => route.app === app),
	}
}
