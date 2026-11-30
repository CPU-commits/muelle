// Package cron arma las tareas periódicas del módulo deploy.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/CPU-commits/muelle/src/cmd/cron"
)

// Every es la frecuencia de la retención de logs.
const Every = time.Hour

// Jobs es "retención de logs" (contrato §2.9): purge borra los contenedores
// detenidos de las tareas viejas de las apps con reglas y devuelve cuántos
// borró, que quedan en el log si son más que 0 (también si hubo un error en
// alguna app: lo que se borró, se borró).
func Jobs(purge func(ctx context.Context) (int, error), log *slog.Logger) []cron.Job {
	return []cron.Job{
		{
			Name:  "retención de logs",
			Every: Every,
			Run: func(ctx context.Context) error {
				n, err := purge(ctx)
				if n > 0 {
					log.Info("logs purgados", "contenedores", n)
				}
				return err
			},
		},
	}
}
