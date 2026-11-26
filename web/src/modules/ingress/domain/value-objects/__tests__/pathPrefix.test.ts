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

	// Los espacios son los de Go `unicode.IsSpace`, no los de `\s` de JavaScript.
	it.each([
		['\u000b', 'VT'],
		['\u0085', 'NEL'],
		['\u00a0', 'NBSP'],
		['\u1680', 'OGHAM'],
		['\u2000', 'EN QUAD'],
		['\u200a', 'HAIR SPACE'],
		['\u2028', 'LINE SEPARATOR'],
		['\u2029', 'PARAGRAPH SEPARATOR'],
		['\u202f', 'NNBSP'],
		['\u205f', 'MMSP'],
		['\u3000', 'IDEOGRAPHIC SPACE'],
	])('%j (%s) es un espacio, como en Go', (space) => {
		expect(pathPrefixProblem(`/a${space}b`)).toBe('reserved')
	})

	it('U+FEFF no es un espacio para Go: el prefijo es válido', () => {
		expect(pathPrefixProblem('/a\ufeffb')).toBeNull()
	})

	it('no recorta espacios: " /a" es como lo ve el backend', () => {
		expect(pathPrefixProblem(' /a')).toBe('no_leading_slash')
		expect(pathPrefixProblem('/a ')).toBe('reserved')
	})
})
