import { style } from '@vanilla-extract/css'
import { theme } from '@/shared/ui/themes/theme.css'

// "Retención de logs": dos campos lado a lado, hasta 560 px como el resto de Configuración.

export const form = style({ minWidth: 0 })

export const grid = style({
	display: 'grid',
	gridTemplateColumns: 'repeat(auto-fit, minmax(min(200px, 100%), 1fr))',
	gap: theme.space[16],
	maxWidth: '560px',
})
