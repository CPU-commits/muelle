import { describe, expect, it } from 'vitest'
import { ValidationError } from '@/shared/domain'
import {
	draftOf,
	EMPTY_ROUTE_DRAFT,
	parseRouteDrafts,
	parseRouteFieldKey,
	routeDraftProblems,
	routeFieldKey,
	type RouteDraft,
	routesByApp,
	sortRoutes,
} from '../domainRoute'

const draft = (overrides: Partial<RouteDraft> = {}): RouteDraft => ({
	pathPrefix: '/connections',
	app: 'extractor',
	service: 'extractor',
	port: '8080',
	...overrides,
})

describe('reglas de ruta de un dominio', () => {
	it('un borrador válido se lee como regla', () => {
		expect(
			parseRouteDrafts([draft(), draft({ pathPrefix: '/webhooks', port: ' 9000 ' })]),
		).toEqual([
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
			{ pathPrefix: '/webhooks', app: 'extractor', service: 'extractor', port: 9000 },
		])
		expect(parseRouteDrafts([])).toEqual([])
	})

	it('un prefijo repetido se marca en la segunda aparición, como el backend', () => {
		const problems = routeDraftProblems([
			draft(),
			draft({ pathPrefix: '/webhooks' }),
			draft(),
			draft(),
		])
		expect(problems).toEqual([
			{ index: 2, field: 'prefix', problem: 'duplicate' },
			{ index: 3, field: 'prefix', problem: 'duplicate' },
		])
		expect(() => parseRouteDrafts([draft(), draft()])).toThrow(
			expect.objectContaining({ field: 'routes[1].prefix', message: 'está repetido' }),
		)
	})

	it('un prefijo inválido no cuenta como repetido', () => {
		expect(
			routeDraftProblems([draft({ pathPrefix: '/a/' }), draft({ pathPrefix: '/a/' })]),
		).toEqual([
			{ index: 0, field: 'prefix', problem: 'trailing_slash' },
			{ index: 1, field: 'prefix', problem: 'trailing_slash' },
		])
	})

	it('junta todos los problemas de cada fila, en orden', () => {
		expect(
			routeDraftProblems([
				draft({ pathPrefix: 'connections', app: ' ', service: 'API', port: '0' }),
				draft({ pathPrefix: '/ok', port: 'x' }),
				draft({ pathPrefix: '/ok2', port: '70000' }),
			]),
		).toEqual([
			{ index: 0, field: 'prefix', problem: 'no_leading_slash' },
			{ index: 0, field: 'app', problem: 'required' },
			{ index: 0, field: 'service', problem: 'invalid' },
			{ index: 0, field: 'port', problem: 'invalid' },
			{ index: 1, field: 'port', problem: 'invalid' },
			{ index: 2, field: 'port', problem: 'invalid' },
		])
	})

	it('el primer problema sale como ValidationError del campo de esa fila', () => {
		let thrown: unknown
		try {
			parseRouteDrafts([draft(), draft({ pathPrefix: '/a?x' })])
		} catch (error) {
			thrown = error
		}
		expect(thrown).toBeInstanceOf(ValidationError)
		expect(thrown).toMatchObject({
			field: 'routes[1].prefix',
			message: 'no puede tener ?, #, *, {, } ni espacios',
		})
	})

	it('la clave del campo va y vuelve', () => {
		expect(routeFieldKey(3, 'service')).toBe('routes[3].service')
		expect(parseRouteFieldKey('routes[3].service')).toEqual({ index: 3, field: 'service' })
		expect(parseRouteFieldKey('routes[0].path_prefix')).toBeNull()
		expect(parseRouteFieldKey('routes')).toBeNull()
		expect(parseRouteFieldKey(undefined)).toBeNull()
	})

	it('ordena por prefijo, como las devuelve el backend', () => {
		const routes = parseRouteDrafts([
			draft({ pathPrefix: '/webhooks' }),
			draft({ pathPrefix: '/connections' }),
			draft({ pathPrefix: '/api/v1/connections' }),
		])
		expect(sortRoutes(routes).map((route) => route.pathPrefix)).toEqual([
			'/api/v1/connections',
			'/connections',
			'/webhooks',
		])
	})

	it('una regla vuelve a ser borrador para editarla; la fila nueva está vacía', () => {
		expect(
			draftOf({
				pathPrefix: '/connections',
				app: 'extractor',
				service: 'extractor',
				port: 8080,
			}),
		).toEqual(draft())
		expect(EMPTY_ROUTE_DRAFT).toEqual({ pathPrefix: '', app: '', service: '', port: '' })
	})

	it('separa las reglas que van a otras apps de las que van a la misma, en su orden', () => {
		const metrics = { pathPrefix: '/metrics', app: 'api', service: 'api', port: 9100 }
		const connections = {
			pathPrefix: '/connections',
			app: 'extractor',
			service: 'extractor',
			port: 8080,
		}
		const webhooks = { ...connections, pathPrefix: '/webhooks', app: 'hooks' }

		expect(routesByApp([connections, metrics, webhooks], 'api')).toEqual({
			otherApps: [connections, webhooks],
			sameApp: [metrics],
		})
		expect(routesByApp([metrics], 'api')).toEqual({ otherApps: [], sameApp: [metrics] })
		expect(routesByApp([], 'api')).toEqual({ otherApps: [], sameApp: [] })
	})
})
