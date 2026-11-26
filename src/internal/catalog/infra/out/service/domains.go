// Package service tiene los adaptadores de catalog que leen tablas de otros
// módulos (§4.1 regla 1).
package service

import (
	"context"

	"github.com/CPU-commits/muelle/src/internal/catalog/domain/service"
	"github.com/CPU-commits/muelle/src/shared/infra/out/sqlite"
)

// DomainCounter lee las tablas domains y domain_routes (de ingress).
type DomainCounter struct {
	db *sqlite.DB
}

var _ service.AppDomains = (*DomainCounter)(nil)

func NewDomainCounter(db *sqlite.DB) *DomainCounter { return &DomainCounter{db: db} }

// CountByApp cuenta los dominios de la app y las reglas de ruta (de
// cualquier dominio) que la tienen de destino.
func (c *DomainCounter) CountByApp(ctx context.Context, appID int64) (int, error) {
	var n int
	err := c.db.Conn(ctx).QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM domains WHERE app_id = ?) + (SELECT COUNT(*) FROM domain_routes WHERE app_id = ?)`,
		appID, appID).Scan(&n)
	return n, err
}
