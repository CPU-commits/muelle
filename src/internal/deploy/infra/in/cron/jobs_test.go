package cron

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// "retención de logs" corre cada hora, registra cuántos contenedores borró
// (solo si borró alguno) y devuelve el error del caso de uso, también con
// lo que alcanzó a borrar.
func TestJobs(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	n, boom := 0, error(nil)
	calls := 0
	jobs := Jobs(func(ctx context.Context) (int, error) { calls++; return n, boom }, log)
	if len(jobs) != 1 || jobs[0].Name != "retención de logs" || jobs[0].Every != time.Hour {
		t.Fatalf("jobs: %+v", jobs)
	}

	if err := jobs[0].Run(context.Background()); err != nil || calls != 1 || logs.Len() != 0 {
		t.Fatalf("sin nada que borrar: err=%v calls=%d log=%q", err, calls, logs.String())
	}
	n = 3
	if err := jobs[0].Run(context.Background()); err != nil || !strings.Contains(logs.String(), `msg="logs purgados" contenedores=3`) {
		t.Fatalf("err=%v log=%q", err, logs.String())
	}
	logs.Reset()
	n, boom = 1, errors.New("boom")
	if err := jobs[0].Run(context.Background()); !errors.Is(err, boom) || !strings.Contains(logs.String(), "contenedores=1") {
		t.Fatalf("err=%v log=%q", err, logs.String())
	}
}
