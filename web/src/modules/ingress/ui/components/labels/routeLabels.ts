import { m } from '@/shared/ui/i18n/paraglide/messages'
import type { RouteField, RouteProblem } from '../../../domain'

// Los textos de las reglas de ruta de un dominio. Los del prefijo son los mismos que el 422
// del backend (`routes[i].path_prefix: <motivo>`), como oración.

export function routeFieldLabel(field: RouteField): string {
	switch (field) {
		case 'prefix':
			return m.ingress_routes_prefix()
		case 'app':
			return m.ingress_routes_app()
		case 'service':
			return m.ingress_routes_service()
		case 'port':
			return m.ingress_routes_port()
	}
}

export function routeProblemMessage({ field, problem }: RouteProblem): string {
	switch (problem) {
		case 'no_leading_slash':
			return m.ingress_route_prefix_no_leading_slash()
		case 'root':
			return m.ingress_route_prefix_root()
		case 'reserved':
			return m.ingress_route_prefix_reserved()
		case 'double_slash':
			return m.ingress_route_prefix_double_slash()
		case 'trailing_slash':
			return m.ingress_route_prefix_trailing_slash()
		case 'dot_segment':
			return m.ingress_route_prefix_dot_segment()
		case 'duplicate':
			return m.ingress_route_prefix_duplicate()
		case 'required':
			return m.ingress_route_app_required()
		case 'invalid':
			return field === 'port' ? m.ingress_target_port() : m.ingress_target_service()
	}
}
