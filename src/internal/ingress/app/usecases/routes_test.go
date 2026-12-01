package usecases

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/CPU-commits/muelle/src/internal/ingress/app/dto"
	"github.com/CPU-commits/muelle/src/internal/ingress/domain/entity"
	"github.com/CPU-commits/muelle/src/internal/ingress/domain/service"
	"github.com/CPU-commits/muelle/src/internal/ingress/ingresstest"
	sharedrepo "github.com/CPU-commits/muelle/src/shared/domain/repository"
	"github.com/CPU-commits/muelle/src/shared/domain/validate"
)

// routesFixture es ucFixture con el dominio api.tudominio.cl de la app api y
// dos apps más: worker (de formulario) en auditfy/staging y web en
// auditfy/production, otro stage.
func newRoutesUCFixture(t *testing.T) (*ucFixture, entity.Domain) {
	t.Helper()
	f := newUCFixture(t)
	ingresstest.App(t, f.db, "auditfy", "staging", "worker", "service")
	ingresstest.App(t, f.db, "auditfy", "production", "web", "service")
	return f, f.put(t, nil)
}

var apiDomainRef = dto.DomainRef{AppRef: apiRef, Hostname: dnsHost}

func (f *ucFixture) replaceRoutes(t *testing.T, routes []dto.RouteInput) dto.RoutesOutput {
	t.Helper()
	out, err := NewReplaceDomainRoutes(f.deps).Execute(context.Background(), dto.ReplaceRoutesInput{DomainRef: apiDomainRef, Routes: routes})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// storedRoutes son las reglas del dominio en la base.
func (f *ucFixture) storedRoutes(t *testing.T, domainID int64) []entity.Route {
	t.Helper()
	rs, err := f.repo.Routes(context.Background(), domainID)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// PUT reemplaza todas las reglas y responde las nuevas por path_prefix; GET
// las lista igual. Un cambio manda la configuración a Caddy y audita
// domain.routes; uno idéntico (en otro orden) no hace nada. [] las borra. La
// fila del dominio (updated_at, estado, DNS, certificado) no cambia.
func TestReplaceDomainRoutes(t *testing.T) {
	f, dom := newRoutesUCFixture(t)
	ctx := context.Background()
	list := NewListDomainRoutes(f.deps)

	got, err := list.Execute(ctx, apiDomainRef)
	if err != nil || got.Routes == nil || len(got.Routes) != 0 {
		t.Fatalf("sin reglas: %#v %v", got, err)
	}

	loads := len(f.caddy.Loads())
	f.clock.Advance(time.Minute)
	in := []dto.RouteInput{
		{PathPrefix: "/webhooks", App: "worker", TargetService: "worker", TargetPort: 8080},
		{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080},
		{PathPrefix: "/api/v1/connections", App: "api", TargetService: "api", TargetPort: 3001},
	}
	want := dto.RoutesOutput{Routes: []dto.RouteOutput{
		{PathPrefix: "/api/v1/connections", App: "api", TargetService: "api", TargetPort: 3001},
		{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080},
		{PathPrefix: "/webhooks", App: "worker", TargetService: "worker", TargetPort: 8080},
	}}
	if out := f.replaceRoutes(t, in); !reflect.DeepEqual(out, want) {
		t.Fatalf("PUT:\n%+v\nesperaba\n%+v", out, want)
	}
	if got, err := list.Execute(ctx, apiDomainRef); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("GET:\n%+v %v\nesperaba\n%+v", got, err, want)
	}
	if n := len(f.caddy.Loads()); n != loads+1 {
		t.Fatalf("POST /load: %d, esperaba %d", n, loads+1)
	}
	audit := "domain.routes domain:" + dnsHost + ` {"app":"auditfy/staging/api"}`
	if got := f.audits(t); !reflect.DeepEqual(got, []string{audit}) {
		t.Fatalf("auditoría: %v", got)
	}
	if got := f.get(t, dnsHost); got != dom {
		t.Fatalf("la fila del dominio cambió:\n%+v\nesperaba\n%+v", got, dom)
	}

	// Lo mismo en otro orden: no guarda, no manda nada a Caddy, no audita.
	before := f.storedRoutes(t, dom.ID)
	same := []dto.RouteInput{in[2], in[0], in[1]}
	if out := f.replaceRoutes(t, same); !reflect.DeepEqual(out, want) {
		t.Fatalf("PUT idéntico: %+v", out)
	}
	if got := f.storedRoutes(t, dom.ID); !reflect.DeepEqual(got, before) {
		t.Fatalf("un PUT idéntico reescribió las reglas:\n%+v\n%+v", got, before)
	}
	if n := len(f.caddy.Loads()); n != loads+1 {
		t.Fatalf("un PUT idéntico mandó la configuración: %d", n)
	}
	if got := f.audits(t); len(got) != 1 {
		t.Fatalf("un PUT idéntico auditó: %v", got)
	}

	// Cambiar solo el puerto de una regla es un cambio.
	in[0].TargetPort = 9090
	out := f.replaceRoutes(t, in)
	if out.Routes[2].TargetPort != 9090 || len(f.audits(t)) != 2 || len(f.caddy.Loads()) != loads+2 {
		t.Fatalf("cambio de puerto: %+v, %v", out, f.audits(t))
	}

	// Reemplaza todo: lo que no viene se borra.
	out = f.replaceRoutes(t, in[1:2])
	if len(out.Routes) != 1 || out.Routes[0].PathPrefix != "/connections" || len(f.storedRoutes(t, dom.ID)) != 1 {
		t.Fatalf("reemplazo: %+v", out)
	}

	// [] las borra todas; otra vez [] no es un cambio.
	if out := f.replaceRoutes(t, []dto.RouteInput{}); out.Routes == nil || len(out.Routes) != 0 {
		t.Fatalf("[]: %#v", out)
	}
	if got := f.storedRoutes(t, dom.ID); len(got) != 0 {
		t.Fatalf("quedaron reglas: %+v", got)
	}
	f.replaceRoutes(t, []dto.RouteInput{})
	if got := f.audits(t); len(got) != 4 || got[3] != audit {
		t.Fatalf("auditoría: %v", got)
	}
	if n := len(f.caddy.Loads()); n != loads+4 {
		t.Fatalf("POST /load: %d, esperaba %d", n, loads+4)
	}
	if got := f.get(t, dnsHost); got != dom {
		t.Fatalf("la fila del dominio cambió:\n%+v\nesperaba\n%+v", got, dom)
	}
}

// Los errores de validación (422) nombran la regla y el campo, y no cambian
// nada: ni las reglas, ni Caddy, ni la auditoría.
func TestReplaceDomainRoutesValidation(t *testing.T) {
	f, dom := newRoutesUCFixture(t)
	ok := dto.RouteInput{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080}
	f.replaceRoutes(t, []dto.RouteInput{ok})
	before := f.storedRoutes(t, dom.ID)
	loads, audits := len(f.caddy.Loads()), f.audits(t)

	with := func(mod func(*dto.RouteInput)) dto.RouteInput {
		r := ok
		r.PathPrefix = "/webhooks"
		mod(&r)
		return r
	}
	for _, c := range []struct {
		name   string
		routes []dto.RouteInput
		field  string
		msg    string
	}{
		{"routes null", nil, "routes", "es obligatorio: [] borra todas las reglas"},
		{"prefijo sin /", []dto.RouteInput{ok, with(func(r *dto.RouteInput) { r.PathPrefix = "connections" })},
			"routes[1].path_prefix", "tiene que empezar con /"},
		{"prefijo /", []dto.RouteInput{with(func(r *dto.RouteInput) { r.PathPrefix = "/" })},
			"routes[0].path_prefix", "/ solo no es una regla: es el destino del dominio"},
		{"prefijo con / al final", []dto.RouteInput{with(func(r *dto.RouteInput) { r.PathPrefix = "/a/" })},
			"routes[0].path_prefix", "no puede terminar con /"},
		{"prefijo con ..", []dto.RouteInput{with(func(r *dto.RouteInput) { r.PathPrefix = "/a/../b" })},
			"routes[0].path_prefix", "no puede tener segmentos . ni .."},
		{"prefijo con *", []dto.RouteInput{with(func(r *dto.RouteInput) { r.PathPrefix = "/a*" })},
			"routes[0].path_prefix", "no puede tener ?, #, *, {, } ni espacios"},
		{"prefijo repetido", []dto.RouteInput{ok, with(func(*dto.RouteInput) {}), ok},
			"routes[2].path_prefix", "está repetido"},
		{"app de otro stage", []dto.RouteInput{with(func(r *dto.RouteInput) { r.App, r.TargetService = "web", "web" })},
			"routes[0].app", `no hay una app "web" en auditfy/staging`},
		{"app que no existe", []dto.RouteInput{ok, with(func(r *dto.RouteInput) { r.App = "nada" })},
			"routes[1].app", `no hay una app "nada" en auditfy/staging`},
		{"servicio de una app de formulario", []dto.RouteInput{with(func(r *dto.RouteInput) { r.App, r.TargetService = "worker", "otro" })},
			"routes[0].target_service", `en una app de formulario tiene que ser "worker", el nombre de la app`},
		{"servicio inválido", []dto.RouteInput{with(func(r *dto.RouteInput) { r.TargetService = "Mal_" })},
			"routes[0].target_service", ""},
		{"puerto 0", []dto.RouteInput{with(func(r *dto.RouteInput) { r.TargetPort = 0 })},
			"routes[0].target_port", ""},
		{"puerto 65536", []dto.RouteInput{with(func(r *dto.RouteInput) { r.TargetPort = 65536 })},
			"routes[0].target_port", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewReplaceDomainRoutes(f.deps).Execute(context.Background(), dto.ReplaceRoutesInput{DomainRef: apiDomainRef, Routes: c.routes})
			ve, isVE := errors.AsType[*validate.Error](err)
			if !isVE || ve.Field != c.field || ve.Message == "" || (c.msg != "" && ve.Message != c.msg) {
				t.Fatalf("%v, esperaba %s: %s", err, c.field, c.msg)
			}
			if got := f.storedRoutes(t, dom.ID); !reflect.DeepEqual(got, before) {
				t.Fatalf("cambiaron las reglas: %+v", got)
			}
			if n := len(f.caddy.Loads()); n != loads {
				t.Fatalf("mandó la configuración a Caddy")
			}
			if got := f.audits(t); !reflect.DeepEqual(got, audits) {
				t.Fatalf("auditó: %v", got)
			}
		})
	}
}

// vanishingCatalog es el catálogo de verdad, pero la app slug se borra justo
// después de leerla, con el ctx de quien la pide (dentro de su
// transacción): una app de destino que se borra entre que se resuelve y el
// INSERT de las reglas, sin depender de tiempos.
type vanishingCatalog struct {
	service.Catalog
	f    *ucFixture
	slug string
}

func (c vanishingCatalog) App(ctx context.Context, project, stage, app string) (service.App, error) {
	a, err := c.Catalog.App(ctx, project, stage, app)
	if err != nil || app != c.slug {
		return a, err
	}
	if _, err := c.f.db.Conn(ctx).ExecContext(ctx, `DELETE FROM apps WHERE id = ?`, a.ID); err != nil {
		return service.App{}, err
	}
	return a, nil
}

// Una app de destino que se borra entre medio es 422 en routes, no un 500,
// y no cambia nada: ni las reglas, ni Caddy, ni la auditoría.
func TestReplaceDomainRoutesTargetAppGone(t *testing.T) {
	f, dom := newRoutesUCFixture(t)
	f.replaceRoutes(t, []dto.RouteInput{{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080}})
	before := f.storedRoutes(t, dom.ID)
	loads, audits := len(f.caddy.Loads()), f.audits(t)

	deps := f.deps
	deps.Catalog = vanishingCatalog{Catalog: f.deps.Catalog, f: f, slug: "worker"}
	_, err := NewReplaceDomainRoutes(deps).Execute(context.Background(), dto.ReplaceRoutesInput{DomainRef: apiDomainRef, Routes: []dto.RouteInput{
		{PathPrefix: "/webhooks", App: "worker", TargetService: "worker", TargetPort: 8080},
	}})
	ve, isVE := errors.AsType[*validate.Error](err)
	if !isVE || ve.Field != "routes" || ve.Message != "una app de destino ya no existe" {
		t.Fatalf("%v, esperaba routes: una app de destino ya no existe", err)
	}
	if got := f.storedRoutes(t, dom.ID); !reflect.DeepEqual(got, before) {
		t.Fatalf("cambiaron las reglas: %+v", got)
	}
	if n := len(f.caddy.Loads()); n != loads {
		t.Fatalf("mandó la configuración a Caddy")
	}
	if got := f.audits(t); !reflect.DeepEqual(got, audits) {
		t.Fatalf("auditó: %v", got)
	}
}

// Un dominio que no existe, o que es de otra app, es 404 en GET y en PUT,
// como en los demás endpoints de dominios; también una app que no existe.
func TestDomainRoutesNotFound(t *testing.T) {
	f, _ := newRoutesUCFixture(t)
	ctx := context.Background()
	routes := []dto.RouteInput{{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080}}
	for _, ref := range []dto.DomainRef{
		{AppRef: infraRef, Hostname: dnsHost},
		{AppRef: apiRef, Hostname: "nada.tudominio.cl"},
		{AppRef: dto.AppRef{Project: "auditfy", Stage: "staging", App: "nada"}, Hostname: dnsHost},
	} {
		if _, err := NewListDomainRoutes(f.deps).Execute(ctx, ref); !errors.Is(err, sharedrepo.ErrNotFound) {
			t.Errorf("GET %+v: %v", ref, err)
		}
		_, err := NewReplaceDomainRoutes(f.deps).Execute(ctx, dto.ReplaceRoutesInput{DomainRef: ref, Routes: routes})
		if !errors.Is(err, sharedrepo.ErrNotFound) {
			t.Errorf("PUT %+v: %v", ref, err)
		}
	}
	if got := f.audits(t); len(got) != 0 {
		t.Fatalf("auditoría: %v", got)
	}
}

// Borrar el dominio borra sus reglas.
func TestDeleteDomainDeletesRoutes(t *testing.T) {
	f, _ := newRoutesUCFixture(t)
	f.replaceRoutes(t, []dto.RouteInput{{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080}})
	if err := NewDeleteDomain(f.deps).Execute(context.Background(), apiDomainRef); err != nil {
		t.Fatal(err)
	}
	all, err := f.repo.AllRoutes(context.Background())
	if err != nil || len(all) != 0 {
		t.Fatalf("quedaron reglas: %v %v", all, err)
	}
}

// aumiFixture es ucFixture con el caso de Aumi en auditfy/staging: backend
// (compose) tiene api.aumi.cl, con /connections y /webhooks hacia
// extractor:8080 y /internal hacia su propio servicio worker:9000;
// extractor (de formulario) tiene extractor.aumi.cl, con /self hacia sí
// misma. Las reglas se guardan con el repositorio, sin pasar por PUT.
func newAumiFixture(t *testing.T) *ucFixture {
	t.Helper()
	f := newUCFixture(t)
	backend := ingresstest.App(t, f.db, "auditfy", "staging", "backend", "compose")
	extractor := ingresstest.App(t, f.db, "auditfy", "staging", "extractor", "service")
	f.putRoutes(t, backend, "api.aumi.cl", []entity.Route{
		{AppID: extractor, PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080},
		{AppID: extractor, PathPrefix: "/webhooks", TargetService: "extractor", TargetPort: 8080},
		{AppID: backend, PathPrefix: "/internal", TargetService: "worker", TargetPort: 9000},
	})
	f.putRoutes(t, extractor, "extractor.aumi.cl", []entity.Route{
		{AppID: extractor, PathPrefix: "/self", TargetService: "extractor", TargetPort: 8080},
	})
	return f
}

// putRoutes guarda el dominio host de la app appID (destino web:3000) con
// las reglas rs.
func (f *ucFixture) putRoutes(t *testing.T, appID int64, host string, rs []entity.Route) {
	t.Helper()
	ctx := context.Background()
	d, err := entity.NewDomain(appID, host, "web", 3000, false, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Create(ctx, &d); err != nil {
		t.Fatal(err)
	}
	for i := range rs {
		rs[i].DomainID = d.ID
	}
	if err := f.repo.ReplaceRoutes(ctx, d.ID, rs); err != nil {
		t.Fatal(err)
	}
}

func aumiRef(app string) dto.AppRef {
	return dto.AppRef{Project: "auditfy", Stage: "staging", App: app}
}

// GET {app}/incoming-routes lista las reglas de los dominios de otras apps
// que apuntan a la app, con el slug de la app dueña del dominio: extractor
// ve las dos de api.aumi.cl de backend (no la /self de su propio dominio,
// que ya está en su tarjeta); backend no ve la /internal de su dominio; una
// app sin reglas entrantes es [] (nunca nil). No cambia nada.
func TestListIncomingRoutes(t *testing.T) {
	f := newAumiFixture(t)
	ctx := context.Background()
	before, err := f.repo.AllRoutes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	loads := len(f.caddy.Loads())
	uc := NewListIncomingRoutes(f.deps)

	got, err := uc.Execute(ctx, aumiRef("extractor"))
	want := dto.IncomingRoutesOutput{Routes: []dto.IncomingRouteOutput{
		{Hostname: "api.aumi.cl", App: "backend", PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080},
		{Hostname: "api.aumi.cl", App: "backend", PathPrefix: "/webhooks", TargetService: "extractor", TargetPort: 8080},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("extractor:\n%+v %v\nesperaba\n%+v", got, err, want)
	}
	for _, app := range []string{"backend", "api", "infra"} {
		got, err := uc.Execute(ctx, aumiRef(app))
		if err != nil || got.Routes == nil || len(got.Routes) != 0 {
			t.Fatalf("%s: %#v %v, esperaba []", app, got, err)
		}
	}

	after, err := f.repo.AllRoutes(ctx)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("cambiaron las reglas: %+v %v", after, err)
	}
	if n := len(f.caddy.Loads()); n != loads {
		t.Fatalf("mandó la configuración a Caddy")
	}
	if got := f.audits(t); len(got) != 0 {
		t.Fatalf("auditó: %v", got)
	}
}

// Las reglas entrantes salen por hostname y, en cada uno, por path_prefix,
// aunque vengan de dominios de apps distintas.
func TestListIncomingRoutesOrder(t *testing.T) {
	f := newAumiFixture(t)
	web := ingresstest.App(t, f.db, "auditfy", "staging", "web", "service")
	extractor, err := f.deps.Catalog.App(context.Background(), "auditfy", "staging", "extractor")
	if err != nil {
		t.Fatal(err)
	}
	f.putRoutes(t, web, "admin.aumi.cl", []entity.Route{
		{AppID: extractor.ID, PathPrefix: "/z", TargetService: "extractor", TargetPort: 8081},
		{AppID: extractor.ID, PathPrefix: "/a", TargetService: "extractor", TargetPort: 8082},
	})

	got, err := NewListIncomingRoutes(f.deps).Execute(context.Background(), aumiRef("extractor"))
	want := dto.IncomingRoutesOutput{Routes: []dto.IncomingRouteOutput{
		{Hostname: "admin.aumi.cl", App: "web", PathPrefix: "/a", TargetService: "extractor", TargetPort: 8082},
		{Hostname: "admin.aumi.cl", App: "web", PathPrefix: "/z", TargetService: "extractor", TargetPort: 8081},
		{Hostname: "api.aumi.cl", App: "backend", PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080},
		{Hostname: "api.aumi.cl", App: "backend", PathPrefix: "/webhooks", TargetService: "extractor", TargetPort: 8080},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("\n%+v %v\nesperaba\n%+v", got, err, want)
	}
}

// Una app que no existe es 404, como en los demás endpoints de dominios.
func TestListIncomingRoutesNotFound(t *testing.T) {
	f := newAumiFixture(t)
	_, err := NewListIncomingRoutes(f.deps).Execute(context.Background(), aumiRef("nada"))
	if !errors.Is(err, sharedrepo.ErrNotFound) {
		t.Fatalf("%v, esperaba ErrNotFound", err)
	}
}
