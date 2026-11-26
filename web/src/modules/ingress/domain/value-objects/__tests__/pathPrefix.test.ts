import { describe, expect, it } from 'vitest'
import { ValidationError } from '@/shared/domain'
import { parsePathPrefix, PATH_PREFIX_TEXT, pathPrefixProblem } from '../pathPrefix'

// Las mismas reglas y los mismos mensajes que el backend (`entity.ValidatePathPrefix`):
// el panel avisa antes de mandar, y el texto coincide con el 422 que daría muelle.
describe('prefijo de una regla de ruta', () => {
	it.each(['/connections', '/api/v1/connections', '/webhooks', '/.well-known', '/a..b', '/v1.2'])(
		'%j es válido',
		(prefix) => {
			expect(pathPrefixProblem(prefix)).toBeNull()
			expect(parsePathPrefix(prefix)).toBe(prefix)
		},
	)

	it.each([
		['connections', 'no_leading_slash', 'tiene que empezar con /'],
		['', 'no_leading_slash', 'tiene que empezar con /'],
		['/', 'root', '/ solo no es una regla: es el destino del dominio'],
		['/a/', 'trailing_slash', 'no puede terminar con /'],
		['/a//b', 'double_slash', 'no puede tener //'],
		['//a', 'double_slash', 'no puede tener //'],
		['/a/../b', 'dot_segment', 'no puede tener segmentos . ni ..'],
		['/a/./b', 'dot_segment', 'no puede tener segmentos . ni ..'],
		['/..', 'dot_segment', 'no puede tener segmentos . ni ..'],
		['/a?x', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
		['/a*', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
		['/a#x', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
		['/a{x}', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
		['/a b', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
		['/a\tb', 'reserved', 'no puede tener ?, #, *, {, } ni espacios'],
	])('%j: %s → "%s"', (prefix, problem, text) => {
		expect(pathPrefixProblem(prefix)).toBe(problem)
		expect(PATH_PREFIX_TEXT[problem as keyof typeof PATH_PREFIX_TEXT]).toBe(text)
		let thrown: unknown
		try {
			parsePathPrefix(prefix, 'routes[2].prefix')
		} catch (error) {
			thrown = error
		}
		expect(thrown).toBeInstanceOf(ValidationError)
		expect(thrown).toMatchObject({ field: 'routes[2].prefix', message: text })
	})

	it('no recorta espacios: " /a" es como lo ve el backend', () => {
		expect(pathPrefixProblem(' /a')).toBe('no_leading_slash')
		expect(pathPrefixProblem('/a ')).toBe('reserved')
	})
})
