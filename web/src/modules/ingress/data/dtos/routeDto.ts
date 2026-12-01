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

// Las rutas entrantes de una app (`GET {app}/incoming-routes`, contrato §3.2): las reglas de
// los dominios de OTRAS apps cuyo destino es esta, con el hostname del dominio; `app` es la
// dueña del dominio. Ordenadas por hostname y prefijo; `[]` sin ninguna.
export const incomingRouteDtoSchema = routeDtoSchema.extend({ hostname: z.string().min(1) })

export const incomingRouteListDtoSchema = z.object({ routes: z.array(incomingRouteDtoSchema) })

export type IncomingRouteListDto = z.infer<typeof incomingRouteListDtoSchema>

/** Cuerpo de `PUT …/routes`: todas las reglas que quedan (`[]` las borra). */
export interface ReplaceRoutesPayload {
	routes: RouteDto[]
}
