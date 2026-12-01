package usecases

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/CPU-commits/muelle/src/internal/deploy/domain/service"
	"github.com/CPU-commits/muelle/src/package/clock"
	shared "github.com/CPU-commits/muelle/src/shared/domain/entity"
)

// PurgeAppLogs aplica la retención de logs de las apps (contrato §2.9): Swarm
// guarda hasta 5 tareas viejas por slot, y sus contenedores detenidos guardan
// su log, que GET …/logs muestra sin deploy. Borrar el contenedor de una
// tarea vieja saca sus líneas del log del servicio. Lo corre el job
// "retención de logs" del cron, cada hora.
type PurgeAppLogs struct {
	apps    service.LogRetentions
	cluster service.Cluster
	clock   clock.Clock
}

func NewPurgeAppLogs(apps service.LogRetentions, c service.Cluster, clk clock.Clock) *PurgeAppLogs {
	return &PurgeAppLogs{apps: apps, cluster: c, clock: clk}
}

// Execute recorre las apps con alguna regla (las que tienen las dos en 0 no
// se miran, ni Docker) y devuelve cuántos contenedores borró. En cada
// servicio de la app, el contenedor de una tarea se borra si la tarea:
//   - es del nodo local: el contenedor de una tarea de otro nodo no se puede
//     borrar desde acá, así que su log queda hasta que Swarm la descarte;
//   - Swarm la dio de baja (desired state shutdown o remove): nunca una que
//     quiere corriendo ni una que prepara para correr (ready);
//   - ya terminó (terminalStates): una que Swarm todavía está deteniendo
//     tiene el contenedor corriendo;
//   - y no cumple alguna de las reglas: su deploy no está entre los
//     KeepDeploys más recientes del servicio (contados entre todas sus
//     tareas, así que el actual es uno; una tarea sin deploy nunca sale por
//     esta regla) ni es el de una tarea que Swarm quiere corriendo (que
//     siempre se conserva, aunque haya uno más nuevo que falló), o se
//     detuvo hace más de KeepDays días.
//
// Un contenedor que ya no está (lo borró una corrida anterior: Swarm guarda
// la tarea) no es un error y no cuenta. Si no se puede borrar el de una
// tarea (por ejemplo, porque sigue corriendo: sin force, Docker no lo
// borra), esa tarea se salta y siguen las demás. Los errores no frenan a las
// otras tareas ni a las otras apps: se devuelven todos al final, con el
// nombre de la app. Docker caído (o sin Swarm) corta la corrida y devuelve el
// error, que envuelve shared.ErrDockerUnavailable.
func (u *PurgeAppLogs) Execute(ctx context.Context) (int, error) {
	apps, err := u.apps.WithLogRetention(ctx)
	if err != nil || len(apps) == 0 {
		return 0, err
	}
	local, err := u.cluster.LocalNodeID(ctx)
	if err != nil {
		return 0, err
	}
	now := u.clock.Now()
	total := 0
	var errs []error
	for _, app := range apps {
		n, err := u.purgeApp(ctx, app, local, now)
		total += n
		if errors.Is(err, shared.ErrDockerUnavailable) || ctx.Err() != nil {
			return total, err
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s/%s/%s: %w", app.Project, app.Stage, app.Slug, err))
		}
	}
	return total, errors.Join(errs...)
}

func (u *PurgeAppLogs) purgeApp(ctx context.Context, app service.LogRetention, local string, now time.Time) (int, error) {
	services, err := u.cluster.AppServices(ctx, app.Project, app.Stage, app.Slug)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, svc := range services {
		tasks, err := u.cluster.Tasks(ctx, svc.ID)
		if errors.Is(err, service.ErrSwarmNotFound) {
			continue // el servicio se borró entre las dos lecturas
		}
		if err != nil {
			return n, err
		}
		for _, t := range expiredTasks(tasks, app, local, now) {
			err := u.cluster.RemoveContainer(ctx, t.ContainerID)
			switch {
			case err == nil:
				n++
			case errors.Is(err, service.ErrSwarmNotFound):
			case errors.Is(err, shared.ErrDockerUnavailable) || ctx.Err() != nil:
				return n, err
			default: // se salta esta tarea
				errs = append(errs, err)
			}
		}
	}
	return n, errors.Join(errs...)
}

// terminalStates son los estados de una tarea que ya terminó: su contenedor
// está detenido (o nunca arrancó).
var terminalStates = []string{"complete", "failed", "shutdown", "rejected", "orphaned", "remove"}

// expiredTasks son las tareas de un servicio cuyo contenedor se borra (ver
// Execute), en el orden de tasks.
func expiredTasks(tasks []service.SwarmTask, app service.LogRetention, local string, now time.Time) []service.SwarmTask {
	// keep son los KeepDeploys deploys más recientes del servicio y los de
	// las tareas que Swarm quiere corriendo: después de un deploy que falló y
	// volvió atrás, el que corre no queda afuera por el que falló.
	keep := map[int64]bool{}
	if app.KeepDeploys > 0 {
		var ids []int64
		for _, t := range tasks {
			if t.DeployID > 0 && !slices.Contains(ids, t.DeployID) {
				ids = append(ids, t.DeployID)
			}
			if t.DesiredState == "running" {
				keep[t.DeployID] = true
			}
		}
		slices.SortFunc(ids, func(a, b int64) int { return cmp.Compare(b, a) }) // del más nuevo al más viejo
		for _, id := range ids[:min(app.KeepDeploys, len(ids))] {
			keep[id] = true
		}
	}
	cutoff := now.Add(-time.Duration(app.KeepDays) * 24 * time.Hour)
	var out []service.SwarmTask
	for _, t := range tasks {
		if t.NodeID != local || t.ContainerID == "" || (t.DesiredState != "shutdown" && t.DesiredState != "remove") ||
			!slices.Contains(terminalStates, t.State) {
			continue
		}
		oldDeploy := app.KeepDeploys > 0 && t.DeployID > 0 && !keep[t.DeployID]
		oldTask := app.KeepDays > 0 && !t.UpdatedAt.IsZero() && t.UpdatedAt.Before(cutoff)
		if oldDeploy || oldTask {
			out = append(out, t)
		}
	}
	return out
}
