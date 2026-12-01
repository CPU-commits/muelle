package usecases

import (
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
//   - y no cumple alguna de las reglas: su versión (la configuración de su
//     contenedor: la comparten las tareas de un deploy, también los
//     reinicios, y un deploy que no cambió nada no crea tareas) no está entre
//     las KeepDeploys más recientes del servicio (ordenadas por la tarea más
//     nueva de cada una, contadas entre todas sus tareas, así que la actual
//     es una; una tarea sin versión nunca sale por esta regla) ni es la de
//     una tarea que Swarm quiere corriendo (que siempre se conserva, también
//     después de un rollback), o se detuvo hace más de KeepDays días.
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
	// keep son las KeepDeploys versiones más recientes del servicio (por la
	// tarea más nueva de cada una) y las de las tareas que Swarm quiere
	// corriendo: la que corre nunca queda afuera por una más nueva que falló.
	keep := map[string]bool{}
	if app.KeepDeploys > 0 {
		newest := map[string]time.Time{}
		var versions []string
		for _, t := range tasks {
			if t.Version == "" {
				continue
			}
			if at, ok := newest[t.Version]; !ok {
				versions = append(versions, t.Version)
				newest[t.Version] = t.CreatedAt
			} else if t.CreatedAt.After(at) {
				newest[t.Version] = t.CreatedAt
			}
			if t.DesiredState == "running" {
				keep[t.Version] = true
			}
		}
		// De la más nueva a la más vieja; estable, para un orden fijo con empates.
		slices.SortStableFunc(versions, func(a, b string) int { return newest[b].Compare(newest[a]) })
		for _, v := range versions[:min(app.KeepDeploys, len(versions))] {
			keep[v] = true
		}
	}
	cutoff := now.Add(-time.Duration(app.KeepDays) * 24 * time.Hour)
	var out []service.SwarmTask
	for _, t := range tasks {
		if t.NodeID != local || t.ContainerID == "" || (t.DesiredState != "shutdown" && t.DesiredState != "remove") ||
			!slices.Contains(terminalStates, t.State) {
			continue
		}
		oldDeploy := app.KeepDeploys > 0 && t.Version != "" && !keep[t.Version]
		oldTask := app.KeepDays > 0 && !t.UpdatedAt.IsZero() && t.UpdatedAt.Before(cutoff)
		if oldDeploy || oldTask {
			out = append(out, t)
		}
	}
	return out
}
