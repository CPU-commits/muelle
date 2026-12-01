import {
	asHostname,
	type DomainRoute,
	type IncomingRoute,
	type RouteField,
	routeFieldKey,
} from '../../domain'
import type { IncomingRouteListDto, ReplaceRoutesPayload, RouteListDto } from '../dtos/routeDto'

export function routesFromDto(dto: RouteListDto): DomainRoute[] {
	return dto.routes.map((route) => ({
		pathPrefix: route.path_prefix,
		app: route.app,
		service: route.target_service,
		port: route.target_port,
	}))
}

export function incomingRoutesFromDto(dto: IncomingRouteListDto): IncomingRoute[] {
	return dto.routes.map((route) => ({
		hostname: asHostname(route.hostname),
		app: route.app,
		pathPrefix: route.path_prefix,
		service: route.target_service,
		port: route.target_port,
	}))
}

export function replaceRoutesPayload(routes: readonly DomainRoute[]): ReplaceRoutesPayload {
	return {
		routes: routes.map((route) => ({
			path_prefix: route.pathPrefix,
			app: route.app,
			target_service: route.service,
			target_port: route.port,
		})),
	}
}

const API_FIELDS: Readonly<Record<string, RouteField>> = {
	path_prefix: 'prefix',
	app: 'app',
	target_service: 'service',
	target_port: 'port',
}

const API_FIELD = /^routes\[(\d+)\]\.([a-z_]+)$/

/**
 * El campo de un 422 (`routes[1].target_service`) con el nombre del panel
 * (`routes[1].service`). Lo demás (`routes`, uno desconocido) queda como vino.
 */
export function routeErrorField(field: string): string {
	const match = API_FIELD.exec(field)
	const name = match ? API_FIELDS[match[2] ?? ''] : undefined
	return match && name ? routeFieldKey(Number(match[1]), name) : field
}
