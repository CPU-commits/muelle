package sqlite

import (
	"context"

	"github.com/CPU-commits/muelle/src/internal/ingress/domain/entity"
	sharedrepo "github.com/CPU-commits/muelle/src/shared/domain/repository"
	sqlitedb "github.com/CPU-commits/muelle/src/shared/infra/out/sqlite"
)

// Las reglas de ruta de los dominios (tabla domain_routes, migración 0008).

const routeSelect = `SELECT id, domain_id, app_id, path_prefix, target_service, target_port FROM domain_routes`

func (r *Domains) Routes(ctx context.Context, domainID int64) ([]entity.Route, error) {
	out := []entity.Route{}
	err := r.eachRoute(ctx, func(rt entity.Route) { out = append(out, rt) },
		routeSelect+` WHERE domain_id = ? ORDER BY path_prefix`, domainID)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Domains) AllRoutes(ctx context.Context) (map[int64][]entity.Route, error) {
	out := map[int64][]entity.Route{}
	err := r.eachRoute(ctx, func(rt entity.Route) { out[rt.DomainID] = append(out[rt.DomainID], rt) },
		routeSelect+` ORDER BY domain_id, path_prefix`)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReplaceRoutes borra las reglas del dominio e inserta rs en una sola
// transacción (la del ctx, si trae una). El DomainID y el ID de cada regla
// se ignoran: son domainID y los que asigna la base. Si la app de una regla
// no existe (se borró entre medio) es repository.ErrNotFound, y no cambia
// nada.
func (r *Domains) ReplaceRoutes(ctx context.Context, domainID int64, rs []entity.Route) error {
	return r.db.InTx(ctx, func(ctx context.Context) error {
		conn := r.db.Conn(ctx)
		if _, err := conn.ExecContext(ctx, `DELETE FROM domain_routes WHERE domain_id = ?`, domainID); err != nil {
			return err
		}
		for _, rt := range rs {
			if _, err := conn.ExecContext(ctx, `INSERT INTO domain_routes (domain_id, path_prefix, app_id, target_service, target_port)
				VALUES (?, ?, ?, ?, ?)`, domainID, rt.PathPrefix, rt.AppID, rt.TargetService, rt.TargetPort); err != nil {
				if sqlitedb.IsForeignKey(err) {
					// La app de destino (o el dominio, que quien llama lee
					// con el lock) se borró entre medio.
					return sharedrepo.ErrNotFound
				}
				return err
			}
		}
		return nil
	})
}

// eachRoute llama a fn con cada regla de la consulta q.
func (r *Domains) eachRoute(ctx context.Context, fn func(entity.Route), q string, args ...any) error {
	rows, err := r.db.Conn(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rt entity.Route
		if err := rows.Scan(&rt.ID, &rt.DomainID, &rt.AppID, &rt.PathPrefix, &rt.TargetService, &rt.TargetPort); err != nil {
			return err
		}
		fn(rt)
	}
	return rows.Err()
}
