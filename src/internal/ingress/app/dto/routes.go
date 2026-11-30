package dto

// RouteInput es una regla de ruta en el cuerpo de PUT
// {app}/domains/{hostname}/routes (contrato §3.2): app es el slug de una app
// del mismo proyecto y stage que el dominio.
type RouteInput struct {
	PathPrefix    string `json:"path_prefix"`
	App           string `json:"app"`
	TargetService string `json:"target_service"`
	TargetPort    int    `json:"target_port"`
}

// ReplaceRoutesInput es el cuerpo de PUT {app}/domains/{hostname}/routes:
// todas las reglas del dominio. Routes nil (null o ausente) es un error;
// [] borra todas.
type ReplaceRoutesInput struct {
	DomainRef `json:"-"`
	Routes    []RouteInput `json:"routes"`
}

// RouteOutput es una regla de ruta en la respuesta.
type RouteOutput struct {
	PathPrefix    string `json:"path_prefix"`
	App           string `json:"app"`
	TargetService string `json:"target_service"`
	TargetPort    int    `json:"target_port"`
}

// RoutesOutput es la respuesta de GET y PUT {app}/domains/{hostname}/routes:
// las reglas por path_prefix; nunca nil.
type RoutesOutput struct {
	Routes []RouteOutput `json:"routes"`
}

// IncomingRouteOutput es una regla de ruta de un dominio de otra app que
// apunta a la app de GET {app}/incoming-routes: app es el slug de la app
// dueña del dominio, donde se edita.
type IncomingRouteOutput struct {
	Hostname      string `json:"hostname"`
	App           string `json:"app"`
	PathPrefix    string `json:"path_prefix"`
	TargetService string `json:"target_service"`
	TargetPort    int    `json:"target_port"`
}

// IncomingRoutesOutput es la respuesta de GET {app}/incoming-routes: las
// reglas por hostname y path_prefix; nunca nil.
type IncomingRoutesOutput struct {
	Routes []IncomingRouteOutput `json:"routes"`
}
