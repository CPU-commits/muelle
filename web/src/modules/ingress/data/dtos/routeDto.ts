import { z } from 'zod'

// Las reglas de ruta de un dominio: `GET` y `PUT {app}/domains/{hostname}/routes` responden
// `{"routes":[…]}` ordenadas por `path_prefix`. `app` es el slug de una app del mismo
// proyecto y stage que el dominio. Los campos desconocidos se descartan.

export const routeDtoSchema = z.object({
	path_prefix: z.string().min(1),
	app: z.string().min(1),
	target_service: z.string().min(1),
	target_port: z.number().int().min(1).max(65535),
})

export const routeListDtoSchema = z.object({ routes: z.array(routeDtoSchema) })

export type RouteDto = z.infer<typeof routeDtoSchema>
export type RouteListDto = z.infer<typeof routeListDtoSchema>

/** Cuerpo de `PUT …/routes`: todas las reglas que quedan (`[]` las borra). */
export interface ReplaceRoutesPayload {
	routes: RouteDto[]
}
