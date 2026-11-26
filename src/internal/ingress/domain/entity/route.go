package entity

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/CPU-commits/muelle/src/shared/domain/validate"
)

// Route es una regla de ruta de un dominio (tabla domain_routes, contrato
// §3.2): lo que pide PathPrefix, o algo debajo de PathPrefix/, va a
// TargetService:TargetPort de la app AppID, que es del mismo stage que el
// dominio. La ruta llega completa al upstream. Lo que no coincide con
// ninguna regla va al destino del dominio.
type Route struct {
	ID, DomainID, AppID int64
	PathPrefix          string
	TargetService       string
	TargetPort          int
}

// ValidatePathPrefix valida el prefijo de una regla: empieza con /, no es /
// solo (ese es el destino del dominio), no termina con /, no tiene ?, #, *,
// { ni } (Caddy los lee como comodín o placeholder) ni espacios, y está
// normalizado (sin // ni segmentos . o ..). Es *validate.Error en field.
func ValidatePathPrefix(field, p string) error {
	switch {
	case !strings.HasPrefix(p, "/"):
		return validate.Errorf(field, "tiene que empezar con /")
	case p == "/":
		return validate.Errorf(field, "/ solo no es una regla: es el destino del dominio")
	case strings.ContainsAny(p, "?#*{}") || strings.ContainsFunc(p, unicode.IsSpace):
		return validate.Errorf(field, "no puede tener ?, #, *, {, } ni espacios")
	case strings.Contains(p, "//"):
		return validate.Errorf(field, "no puede tener //")
	case strings.HasSuffix(p, "/"):
		return validate.Errorf(field, "no puede terminar con /")
	}
	for seg := range strings.SplitSeq(p[1:], "/") {
		if seg == "." || seg == ".." {
			return validate.Errorf(field, "no puede tener segmentos . ni ..")
		}
	}
	return nil
}

// SortByPrecedence ordena las reglas como las prueba Caddy: el prefijo más
// largo primero (gana el más específico) y, a igual largo, por prefijo.
func SortByPrecedence(rs []Route) {
	slices.SortFunc(rs, func(a, b Route) int {
		if c := cmp.Compare(len(b.PathPrefix), len(a.PathPrefix)); c != 0 {
			return c
		}
		return cmp.Compare(a.PathPrefix, b.PathPrefix)
	})
}
