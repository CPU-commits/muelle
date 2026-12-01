import { style } from '@vanilla-extract/css'
import { theme } from '@/shared/ui/themes/theme.css'

// "Rutas entrantes": una tarjeta debajo de los dominios, con una regla por fila.
export const routeList = style({
	listStyle: 'none',
	margin: 0,
	padding: 0,
	display: 'flex',
	flexDirection: 'column',
	gap: theme.space[8],
})

// "api.aumi.cl/webhooks → extractor:8080 · Configurada en backend · Editar en backend":
// envuelve en pantallas angostas.
export const routeItem = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'baseline',
	gap: `${theme.space[2]} ${theme.space[8]}`,
	fontSize: theme.typography.fontSize[13],
	color: theme.colors.text.tertiary,
	overflowWrap: 'anywhere',
})

export const owner = style({ color: theme.colors.text.tertiary })

export const loadError = style({
	display: 'flex',
	flexWrap: 'wrap',
	alignItems: 'center',
	gap: theme.space[8],
	fontSize: theme.typography.fontSize[13],
	color: theme.colors.status.errorText,
})
