package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	outservice "github.com/CPU-commits/muelle/src/internal/deploy/infra/out/service"
	shared "github.com/CPU-commits/muelle/src/shared/domain/entity"
	"github.com/CPU-commits/muelle/src/shared/domain/naming"
	"github.com/CPU-commits/muelle/src/shared/infra/out/docker"
	"github.com/CPU-commits/muelle/src/shared/infra/out/docker/dockertest"
)

const day = 24 * time.Hour

type purgeFixture struct {
	*fixture
	docker *dockertest.Fake
	u      *PurgeAppLogs
}

func newPurgeFixture(t *testing.T) *purgeFixture {
	t.Helper()
	f := newFixture(t)
	d := dockertest.New()
	return &purgeFixture{fixture: f, docker: d, u: NewPurgeAppLogs(f.apps, outservice.NewDocker(d), f.clock)}
}

// policy guarda la retención de logs de una app de auditfy/staging (catalog
// la escribe con PATCH; acá, por SQL).
func (f *purgeFixture) policy(t *testing.T, app string, deploys, days int) {
	t.Helper()
	exec(t, f.db, `UPDATE apps SET log_keep_deploys = ?, log_keep_days = ? WHERE slug = ?`, deploys, days, app)
}

// ptask es una tarea con su contenedor, como la da Docker: version es el
// hash de su spec (SpecHash; vacío: Docker no lo dio); stopped es hace
// cuánto cambió de estado (UpdatedAt).
type ptask struct {
	id, desired, node string
	// state es el estado de la tarea; si falta, running con desired running
	// y shutdown con cualquier otro.
	state       string
	version     string
	stopped     time.Duration
	noContainer bool // la tarea dice tener contenedor, pero ya no está
	// running deja el contenedor corriendo aunque la tarea diga que terminó.
	running bool
}

// putService deja el servicio svc de la app con esas tareas y sus
// contenedores, de la más nueva (la primera) a la más vieja.
func (f *purgeFixture) putService(app, svc string, tasks ...ptask) {
	var list []docker.Task
	for i, p := range tasks {
		node := p.node
		if node == "" {
			node = "node-1"
		}
		state := p.state
		if state == "" {
			state = "shutdown"
			if p.desired == "running" {
				state = "running"
			}
		}
		running := state == "running" || p.running
		ctr := "ctr-" + p.id
		list = append(list, docker.Task{
			ID: p.id, NodeID: node, Slot: 1, State: state, DesiredState: p.desired, ContainerID: ctr, SpecHash: p.version,
			CreatedAt: t0.Add(-time.Duration(i) * time.Minute), UpdatedAt: t0.Add(-p.stopped),
		})
		if !p.noContainer {
			f.docker.PutContainer(docker.Container{ID: ctr, Name: naming.Service("auditfy", "staging", app, svc) + ".1." + p.id,
				Running: running, Status: map[bool]string{true: "running", false: "exited"}[running]})
		}
	}
	f.docker.PutStackService(naming.Stack("auditfy", "staging", app), docker.Service{
		Name: naming.Service("auditfy", "staging", app, svc), Labels: naming.Labels("auditfy", "staging", app, 1),
	}, list...)
}

// removed son los ids de las tareas cuyo contenedor se pidió borrar, en orden.
func (f *purgeFixture) removed() []string {
	var out []string
	for _, c := range f.docker.Calls() {
		if id, ok := strings.CutPrefix(c, "RemoveContainer ctr-"); ok {
			out = append(out, id)
		}
	}
	return out
}

// gone dice qué tareas ya no tienen contenedor.
func (f *purgeFixture) gone(ids ...string) []string {
	var out []string
	for _, id := range ids {
		if _, err := f.docker.InspectContainer(context.Background(), "ctr-"+id); errors.Is(err, docker.ErrNotFound) {
			out = append(out, id)
		}
	}
	return out
}

func (f *purgeFixture) run(t *testing.T) int {
	t.Helper()
	n, err := f.u.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// N=2: con las versiones 5 (corriendo), 4, 3 y 2 (detenidas), quedan los
// contenedores de 5 y 4; se borran los de 3 y 2.
func TestPurgeAppLogsKeepDeploys(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 2, 0)
	f.putService("api", "api",
		ptask{id: "d5", desired: "running", version: "v5"},
		ptask{id: "d4", desired: "shutdown", version: "v4", stopped: time.Hour},
		ptask{id: "d3", desired: "shutdown", version: "v3", stopped: 2 * time.Hour},
		ptask{id: "d2", desired: "shutdown", version: "v2", stopped: 3 * time.Hour})

	if n := f.run(t); n != 2 {
		t.Fatalf("borró %d contenedores, esperaba 2", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"d3", "d2"}) {
		t.Fatalf("borró %v", got)
	}
	if got := f.gone("d5", "d4", "d3", "d2"); !slices.Equal(got, []string{"d3", "d2"}) {
		t.Fatalf("sin contenedor: %v", got)
	}
}

// X=7: se borra el contenedor de una tarea detenida hace 8 días y queda el de
// una detenida hace 6. Una tarea que Swarm quiere corriendo nunca se toca,
// aunque sea vieja; tampoco una que prepara para correr (ready).
func TestPurgeAppLogsKeepDays(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 0, 7)
	f.putService("api", "api",
		ptask{id: "run", desired: "running", version: "v9", stopped: 30 * day},
		ptask{id: "ready", desired: "ready", version: "v9", stopped: 30 * day},
		ptask{id: "six", desired: "shutdown", version: "v8", stopped: 6 * day},
		ptask{id: "eight", desired: "shutdown", version: "v7", stopped: 8 * day},
		ptask{id: "nolabel", desired: "shutdown", stopped: 9 * day})

	if n := f.run(t); n != 2 {
		t.Fatalf("borró %d contenedores, esperaba 2", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"eight", "nolabel"}) {
		t.Fatalf("borró %v", got)
	}
	if got := f.gone("run", "ready", "six"); len(got) != 0 {
		t.Fatalf("no debió borrar %v", got)
	}
}

// N=3 y X=7: se borra lo que no cumpla cualquiera de las dos. Una tarea sin
// versión solo la borra la regla de días.
func TestPurgeAppLogsMixedRules(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 3, 7)
	f.putService("api", "api",
		ptask{id: "d6", desired: "running", version: "v6"},
		ptask{id: "d5", desired: "shutdown", version: "v5", stopped: 10 * day}, // entre los 3, pero viejo
		ptask{id: "d4", desired: "shutdown", version: "v4", stopped: day},      // entre los 3 y reciente
		ptask{id: "d3", desired: "shutdown", version: "v3", stopped: day},      // fuera de los 3
		ptask{id: "new0", desired: "shutdown", stopped: day},                   // sin versión, reciente
		ptask{id: "old0", desired: "shutdown", stopped: 10 * day})              // sin versión, viejo

	if n := f.run(t); n != 3 {
		t.Fatalf("borró %d contenedores, esperaba 3", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"d5", "d3", "old0"}) {
		t.Fatalf("borró %v", got)
	}
	if got := f.gone("d6", "d4", "new0"); len(got) != 0 {
		t.Fatalf("no debió borrar %v", got)
	}
}

// Las N versiones se cuentan por servicio, entre todas sus tareas: la
// actual (la de la tarea corriendo) es una de ellas.
func TestPurgeAppLogsPerService(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "infra", 1, 0)
	f.putService("infra", "web",
		ptask{id: "w7", desired: "running", version: "v7"},
		ptask{id: "w6", desired: "shutdown", version: "v6", stopped: time.Hour})
	f.putService("infra", "worker",
		ptask{id: "k3", desired: "shutdown", version: "v3", stopped: time.Hour},
		ptask{id: "k2", desired: "shutdown", version: "v2", stopped: 2 * time.Hour})

	if n := f.run(t); n != 2 {
		t.Fatalf("borró %d contenedores, esperaba 2", n)
	}
	if got := f.gone("w7", "w6", "k3", "k2"); !slices.Equal(got, []string{"w6", "k2"}) {
		t.Fatalf("sin contenedor: %v", got)
	}
}

// Las apps sin reglas (las dos en 0) no se miran: sin ninguna, el job no
// llama a Docker.
func TestPurgeAppLogsNoPolicy(t *testing.T) {
	f := newPurgeFixture(t)
	f.putService("api", "api",
		ptask{id: "d5", desired: "running", version: "v5"},
		ptask{id: "d1", desired: "shutdown", version: "v1", stopped: 300 * day})
	if n := f.run(t); n != 0 {
		t.Fatalf("borró %d", n)
	}
	if calls := f.docker.Calls(); len(calls) != 0 {
		t.Fatalf("sin reglas no debe llamar a Docker: %v", calls)
	}

	// Con una regla en otra app, la de api tampoco se toca.
	f.policy(t, "web", 1, 0)
	if n := f.run(t); n != 0 || len(f.removed()) != 0 {
		t.Fatalf("borró %d: %v", n, f.removed())
	}
	for _, c := range f.docker.Calls() {
		if strings.Contains(c, "auditfy_staging_api") || strings.Contains(c, "ctr-") {
			t.Fatalf("tocó la app sin reglas: %v", f.docker.Calls())
		}
	}
}

// Solo el nodo local: el contenedor de una tarea de otro nodo no se puede
// borrar desde acá y no se intenta.
func TestPurgeAppLogsOtherNode(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 1)
	f.putService("api", "api",
		ptask{id: "d5", desired: "running", version: "v5"},
		ptask{id: "far", desired: "shutdown", version: "v4", stopped: 10 * day, node: "node-2"},
		ptask{id: "near", desired: "shutdown", version: "v3", stopped: 10 * day})
	if n := f.run(t); n != 1 {
		t.Fatalf("borró %d, esperaba 1", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"near"}) {
		t.Fatalf("borró %v", got)
	}
}

// Un contenedor que ya no está (lo borró una corrida anterior: Swarm guarda
// la tarea) no es un error y no cuenta.
func TestPurgeAppLogsAlreadyRemoved(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.putService("api", "api",
		ptask{id: "d5", desired: "running", version: "v5"},
		ptask{id: "d4", desired: "shutdown", version: "v4", stopped: day, noContainer: true},
		ptask{id: "d3", desired: "shutdown", version: "v3", stopped: day})
	if n := f.run(t); n != 1 {
		t.Fatalf("borró %d, esperaba 1", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"d4", "d3"}) {
		t.Fatalf("intentó %v", got)
	}
	// La corrida siguiente no encuentra nada que borrar y tampoco falla.
	if n := f.run(t); n != 0 {
		t.Fatalf("segunda corrida: %d", n)
	}
}

// Un error en una app no frena a las demás: se devuelve al final, con lo que
// se borró en las otras.
func TestPurgeAppLogsErrorContinues(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.policy(t, "web", 1, 0)
	f.putService("api", "api",
		ptask{id: "a2", desired: "running", version: "v2"},
		ptask{id: "a1", desired: "shutdown", version: "v1", stopped: day})
	f.putService("web", "web",
		ptask{id: "w2", desired: "running", version: "v2"},
		ptask{id: "w1", desired: "shutdown", version: "v1", stopped: day})
	boom := errors.New("boom")
	f.docker.FailNext("RemoveContainer", boom) // el de api, la primera app

	n, err := f.u.Execute(context.Background())
	if !errors.Is(err, boom) || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !strings.Contains(err.Error(), "auditfy/staging/api") {
		t.Fatalf("el error debe nombrar la app: %v", err)
	}
	if got := f.gone("a1", "w1"); !slices.Equal(got, []string{"w1"}) {
		t.Fatalf("sin contenedor: %v", got)
	}
}

// Si no se pueden leer las tareas de un servicio, esa app se corta con el
// error (con su nombre) y las demás siguen; un servicio que se borró entre
// las dos lecturas (no está) se saltea sin error.
func TestPurgeAppLogsTasksError(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.policy(t, "web", 1, 0)
	f.putService("api", "api",
		ptask{id: "a2", desired: "running", version: "v2"},
		ptask{id: "a1", desired: "shutdown", version: "v1", stopped: day})
	f.putService("web", "web",
		ptask{id: "w2", desired: "running", version: "v2"},
		ptask{id: "w1", desired: "shutdown", version: "v1", stopped: day})
	boom := errors.New("boom")
	f.docker.FailNext("ListTasks", boom) // el de api, la primera app

	n, err := f.u.Execute(context.Background())
	if !errors.Is(err, boom) || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !strings.Contains(err.Error(), "auditfy/staging/api") {
		t.Fatalf("el error debe nombrar la app: %v", err)
	}
	if got := f.gone("a1", "w1"); !slices.Equal(got, []string{"w1"}) {
		t.Fatalf("sin contenedor: %v", got)
	}

	g := newPurgeFixture(t)
	g.policy(t, "api", 1, 0)
	g.putService("api", "api",
		ptask{id: "a2", desired: "running", version: "v2"},
		ptask{id: "a1", desired: "shutdown", version: "v1", stopped: day})
	g.docker.FailNext("ListTasks", docker.ErrNotFound)
	if n, err := g.u.Execute(context.Background()); err != nil || n != 0 {
		t.Fatalf("servicio que ya no está: n=%d err=%v", n, err)
	}
	if got := g.gone("a1"); len(got) != 0 {
		t.Fatalf("no debió borrar nada: %v", got)
	}
}

// Con Docker caído (o sin Swarm), el job devuelve el error sin seguir.
func TestPurgeAppLogsDockerDown(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.policy(t, "web", 1, 0)
	f.docker.SetUnavailable(true)
	n, err := f.u.Execute(context.Background())
	if !errors.Is(err, shared.ErrDockerUnavailable) || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if calls := f.docker.Calls(); len(calls) != 1 {
		t.Fatalf("debió parar en la primera llamada: %v", calls)
	}
}

// Una tarea que Swarm todavía está deteniendo (desired shutdown, pero su
// estado aún no es terminal) no se toca: su contenedor sigue corriendo. Solo
// el de la tarea que ya terminó se borra, sin error.
func TestPurgeAppLogsSkipsStoppingTask(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.putService("api", "api",
		ptask{id: "a6", desired: "running", version: "v6"},
		ptask{id: "a5", desired: "shutdown", state: "running", version: "v5"},
		ptask{id: "a4", desired: "shutdown", version: "v4", stopped: time.Hour})

	n, err := f.u.Execute(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := f.removed(); !slices.Equal(got, []string{"a4"}) {
		t.Fatalf("intentó %v", got)
	}
	if got := f.gone("a6", "a5", "a4"); !slices.Equal(got, []string{"a4"}) {
		t.Fatalf("sin contenedor: %v", got)
	}
}

// Solo los estados terminales: una tarea dada de baja que está aceptada,
// preparándose, arrancando o corriendo no se toca; una completa, fallida,
// detenida, rechazada, huérfana o en remove, sí.
func TestPurgeAppLogsOnlyTerminalStates(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 0, 1)
	var tasks []ptask
	for _, st := range []string{"new", "pending", "assigned", "accepted", "preparing", "ready", "starting", "running"} {
		tasks = append(tasks, ptask{id: "live-" + st, desired: "shutdown", state: st, version: "v3", stopped: 10 * day})
	}
	for _, st := range []string{"complete", "failed", "shutdown", "rejected", "orphaned", "remove"} {
		tasks = append(tasks, ptask{id: "dead-" + st, desired: "shutdown", state: st, version: "v3", stopped: 10 * day})
	}
	f.putService("api", "api", tasks...)

	n, err := f.u.Execute(context.Background())
	if err != nil || n != 6 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	want := []string{"dead-complete", "dead-failed", "dead-shutdown", "dead-rejected", "dead-orphaned", "dead-remove"}
	if got := f.removed(); !slices.Equal(got, want) {
		t.Fatalf("intentó %v", got)
	}
}

// Respaldo: si el contenedor de una tarea terminada sigue corriendo (Docker
// no lo borra sin force), esa tarea se salta y las demás de la app siguen; el
// error se devuelve al final, con el nombre de la app.
func TestPurgeAppLogsRemoveErrorSkipsTask(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.putService("api", "api",
		ptask{id: "a6", desired: "running", version: "v6"},
		ptask{id: "a5", desired: "shutdown", version: "v5", stopped: time.Hour, running: true},
		ptask{id: "a4", desired: "shutdown", version: "v4", stopped: 2 * time.Hour})

	n, err := f.u.Execute(context.Background())
	if n != 1 || !errors.Is(err, docker.ErrConflict) || !strings.Contains(err.Error(), "auditfy/staging/api") {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := f.removed(); !slices.Equal(got, []string{"a5", "a4"}) {
		t.Fatalf("intentó %v", got)
	}
	if got := f.gone("a6", "a5", "a4"); !slices.Equal(got, []string{"a4"}) {
		t.Fatalf("sin contenedor: %v", got)
	}
}

// Una tarea vieja que Swarm todavía quiere corriendo (una actualización que
// falló en otra réplica y quedó en pausa) conserva su versión (la 5) entera
// aunque haya una más nueva (la 6) que ocupa el lugar de las N. Los
// contenedores de la 6 siguen las reglas de siempre.
func TestPurgeAppLogsKeepsRunningVersion(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 7)
	f.putService("api", "api",
		ptask{id: "d6", desired: "shutdown", state: "failed", version: "v6", stopped: 8 * day}, // por los días
		ptask{id: "d6b", desired: "shutdown", state: "failed", version: "v6", stopped: day},    // el más nuevo: queda
		ptask{id: "d5", desired: "running", version: "v5"},
		ptask{id: "d5old", desired: "shutdown", version: "v5", stopped: day},
		ptask{id: "d4", desired: "shutdown", version: "v4", stopped: day})

	n, err := f.u.Execute(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := f.removed(); !slices.Equal(got, []string{"d6", "d4"}) {
		t.Fatalf("borró %v", got)
	}
	if got := f.gone("d6b", "d5", "d5old"); len(got) != 0 {
		t.Fatalf("no debió borrar %v", got)
	}
}

// El límite de días: una tarea detenida hace justo X días queda; una
// detenida hace X días y 1 s se borra.
func TestPurgeAppLogsDaysBoundary(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 0, 7)
	f.putService("api", "api",
		ptask{id: "run", desired: "running", version: "v9"},
		ptask{id: "exact", desired: "shutdown", version: "v8", stopped: 7 * day},
		ptask{id: "over", desired: "shutdown", version: "v7", stopped: 7*day + time.Second})

	if n := f.run(t); n != 1 {
		t.Fatalf("borró %d, esperaba 1", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"over"}) {
		t.Fatalf("borró %v", got)
	}
}

// Solo las tareas con desired state shutdown o remove: running, accepted y
// ready nunca, aunque hayan terminado y sean viejas.
func TestPurgeAppLogsOnlyShutdownOrRemove(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 0, 1)
	f.putService("api", "api",
		ptask{id: "running", desired: "running", state: "complete", version: "v4", stopped: 10 * day},
		ptask{id: "accepted", desired: "accepted", version: "v4", stopped: 10 * day},
		ptask{id: "ready", desired: "ready", version: "v4", stopped: 10 * day},
		ptask{id: "remove", desired: "remove", version: "v3", stopped: 10 * day},
		ptask{id: "shutdown", desired: "shutdown", version: "v3", stopped: 10 * day})

	if n := f.run(t); n != 2 {
		t.Fatalf("borró %d, esperaba 2", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"remove", "shutdown"}) {
		t.Fatalf("borró %v", got)
	}
}

// Los reinicios de una versión (tareas nuevas con el mismo spec después de un
// crash) son un solo deploy: con N=1 quedan todos los de la versión que
// corre y se borra la anterior. Un deploy que no cambió nada no crea tareas,
// así que no cuenta: la corrida siguiente no borra nada.
func TestPurgeAppLogsRestartsAreOneVersion(t *testing.T) {
	f := newPurgeFixture(t)
	f.policy(t, "api", 1, 0)
	f.putService("api", "api",
		ptask{id: "a3", desired: "running", version: "va"},
		ptask{id: "a2", desired: "shutdown", state: "failed", version: "va", stopped: time.Minute},
		ptask{id: "a1", desired: "shutdown", state: "failed", version: "va", stopped: 2 * time.Minute},
		ptask{id: "b1", desired: "shutdown", version: "vb", stopped: time.Hour})

	if n := f.run(t); n != 1 {
		t.Fatalf("borró %d, esperaba 1", n)
	}
	if got := f.removed(); !slices.Equal(got, []string{"b1"}) {
		t.Fatalf("borró %v", got)
	}
	// El deploy sin cambios: el servicio lleva otro muelle.deploy, las tareas
	// son las mismas.
	svc := naming.Service("auditfy", "staging", "api", "api")
	tasks, err := f.docker.ListTasks(context.Background(), docker.TaskFilter{Service: svc})
	if err != nil {
		t.Fatal(err)
	}
	f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
		Name: svc, Labels: naming.Labels("auditfy", "staging", "api", 2),
	}, tasks...)
	if n := f.run(t); n != 0 {
		t.Fatalf("después del deploy sin cambios borró %d", n)
	}
	if got := f.gone("a3", "a2", "a1"); len(got) != 0 {
		t.Fatalf("no debió borrar %v", got)
	}
}

// Rollback: Swarm vuelve a la versión anterior con tareas nuevas, así que la
// versión que corre (la a) es la más nueva aunque se haya creado antes que la
// b, que falló. Con N=1 quedan todas las tareas de la a (también la de antes
// del deploy que falló) y se borran las de la b. Con N=2 queda todo.
func TestPurgeAppLogsRollback(t *testing.T) {
	for _, c := range []struct {
		n    int
		want []string
	}{{1, []string{"b2", "b1"}}, {2, nil}} {
		f := newPurgeFixture(t)
		f.policy(t, "api", c.n, 0)
		f.putService("api", "api",
			ptask{id: "back", desired: "running", version: "va"},
			ptask{id: "b2", desired: "shutdown", state: "failed", version: "vb", stopped: time.Minute},
			ptask{id: "b1", desired: "shutdown", state: "failed", version: "vb", stopped: 2 * time.Minute},
			ptask{id: "a1", desired: "shutdown", version: "va", stopped: time.Hour})

		if n := f.run(t); n != len(c.want) {
			t.Fatalf("N=%d: borró %d, esperaba %d", c.n, n, len(c.want))
		}
		if got := f.removed(); !slices.Equal(got, c.want) {
			t.Fatalf("N=%d: borró %v, esperaba %v", c.n, got, c.want)
		}
	}
}
