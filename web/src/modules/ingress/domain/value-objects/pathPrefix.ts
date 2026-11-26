import { ValidationError } from '@/shared/domain'

// El prefijo de una regla de ruta de un dominio (`path_prefix`): coincide con el prefijo y
// con lo que cuelga de `prefijo/`. Las reglas y los textos son los del backend
// (`entity.ValidatePathPrefix`), en el mismo orden, así el aviso del panel es el mismo que
// el 422 de muelle. Sin recortar espacios: lo que se escribe es lo que se manda.

/** Por qué un prefijo no sirve; la UI lo traduce. */
export type PathPrefixProblem =
	| 'no_leading_slash'
	| 'root'
	| 'reserved'
	| 'double_slash'
	| 'trailing_slash'
	| 'dot_segment'

/** El texto exacto del backend para cada problema (`routes[i].path_prefix: <texto>`). */
export const PATH_PREFIX_TEXT: Readonly<Record<PathPrefixProblem, string>> = {
	no_leading_slash: 'tiene que empezar con /',
	root: '/ solo no es una regla: es el destino del dominio',
	reserved: 'no puede tener ?, #, *, {, } ni espacios',
	double_slash: 'no puede tener //',
	trailing_slash: 'no puede terminar con /',
	dot_segment: 'no puede tener segmentos . ni ..',
}

// `?`, `#`, `*`, `{`, `}` (Caddy los lee como comodín o placeholder) y cualquier espacio.
// Los espacios son exactamente los de Go `unicode.IsSpace` (no `\s`, que suma U+FEFF y no
// tiene U+0085).
const RESERVED = /[?#*{}\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/

export function pathPrefixProblem(raw: string): PathPrefixProblem | null {
	if (!raw.startsWith('/')) return 'no_leading_slash'
	if (raw === '/') return 'root'
	if (RESERVED.test(raw)) return 'reserved'
	if (raw.includes('//')) return 'double_slash'
	if (raw.endsWith('/')) return 'trailing_slash'
	const segments = raw.slice(1).split('/')
	if (segments.some((segment) => segment === '.' || segment === '..')) return 'dot_segment'
	return null
}

export function parsePathPrefix(raw: string, field = 'pathPrefix'): string {
	const problem = pathPrefixProblem(raw)
	if (problem) throw new ValidationError(PATH_PREFIX_TEXT[problem], field)
	return raw
}
