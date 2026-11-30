package usecases

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/CPU-commits/muelle/src/internal/ingress/app/dto"
	"github.com/CPU-commits/muelle/src/internal/ingress/domain/entity"
	"github.com/CPU-commits/muelle/src/internal/ingress/domain/service"
	sharedrepo "github.com/CPU-commits/muelle/src/shared/domain/repository"
	"github.com/CPU-commits/muelle/src/shared/domain/validate"
)

// ListDomainRoutes es GET {app}/domains/{hostname}/routes (contrato §3.2).
type ListDomainRoutes struct{ d DomainDeps }

func NewListDomainRoutes(d DomainDeps) *ListDomainRoutes { return &ListDomainRoutes{d: d} }

// Execute devuelve las reglas de ruta del dominio, por path_prefix ([] sin
// reglas), con el slug de la app de destino. 404 si la app o el dominio no
// existen, o si el dominio es de otra app.
func (uc *ListDomainRoutes) Execute(ctx context.Context, ref dto.DomainRef) (dto.RoutesOutput, error) {
	app, err := uc.d.app(ctx, ref.AppRef)
	if err != nil {
		return dto.RoutesOutput{}, err
	}
	dom, err := uc.d.domain(ctx, app, ref.Hostname)
	if err != nil {
		return dto.RoutesOutput{}, err
	}
	rs, err := uc.d.Repo.Routes(ctx, dom.ID)
	if err != nil {
		return dto.RoutesOutput{}, fmt.Errorf("ingress: leyendo las reglas de ruta de %s: %w", dom.Hostname, err)
	}
	apps, err := uc.d.Catalog.Apps(context.WithoutCancel(ctx))
	if err != nil {
		return dto.RoutesOutput{}, fmt.Errorf("ingress: leyendo las apps: %w", err)
	}
	out := dto.RoutesOutput{Routes: make([]dto.RouteOutput, 0, len(rs))}
	for _, r := range rs {
		out.Routes = append(out.Routes, dto.RouteOutput{
			PathPrefix: r.PathPrefix, App: apps[r.AppID].Slug, TargetService: r.TargetService, TargetPort: r.TargetPort,
		})
	}
	return out, nil
}

// ListIncomingRoutes es GET {app}/incoming-routes (contrato §3.2).
type ListIncomingRoutes struct{ d DomainDeps }

func NewListIncomingRoutes(d DomainDeps) *ListIncomingRoutes { return &ListIncomingRoutes{d: d} }

// Execute devuelve las reglas de ruta de los dominios de otras apps cuyo
// destino es la app, por hostname y path_prefix ([] sin ninguna), con el
// slug de la app dueña de cada dominio. Las de sus propios dominios no
// están: ya salen en GET {app}/domains/{hostname}/routes. 404 si la app no
// existe.
func (uc *ListIncomingRoutes) Execute(ctx context.Context, ref dto.AppRef) (dto.IncomingRoutesOutput, error) {
	app, err := uc.d.app(ctx, ref)
	if err != nil {
		return dto.IncomingRoutesOutput{}, err
	}
	domains, err := uc.d.Repo.List(ctx)
	if err != nil {
		return dto.IncomingRoutesOutput{}, fmt.Errorf("ingress: leyendo los dominios: %w", err)
	}
	routes, err := uc.d.Repo.AllRoutes(ctx)
	if err != nil {
		return dto.IncomingRoutesOutput{}, fmt.Errorf("ingress: leyendo las reglas de ruta: %w", err)
	}
	apps, err := uc.d.Catalog.Apps(context.WithoutCancel(ctx))
	if err != nil {
		return dto.IncomingRoutesOutput{}, fmt.Errorf("ingress: leyendo las apps: %w", err)
	}
	out := dto.IncomingRoutesOutput{Routes: []dto.IncomingRouteOutput{}}
	// List viene por hostname y AllRoutes, por path_prefix en cada dominio.
	for _, dom := range domains {
		if dom.AppID == app.ID {
			continue
		}
		for _, r := range routes[dom.ID] {
			if r.AppID != app.ID {
				continue
			}
			out.Routes = append(out.Routes, dto.IncomingRouteOutput{
				Hostname: dom.Hostname, App: apps[dom.AppID].Slug, PathPrefix: r.PathPrefix,
				TargetService: r.TargetService, TargetPort: r.TargetPort,
			})
		}
	}
	return out, nil
}

// ReplaceDomainRoutes es PUT {app}/domains/{hostname}/routes (contrato §3.2).
type ReplaceDomainRoutes struct{ d DomainDeps }

func NewReplaceDomainRoutes(d DomainDeps) *ReplaceDomainRoutes { return &ReplaceDomainRoutes{d: d} }

// Execute reemplaza todas las reglas de ruta del dominio por in.Routes ([]
// las borra), con el lock de Ops y el dominio leído dentro: la app y el
// dominio (404, también si el dominio es de otra app); la validación (422,
// con el campo routes[i].…): el prefijo, que no se repita, la app de destino
// (del mismo proyecto y stage que el dominio: Caddy solo comparte red con
// ese stage) y el destino, con la regla de la app de formulario. Lo idéntico
// a lo guardado (en cualquier orden) no guarda, no manda nada a Caddy y no
// audita. Si cambió, guarda, manda la configuración a Caddy fuera del lock y
// audita domain.routes. La fila del dominio no cambia: ni updated_at, ni el
// estado, ni el DNS, ni los certificados. Una app de destino que se borra
// entre que se resuelve y se guarda es 422 en routes, no un 500. Devuelve
// las reglas por path_prefix.
func (uc *ReplaceDomainRoutes) Execute(ctx context.Context, in dto.ReplaceRoutesInput) (dto.RoutesOutput, error) {
	app, err := uc.d.app(ctx, in.AppRef)
	if err != nil {
		return dto.RoutesOutput{}, err
	}
	var hostname string
	changed := false
	err = uc.d.Ops.Do(ctx, uc.d.DomainOp, func(_, dbCtx context.Context) error {
		dom, err := uc.d.domain(dbCtx, app, in.Hostname)
		if err != nil {
			return err
		}
		hostname = dom.Hostname
		rs, err := uc.d.routes(dbCtx, app, dom, in.Routes)
		if err != nil {
			return err
		}
		cur, err := uc.d.Repo.Routes(dbCtx, dom.ID)
		if err != nil {
			return fmt.Errorf("ingress: leyendo las reglas de ruta de %s: %w", dom.Hostname, err)
		}
		if sameRoutes(cur, rs) {
			return nil
		}
		err = uc.d.Repo.ReplaceRoutes(dbCtx, dom.ID, rs)
		if errors.Is(err, sharedrepo.ErrNotFound) {
			// El dominio se leyó con el lock: lo que faltó es una app de
			// destino, borrada después de resolverla.
			return validate.Errorf("routes", "una app de destino ya no existe")
		}
		if err != nil {
			return fmt.Errorf("ingress: guardando las reglas de ruta de %s: %w", dom.Hostname, err)
		}
		changed = true
		return nil
	})
	if err != nil {
		return dto.RoutesOutput{}, err
	}
	if changed {
		uc.d.sync(ctx, false)
		uc.d.audit(ctx, "domain.routes", app, hostname, nil)
	}
	out := dto.RoutesOutput{Routes: make([]dto.RouteOutput, 0, len(in.Routes))}
	for _, r := range in.Routes {
		out.Routes = append(out.Routes, dto.RouteOutput(r))
	}
	slices.SortFunc(out.Routes, func(a, b dto.RouteOutput) int { return cmp.Compare(a.PathPrefix, b.PathPrefix) })
	return out, nil
}

// routes valida las reglas de in para el dominio dom de app y las arma. Cada
// error es un *validate.Error en routes[i].<campo>; nil (routes null o
// ausente) es un error en routes. La app de destino se busca en el proyecto
// y el stage del dominio (los de app).
func (d DomainDeps) routes(ctx context.Context, app service.App, dom entity.Domain, in []dto.RouteInput) ([]entity.Route, error) {
	if in == nil {
		return nil, validate.Errorf("routes", "es obligatorio: [] borra todas las reglas")
	}
	out := make([]entity.Route, 0, len(in))
	seen := map[string]bool{}
	for i, r := range in {
		field := func(name string) string { return fmt.Sprintf("routes[%d].%s", i, name) }
		if err := entity.ValidatePathPrefix(field("path_prefix"), r.PathPrefix); err != nil {
			return nil, err
		}
		if seen[r.PathPrefix] {
			return nil, validate.Errorf(field("path_prefix"), "está repetido")
		}
		seen[r.PathPrefix] = true
		target, err := d.Catalog.App(ctx, app.Project, app.Stage, r.App)
		if errors.Is(err, sharedrepo.ErrNotFound) {
			return nil, validate.Errorf(field("app"), "no hay una app %q en %s/%s", r.App, app.Project, app.Stage)
		}
		if err != nil {
			return nil, fmt.Errorf("ingress: la app %s/%s/%s: %w", app.Project, app.Stage, r.App, err)
		}
		if err := entity.ValidateTarget(r.TargetService, r.TargetPort); err != nil {
			return nil, inRoute(i, err)
		}
		if err := checkFormTarget(target, r.TargetService); err != nil {
			return nil, inRoute(i, err)
		}
		out = append(out, entity.Route{
			DomainID: dom.ID, AppID: target.ID, PathPrefix: r.PathPrefix, TargetService: r.TargetService, TargetPort: r.TargetPort,
		})
	}
	return out, nil
}

// inRoute pone un *validate.Error del destino (target_service o
// target_port) en routes[i]; cualquier otro error va igual.
func inRoute(i int, err error) error {
	if ve, ok := errors.AsType[*validate.Error](err); ok {
		return &validate.Error{Field: fmt.Sprintf("routes[%d].%s", i, ve.Field), Message: ve.Message}
	}
	return err
}

// sameRoutes dice si a y b son las mismas reglas, en cualquier orden: el
// mismo prefijo con la misma app, servicio y puerto.
func sameRoutes(a, b []entity.Route) bool {
	if len(a) != len(b) {
		return false
	}
	type target struct {
		app     int64
		service string
		port    int
	}
	byPrefix := make(map[string]target, len(a))
	for _, r := range a {
		byPrefix[r.PathPrefix] = target{r.AppID, r.TargetService, r.TargetPort}
	}
	for _, r := range b {
		if t, ok := byPrefix[r.PathPrefix]; !ok || t != (target{r.AppID, r.TargetService, r.TargetPort}) {
			return false
		}
	}
	return true
}
