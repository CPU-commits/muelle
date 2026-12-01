import { style } from '@vanilla-extract/css'
import { theme } from '@/shared/ui/themes/theme.css'

// "Rutas" dentro de la tarjeta de un dominio: una franja debajo de sus datos.
export const section = style({
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[10],
	padding: `${theme.space[14]} ${theme.space[20]}`,
	borderTop: `1px solid ${theme.colors.borders.subtle}`,
	minWidth: 0,
})

export const header = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'center',
	justifyContent: 'space-between',
	gap: theme.space[8],
})

export const heading = style({
	fontSize: theme.typography.fontSize[13],
	fontWeight: theme.typography.fontWeight.medium,
	color: theme.colors.text.secondary,
})

export const muted = style({
	fontSize: theme.typography.fontSize[13],
	color: theme.colors.text.tertiary,
})

export const loadError = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'center',
	gap: theme.space[8],
	fontSize: theme.typography.fontSize[13],
	color: theme.colors.status.errorText,
})

export const routeList = style({
	listStyle: 'none',
	margin: 0,
	padding: 0,
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[6],
})

export const routeItem = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'baseline',
	gap: `${theme.space[2]} ${theme.space[8]}`,
	fontSize: theme.typography.fontSize[13],
	color: theme.colors.text.tertiary,
	overflowWrap: 'anywhere',
})

// "Por defecto": la etiqueta del destino del dominio, antes de `/ → api:3000`.
export const defaultLabel = style({
	color: theme.colors.text.secondary,
	fontWeight: theme.typography.fontWeight.medium,
})

// "Derivadas a otras apps" / "En esta app": un título chico y sus reglas debajo.
export const group = style({
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[6],
	marginTop: theme.space[4],
})

export const groupHeading = style({
	fontSize: theme.typography.fontSize[12],
	fontWeight: theme.typography.fontWeight.medium,
	color: theme.colors.text.tertiary,
})

export const form = style({
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[12],
})

export const rows = style({
	listStyle: 'none',
	margin: 0,
	padding: 0,
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[8],
})

// "/connections  →  extractor  extractor  8080  🗑": envuelve en pantallas angostas.
export const row = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'flex-start',
	gap: theme.space[8],
})

export const prefixField = style({ flex: '3 1 180px', minWidth: 0 })

export const appField = style({ flex: '2 1 120px', minWidth: 0 })

export const serviceField = style({ flex: '2 1 120px', minWidth: 0 })

export const portField = style({ flex: '1 1 80px', minWidth: 0 })

export const arrow = style({
	display: 'inline-flex',
	alignItems: 'center',
	minHeight: theme.control.sm,
	color: theme.colors.text.tertiary,
})

export const fieldError = style({
	marginTop: theme.space[4],
	fontSize: theme.typography.fontSize[12],
	color: theme.colors.status.errorText,
})

export const actions = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'center',
	gap: theme.space[8],
})

export const spacer = style({ flex: '1 1 auto' })
