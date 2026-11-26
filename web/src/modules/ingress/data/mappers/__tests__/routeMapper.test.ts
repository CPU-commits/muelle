import { describe, expect, it } from 'vitest'
import { routeListDtoSchema } from '../../dtos/routeDto'
import { replaceRoutesPayload, routeErrorField, routesFromDto } from '../routeMapper'

const DTO = {
	routes: [
		{
			path_prefix: '/connections',
			app: 'extractor',
			target_service: 'extractor',
			target_port: 8080,
		},
		{ path_prefix: '/webhooks', app: 'hooks', target_service: 'web', target_port: 3000 },
	],
}

describe('routeMapper', () => {
	it('traduce `{"routes":[…]}` del backend a reglas del dominio', () => {
		expect(routesFromDto(routeListDtoSchema.parse(DTO))).toEqual([
			{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
			{ pathPrefix: '/webhooks', app: 'hooks', service: 'web', port: 3000 },
		])
	})

	it('el schema exige `routes` y descarta campos desconocidos', () => {
		expect(routeListDtoSchema.safeParse({}).success).toBe(false)
		expect(routeListDtoSchema.safeParse({ routes: [{ path_prefix: '/a' }] }).success).toBe(
			false,
		)
		expect(
			routeListDtoSchema.parse({ routes: [{ ...DTO.routes[0], id: 7 }] }).routes[0],
		).not.toHaveProperty('id')
	})

	it('arma el cuerpo del PUT con snake_case', () => {
		expect(
			replaceRoutesPayload([
				{ pathPrefix: '/connections', app: 'extractor', service: 'extractor', port: 8080 },
			]),
		).toEqual({
			routes: [
				{
					path_prefix: '/connections',
					app: 'extractor',
					target_service: 'extractor',
					target_port: 8080,
				},
			],
		})
		expect(replaceRoutesPayload([])).toEqual({ routes: [] })
	})

	it.each([
		['routes[0].path_prefix', 'routes[0].prefix'],
		['routes[12].app', 'routes[12].app'],
		['routes[1].target_service', 'routes[1].service'],
		['routes[1].target_port', 'routes[1].port'],
		['routes', 'routes'],
		['otro', 'otro'],
	])('el campo %j del 422 es %j en el panel', (field, expected) => {
		expect(routeErrorField(field)).toBe(expected)
	})
})
