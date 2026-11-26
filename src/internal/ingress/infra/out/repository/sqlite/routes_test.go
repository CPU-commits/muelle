package sqlite

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/CPU-commits/muelle/src/internal/ingress/domain/entity"
	"github.com/CPU-commits/muelle/src/internal/ingress/ingresstest"
	sharedrepo "github.com/CPU-commits/muelle/src/shared/domain/repository"
	sqlitedb "github.com/CPU-commits/muelle/src/shared/infra/out/sqlite"
	"github.com/CPU-commits/muelle/src/shared/infra/out/sqlite/sqlitetest"
)

// routesFixture es la base con dos apps de aumi/production (backend y
// extractor) y el dominio api.aumi.cl de backend.
type routesFixture struct {
	db                 *sqlitedb.DB
	repo               *Domains
	backend, extractor int64
	api                entity.Domain
	ctx                context.Context
}

func newRoutesFixture(t *testing.T) *routesFixture {
	t.Helper()
	db := sqlitetest.New(t)
	f := &routesFixture{db: db, repo: NewDomains(db), ctx: context.Background()}
	f.backend = ingresstest.App(t, db, "aumi", "production", "backend", "service")
	f.extractor = ingresstest.App(t, db, "aumi", "production", "extractor", "service")
	f.api = newDomain(t, f.backend, "api.aumi.cl")
	if err := f.repo.Create(f.ctx, &f.api); err != nil {
		t.Fatal(err)
	}
	return f
}

// prefixes son los prefijos de rs, en orden.
func prefixes(rs []entity.Route) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.PathPrefix)
	}
	return out
}

func (f *routesFixture) countRoutes(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.Conn(f.ctx).QueryRowContext(f.ctx, `SELECT COUNT(*) FROM domain_routes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDomainRoutesReplaceAndList(t *testing.T) {
	f := newRoutesFixture(t)
	if rs, err := f.repo.Routes(f.ctx, f.api.ID); err != nil || rs == nil || len(rs) != 0 {
		t.Fatalf("Routes vacío: %#v %v", rs, err)
	}
	if all, err := f.repo.AllRoutes(f.ctx); err != nil || all == nil || len(all) != 0 {
		t.Fatalf("AllRoutes vacío: %#v %v", all, err)
	}

	in := []entity.Route{
		{AppID: f.extractor, PathPrefix: "/webhooks", TargetService: "extractor", TargetPort: 8080},
		{AppID: f.extractor, PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080},
		{AppID: f.backend, PathPrefix: "/api/v1/connections", TargetService: "backend", TargetPort: 3000},
	}
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, in); err != nil {
		t.Fatal(err)
	}
	got, err := f.repo.Routes(f.ctx, f.api.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Por path_prefix, con su id y el dominio del parámetro.
	if p := prefixes(got); !reflect.DeepEqual(p, []string{"/api/v1/connections", "/connections", "/webhooks"}) {
		t.Fatalf("orden: %v", p)
	}
	for _, r := range got {
		if r.ID == 0 || r.DomainID != f.api.ID {
			t.Fatalf("id o dominio: %+v", r)
		}
	}
	want := entity.Route{ID: got[0].ID, DomainID: f.api.ID, AppID: f.backend, PathPrefix: "/api/v1/connections", TargetService: "backend", TargetPort: 3000}
	if got[0] != want {
		t.Fatalf("ida y vuelta:\n%+v\nesperaba\n%+v", got[0], want)
	}

	// Reemplaza todo: lo que no viene se borra.
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, in[:1]); err != nil {
		t.Fatal(err)
	}
	if got, err := f.repo.Routes(f.ctx, f.api.ID); err != nil || !reflect.DeepEqual(prefixes(got), []string{"/webhooks"}) {
		t.Fatalf("después de reemplazar: %v %v", prefixes(got), err)
	}

	// AllRoutes las agrupa por dominio.
	web := newDomain(t, f.backend, "web.aumi.cl")
	if err := f.repo.Create(f.ctx, &web); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.ReplaceRoutes(f.ctx, web.ID, in[1:]); err != nil {
		t.Fatal(err)
	}
	all, err := f.repo.AllRoutes(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || !reflect.DeepEqual(prefixes(all[f.api.ID]), []string{"/webhooks"}) ||
		!reflect.DeepEqual(prefixes(all[web.ID]), []string{"/api/v1/connections", "/connections"}) {
		t.Fatalf("AllRoutes: %+v", all)
	}

	// [] las borra todas.
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, []entity.Route{}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.repo.Routes(f.ctx, f.api.ID); err != nil || len(got) != 0 {
		t.Fatalf("después de []: %v %v", got, err)
	}
	if all, err := f.repo.AllRoutes(f.ctx); err != nil || len(all) != 1 {
		t.Fatalf("AllRoutes sin las de api: %v %v", all, err)
	}
}

// Un prefijo repetido en el mismo dominio no entra, y el reemplazo que falla
// no borra lo que había (va en una transacción). En otro dominio, el mismo
// prefijo sí.
func TestDomainRoutesUnique(t *testing.T) {
	f := newRoutesFixture(t)
	r := entity.Route{AppID: f.extractor, PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080}
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, []entity.Route{r}); err != nil {
		t.Fatal(err)
	}
	err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, []entity.Route{{AppID: f.extractor, PathPrefix: "/webhooks", TargetService: "extractor", TargetPort: 8080}, r, r})
	if !sqlitedb.IsUnique(err) {
		t.Fatalf("prefijo repetido: %v", err)
	}
	if got, err := f.repo.Routes(f.ctx, f.api.ID); err != nil || !reflect.DeepEqual(prefixes(got), []string{"/connections"}) {
		t.Fatalf("el reemplazo que falló cambió las reglas: %v %v", prefixes(got), err)
	}
	web := newDomain(t, f.backend, "web.aumi.cl")
	if err := f.repo.Create(f.ctx, &web); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.ReplaceRoutes(f.ctx, web.ID, []entity.Route{r}); err != nil {
		t.Fatalf("el mismo prefijo en otro dominio: %v", err)
	}
	// El puerto va de 1 a 65535 también en la base.
	for _, port := range []int{0, 65536} {
		bad := r
		bad.TargetPort = port
		if err := f.repo.ReplaceRoutes(f.ctx, web.ID, []entity.Route{bad}); err == nil {
			t.Fatalf("puerto %d: la base lo aceptó", port)
		}
	}
}

// Dentro de la transacción de quien llama: un error después la deshace.
func TestDomainRoutesInCallerTx(t *testing.T) {
	f := newRoutesFixture(t)
	r := entity.Route{AppID: f.extractor, PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080}
	boom := errors.New("boom")
	err := f.db.InTx(f.ctx, func(ctx context.Context) error {
		if err := f.repo.ReplaceRoutes(ctx, f.api.ID, []entity.Route{r}); err != nil {
			return err
		}
		if got, err := f.repo.Routes(ctx, f.api.ID); err != nil || len(got) != 1 {
			t.Errorf("dentro de la transacción: %v %v", got, err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if n := f.countRoutes(t); n != 0 {
		t.Fatalf("el rollback dejó %d reglas", n)
	}
}

// Borrar el dominio borra sus reglas (CASCADE); una app que es destino de una
// regla no se borra (RESTRICT, como con sus dominios).
func TestDomainRoutesForeignKeys(t *testing.T) {
	f := newRoutesFixture(t)
	r := entity.Route{AppID: f.extractor, PathPrefix: "/connections", TargetService: "extractor", TargetPort: 8080}
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, []entity.Route{r}); err != nil {
		t.Fatal(err)
	}
	_, err := f.db.Conn(f.ctx).ExecContext(f.ctx, `DELETE FROM apps WHERE id = ?`, f.extractor)
	if !sqlitedb.IsForeignKey(err) {
		t.Fatalf("borrar una app destino de una regla: %v", err)
	}
	// Una regla a una app que no existe (que se borró entre medio) no entra:
	// es repository.ErrNotFound, y lo que había queda (va en una
	// transacción).
	bad := r
	bad.AppID = 999
	bad.PathPrefix = "/webhooks"
	if err := f.repo.ReplaceRoutes(f.ctx, f.api.ID, []entity.Route{bad}); !errors.Is(err, sharedrepo.ErrNotFound) {
		t.Fatalf("regla a una app que no existe: %v", err)
	}
	if got, err := f.repo.Routes(f.ctx, f.api.ID); err != nil || !reflect.DeepEqual(prefixes(got), []string{"/connections"}) {
		t.Fatalf("el reemplazo que falló cambió las reglas: %v %v", prefixes(got), err)
	}

	if err := f.repo.Delete(f.ctx, f.api.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.countRoutes(t); n != 0 {
		t.Fatalf("quedaron %d reglas de un dominio borrado", n)
	}
	if _, err := f.db.Conn(f.ctx).ExecContext(f.ctx, `DELETE FROM apps WHERE id = ?`, f.extractor); err != nil {
		t.Fatalf("sin reglas, la app se borra: %v", err)
	}
}
