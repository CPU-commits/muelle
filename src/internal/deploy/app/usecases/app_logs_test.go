package usecases

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CPU-commits/muelle/src/internal/deploy/app/dto"
	"github.com/CPU-commits/muelle/src/internal/deploy/domain/service"
	outservice "github.com/CPU-commits/muelle/src/internal/deploy/infra/out/service"
	shared "github.com/CPU-commits/muelle/src/shared/domain/entity"
	"github.com/CPU-commits/muelle/src/shared/domain/naming"
	srepo "github.com/CPU-commits/muelle/src/shared/domain/repository"
	"github.com/CPU-commits/muelle/src/shared/infra/out/docker"
	"github.com/CPU-commits/muelle/src/shared/infra/out/docker/dockertest"
)

// logsCluster envuelve al adaptador: anota las LogOptions de cada
// ServiceLogs y, si end no es nil, el stream termina con io.EOF cuando se
// cierra end (como el log de un servicio que se borra con follow). Las
// líneas de first salen antes que las de Docker (el fake descarta con since
// los pedazos, que no tienen hora).
type logsCluster struct {
	service.Cluster
	mu    sync.Mutex
	opts  []service.LogOptions
	end   chan struct{}
	first []service.LogLine
}

func (c *logsCluster) ServiceLogs(ctx context.Context, id string, o service.LogOptions) (service.LogStream, error) {
	c.mu.Lock()
	c.opts = append(c.opts, o)
	c.mu.Unlock()
	st, err := c.Cluster.ServiceLogs(ctx, id, o)
	if err != nil {
		return st, err
	}
	if c.first != nil {
		st = &firstStream{LogStream: st, first: slices.Clone(c.first)}
	}
	if c.end == nil {
		return st, nil
	}
	return &endingStream{LogStream: st, end: c.end}, nil
}

// firstStream entrega first antes que las líneas de LogStream.
type firstStream struct {
	service.LogStream
	first []service.LogLine
}

func (s *firstStream) Next() (service.LogLine, error) {
	if len(s.first) > 0 {
		l := s.first[0]
		s.first = s.first[1:]
		return l, nil
	}
	return s.LogStream.Next()
}

func (c *logsCluster) options() []service.LogOptions {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.opts)
}

// endingStream devuelve io.EOF cuando se cierra end.
type endingStream struct {
	service.LogStream
	end chan struct{}
}

func (s *endingStream) Next() (service.LogLine, error) {
	type res struct {
		l   service.LogLine
		err error
	}
	ch := make(chan res, 1)
	go func() { l, err := s.LogStream.Next(); ch <- res{l, err} }()
	select {
	case r := <-ch:
		return r.l, r.err
	case <-s.end:
		s.LogStream.Close()
		return service.LogLine{}, io.EOF
	}
}

type logsFixture struct {
	*fixture
	docker  *dockertest.Fake
	env     *fakeEnv
	cluster *logsCluster
	u       *AppLogs
}

func newLogsFixture(t *testing.T) *logsFixture {
	t.Helper()
	f := newFixture(t)
	d := dockertest.New()
	c := &logsCluster{Cluster: outservice.NewDocker(d)}
	env := newFakeEnv()
	return &logsFixture{fixture: f, docker: d, env: env, cluster: c, u: NewAppLogs(f.apps, c, env)}
}

var apiService = naming.Service("auditfy", "staging", "api", "api")

// putAPI deja el servicio api de la app, con dos tareas (slots 1 y 2).
func (f *logsFixture) putAPI() {
	two := uint64(2)
	f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
		Name: apiService, Labels: naming.Labels("auditfy", "staging", "api", 3), Replicas: &two,
	},
		docker.Task{ID: "t1aaaaaaaaaa", Slot: 1, State: "running", DesiredState: "running"},
		docker.Task{ID: "t2bbbbbbbbbb", Slot: 2, State: "running", DesiredState: "running"})
}

func str(s string) *string { return &s }

func logsReq(service string, kv ...string) dto.AppLogsRequest {
	in := dto.AppLogsRequest{AppRef: apiRef, Service: service}
	for i := 0; i+1 < len(kv); i += 2 {
		switch kv[i] {
		case "tail":
			in.Tail = str(kv[i+1])
		case "since":
			in.Since = str(kv[i+1])
		case "follow":
			in.Follow = str(kv[i+1])
		case "deploy":
			in.Deploy = str(kv[i+1])
		}
	}
	return in
}

// collect lee las líneas hasta que el stream termina (o pasan 5 s).
func collect(t *testing.T, s *AppLogStream) []dto.AppLogLine {
	t.Helper()
	var out []dto.AppLogLine
	timeout := time.After(5 * time.Second)
	for {
		select {
		case l, ok := <-s.Lines():
			if !ok {
				return out
			}
			out = append(out, l)
		case <-timeout:
			t.Fatalf("el stream no terminó; llegaron %+v", out)
		}
	}
}

func nextLine(t *testing.T, s *AppLogStream) dto.AppLogLine {
	t.Helper()
	select {
	case l, ok := <-s.Lines():
		if !ok {
			t.Fatalf("el stream terminó: %v", s.Err())
		}
		return l
	case <-time.After(5 * time.Second):
		t.Fatal("no llegó ninguna línea")
	}
	return dto.AppLogLine{}
}

// La query (contrato §2.9), después de la app: service obligatorio y slug;
// tail de 0 a 5000 (200 por defecto); since RFC 3339, que reemplaza a tail
// (tail no se mira); follow vacío, 0 o 1; deploy vacío o current, el último.
func TestAppLogsQuery(t *testing.T) {
	f := newLogsFixture(t)
	f.putAPI()
	ctx := context.Background()
	if _, err := f.u.Open(ctx, dto.AppLogsRequest{AppRef: dto.AppRef{Project: "auditfy", Stage: "staging", App: "nada"}}); !errors.Is(err, srepo.ErrNotFound) {
		t.Fatalf("la app antes que la query: %v", err)
	}
	for _, c := range []struct {
		in   dto.AppLogsRequest
		want string
	}{
		{logsReq(""), "service: es obligatorio"},
		{logsReq("API"), "service: "},
		{logsReq("api_api"), "service: "},
		{logsReq("abcdefghijklmnopq"), "service: "},
		{logsReq("", "tail", "abc"), "service: es obligatorio"},
		{logsReq("api", "tail", "abc"), "tail: "},
		{logsReq("api", "tail", ""), "tail: "},
		{logsReq("api", "tail", "-1"), "tail: "},
		{logsReq("api", "tail", "5001"), "tail: "},
		{logsReq("api", "tail", "+5"), "tail: "},
		{logsReq("api", "since", "ayer"), "since: "},
		{logsReq("api", "since", ""), "since: "},
		{logsReq("api", "since", "ayer", "tail", "abc"), "since: "},
		{logsReq("api", "follow", "2"), "follow: "},
		{logsReq("api", "follow", "true"), "follow: "},
		{logsReq("api", "tail", "abc", "follow", "2"), "tail: "},
		{logsReq("api", "deploy", "nope"), "deploy: tiene que ser current"},
		{logsReq("api", "deploy", "CURRENT"), "deploy: tiene que ser current"},
		{logsReq("api", "deploy", "4"), "deploy: tiene que ser current"},
		{logsReq("api", "deploy", "all"), "deploy: tiene que ser current"},
		{logsReq("api", "tail", "abc", "deploy", "nope"), "tail: "},
		{logsReq("api", "since", "ayer", "deploy", "nope"), "since: "},
		{logsReq("api", "follow", "2", "deploy", "nope"), "follow: "},
		{logsReq("", "deploy", "nope"), "service: es obligatorio"},
	} {
		_, err := f.u.Open(ctx, c.in)
		if err == nil {
			t.Errorf("%+v: sin error", c.in)
			continue
		}
		if msg := validationMessage(t, err); !strings.HasPrefix(msg, c.want) {
			t.Errorf("%+v: %q, esperaba %q", c.in, msg, c.want)
		}
	}

	since := "2026-10-10T14:31:40.118Z"
	sinceT := time.Date(2026, 10, 10, 14, 31, 40, 118_000_000, time.UTC)
	for _, c := range []struct {
		in   dto.AppLogsRequest
		want service.LogOptions
	}{
		{logsReq("api"), service.LogOptions{Tail: 200}},
		{logsReq("api", "tail", "0", "follow", "1"), service.LogOptions{Tail: 0, Follow: true}},
		{logsReq("api", "tail", "5000", "follow", "0"), service.LogOptions{Tail: 5000}},
		{logsReq("api", "follow", ""), service.LogOptions{Tail: 200}},
		{logsReq("api", "since", since, "tail", "10"), service.LogOptions{Tail: 5000, Since: sinceT}},
		{logsReq("api", "since", since, "tail", "abc"), service.LogOptions{Tail: 5000, Since: sinceT}},
		{logsReq("api", "since", since, "tail", "99999", "follow", "1"), service.LogOptions{Tail: 5000, Since: sinceT, Follow: true}},
		{logsReq("api", "since", "2026-10-10T11:31:40.118-03:00"), service.LogOptions{Tail: 5000, Since: sinceT}},
		// Sin versión en las tareas, current no filtra.
		{logsReq("api", "deploy", ""), service.LogOptions{Tail: 200}},
		{logsReq("api", "deploy", "current", "tail", "10"), service.LogOptions{Tail: 10}},
	} {
		before := len(f.cluster.options())
		s, err := f.u.Open(ctx, c.in)
		if err != nil {
			t.Errorf("%+v: %v", c.in, err)
			continue
		}
		s.Close()
		opts := f.cluster.options()
		if len(opts) != before+1 || opts[before].Tail != c.want.Tail || opts[before].Follow != c.want.Follow || !opts[before].Since.Equal(c.want.Since) {
			t.Errorf("%+v: %+v, esperaba %+v", c.in, opts[len(opts)-1], c.want)
		}
	}
}

// El servicio se busca por su nombre completo de Swarm y tiene que llevar
// las etiquetas de la app: el parámetro nunca llega tal cual a Docker (podría
// ser un id o un prefijo de id de otro servicio).
func TestAppLogsLookup(t *testing.T) {
	f := newLogsFixture(t)
	ctx := context.Background()
	if _, err := f.u.Open(ctx, logsReq("api")); !errors.Is(err, srepo.ErrNotFound) {
		t.Fatalf("sin el servicio: %v", err)
	}
	// Uno con ese nombre que no creó muelle (sin las etiquetas de la app).
	f.docker.PutService(docker.Service{Name: apiService, Labels: map[string]string{"x": "y"}})
	if _, err := f.u.Open(ctx, logsReq("api")); !errors.Is(err, srepo.ErrNotFound) {
		t.Fatalf("sin las etiquetas: %v", err)
	}
	// Con las de otra app tampoco.
	f.docker.PutService(docker.Service{Name: apiService, Labels: naming.AppLabels("auditfy", "staging", "web")})
	if _, err := f.u.Open(ctx, logsReq("api")); !errors.Is(err, srepo.ErrNotFound) {
		t.Fatalf("con las etiquetas de otra app: %v", err)
	}
	// El id de un servicio como parámetro se busca como nombre corto
	// (auditfy_staging_api_<id>): nunca llega tal cual a Docker.
	f.putAPI()
	svc, _ := f.docker.InspectService(ctx, apiService)
	if _, err := f.u.Open(ctx, logsReq(svc.ID)); !errors.Is(err, srepo.ErrNotFound) {
		t.Fatalf("un id como servicio: %v", err)
	}
	s, err := f.u.Open(ctx, logsReq("api"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	for _, c := range f.docker.Calls() {
		op, arg, _ := strings.Cut(c, " ")
		if (op == "InspectService" && !strings.HasPrefix(arg, "auditfy_staging_api_")) || (op == "ServiceLogs" && arg != svc.ID) {
			t.Fatalf("llamada a Docker con otro nombre: %q (%v)", c, f.docker.Calls())
		}
	}
	f.docker.SetUnavailable(true)
	if _, err := f.u.Open(ctx, logsReq("api")); !errors.Is(err, shared.ErrDockerUnavailable) {
		t.Fatalf("Docker caído: %v", err)
	}
}

// since es inclusivo y time va truncada al milisegundo: reconectar con el
// time de la última línea la vuelve a traer.
func TestAppLogsSinceInclusive(t *testing.T) {
	f := newLogsFixture(t)
	f.putAPI()
	base := time.Date(2026, 10, 10, 14, 31, 40, 0, time.UTC)
	f.docker.AppendServiceLogs(apiService,
		docker.LogLine{Time: base, Stream: "stdout", TaskID: "t1aaaaaaaaaa", Text: "uno"},
		docker.LogLine{Time: base.Add(1500 * time.Microsecond), Stream: "stderr", TaskID: "t2bbbbbbbbbb", Text: "dos"},
	)
	s, err := f.u.Open(context.Background(), logsReq("api"))
	if err != nil {
		t.Fatal(err)
	}
	lines := collect(t, s)
	if !errors.Is(s.Err(), io.EOF) || len(lines) != 2 {
		t.Fatalf("%+v, %v", lines, s.Err())
	}
	last := lines[1]
	if last.Time == nil || !last.Time.Equal(base.Add(time.Millisecond)) || *last.Task != "api.2" || last.Stream != "stderr" || last.Line != "dos" {
		t.Fatalf("última línea: %+v", last)
	}
	if first := lines[0]; *first.Task != "api.1" || first.Stream != "stdout" {
		t.Fatalf("primera línea: %+v", first)
	}
	s, err = f.u.Open(context.Background(), logsReq("api", "since", last.Time.Format(time.RFC3339Nano)))
	if err != nil {
		t.Fatal(err)
	}
	again := collect(t, s)
	if len(again) != 1 || again[0].Line != "dos" {
		t.Fatalf("desde la última: %+v", again)
	}
}

// Un secreto partido en dos pedazos de una línea larga sale enmascarado: los
// pedazos se unen antes de enmascarar (contrato §2.5), y la línea se corta a
// 16 KiB. Un pedazo que llega solo se manda a los 200 ms.
func TestAppLogsMasksAndJoins(t *testing.T) {
	f := newLogsFixture(t)
	f.putAPI()
	const secret = "s3cr3t-0123456789abc"
	f.env.set(f.apiID, map[string]string{"K": secret}, secret)
	at := time.Date(2026, 10, 10, 14, 0, 0, 0, time.UTC)
	head := strings.Repeat("x", 16<<10-10) + secret[:10]
	f.docker.AppendServiceLogs(apiService,
		docker.LogLine{Time: at, Stream: "stdout", TaskID: "t1aaaaaaaaaa", Text: head},
		docker.LogLine{Stream: "stdout", Text: secret[10:] + " fin"},
		docker.LogLine{Time: at, Stream: "stdout", TaskID: "t1aaaaaaaaaa", Text: "corta " + secret},
		docker.LogLine{Time: at, Stream: "stdout", TaskID: "t1aaaaaaaaaa", Text: strings.Repeat("é", 10<<10)},
	)
	s, err := f.u.Open(context.Background(), logsReq("api", "follow", "1"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	joined := nextLine(t, s)
	if strings.Contains(joined.Line, secret[:10]) || strings.Contains(joined.Line, secret[10:]) || !strings.HasSuffix(joined.Line, "*** fin") {
		t.Fatalf("la línea unida: …%q", joined.Line[len(joined.Line)-40:])
	}
	if l := nextLine(t, s); l.Line != "corta ***" {
		t.Fatalf("segunda: %q", l.Line)
	}
	// La última (20 KiB de é) se corta a 16 KiB con "…", sin partir una runa;
	// llega a los 200 ms aunque no venga nada después.
	long := nextLine(t, s)
	if len(long.Line) > 16<<10 || !strings.HasSuffix(long.Line, "…") || strings.ContainsRune(long.Line, '�') {
		t.Fatalf("la larga: %d bytes, …%q", len(long.Line), long.Line[len(long.Line)-8:])
	}
}

// Con follow, una tarea nueva (un deploy durante el stream) sale con su slot:
// se vuelven a leer las tareas una vez por id desconocido.
func TestAppLogsNewTaskSlot(t *testing.T) {
	f := newLogsFixture(t)
	f.putAPI()
	s, err := f.u.Open(context.Background(), logsReq("api", "follow", "1"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tasksCalls := func() int {
		n := 0
		for _, c := range f.docker.Calls() {
			if strings.HasPrefix(c, "ListTasks") {
				n++
			}
		}
		return n
	}
	before := tasksCalls()
	f.docker.SetTasks(apiService,
		docker.Task{ID: "t3cccccccccc", Slot: 2, State: "running", DesiredState: "running"},
		docker.Task{ID: "t1aaaaaaaaaa", Slot: 1, State: "running", DesiredState: "running"})
	at := time.Date(2026, 10, 10, 14, 0, 0, 0, time.UTC)
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: at, Stream: "stdout", TaskID: "t3cccccccccc", Text: "nueva"})
	if l := nextLine(t, s); *l.Task != "api.2" {
		t.Fatalf("tarea nueva: %q", *l.Task)
	}
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: at, Stream: "stdout", TaskID: "t3cccccccccc", Text: "otra"})
	nextLine(t, s)
	// Un id que sigue sin aparecer sale con sus 7 primeros, sin volver a preguntar.
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: at, Stream: "stdout", TaskID: "zzzzzzzzzzzz", Text: "huérfana"})
	if l := nextLine(t, s); *l.Task != "api.zzzzzzz" {
		t.Fatalf("tarea que no está: %q", *l.Task)
	}
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: at, Stream: "stdout", TaskID: "zzzzzzzzzzzz", Text: "huérfana 2"})
	nextLine(t, s)
	if n := tasksCalls() - before; n != 2 {
		t.Fatalf("ListTasks después de abrir: %d, esperaba 2 (uno por id desconocido)", n)
	}
}

// Un servicio global: la tarea es <servicio>.<7 del id>.
func TestAppLogsGlobalTask(t *testing.T) {
	f := newLogsFixture(t)
	f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
		Name: apiService, Labels: naming.AppLabels("auditfy", "staging", "api"),
	}, docker.Task{ID: "g1abcdefghij", State: "running", DesiredState: "running"})
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: t0, Stream: "stdout", TaskID: "g1abcdefghij", Text: "hola"})
	s, err := f.u.Open(context.Background(), logsReq("api"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := collect(t, s); len(lines) != 1 || *lines[0].Task != "api.g1abcde" {
		t.Fatalf("%+v", lines)
	}
}

// Sin follow, las líneas y io.EOF; con follow, el log termina (io.EOF)
// cuando Docker lo cierra (el servicio se borró), y Close lo corta.
func TestAppLogsFollowEnd(t *testing.T) {
	f := newLogsFixture(t)
	f.putAPI()
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: t0, Stream: "stdout", TaskID: "t1aaaaaaaaaa", Text: "uno"})
	s, err := f.u.Open(context.Background(), logsReq("api"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := collect(t, s); len(lines) != 1 || !errors.Is(s.Err(), io.EOF) {
		t.Fatalf("sin follow: %+v, %v", lines, s.Err())
	}

	f.cluster.end = make(chan struct{})
	s, err = f.u.Open(context.Background(), logsReq("api", "follow", "1"))
	if err != nil {
		t.Fatal(err)
	}
	if l := nextLine(t, s); l.Line != "uno" {
		t.Fatalf("con follow: %+v", l)
	}
	close(f.cluster.end)
	if lines := collect(t, s); len(lines) != 0 || !errors.Is(s.Err(), io.EOF) {
		t.Fatalf("al borrarse el servicio: %+v, %v", lines, s.Err())
	}
	f.cluster.end = nil

	// Close termina un stream con follow (el cliente se fue).
	s, err = f.u.Open(context.Background(), logsReq("api", "follow", "1"))
	if err != nil {
		t.Fatal(err)
	}
	nextLine(t, s)
	s.Close()
	collect(t, s)
	if errors.Is(s.Err(), io.EOF) {
		t.Fatal("un stream cerrado no terminó por EOF")
	}
}

// deploy4At es cuando se creó la tarea del deploy 4 de putDeploys.
var deploy4At = t0.Add(10 * time.Minute)

// putDeploys deja el servicio api con la tarea del deploy 3 ya apagada y la
// del deploy 4 corriendo (las dos en el slot 1, cada una con el hash de su
// spec, como las da Docker), y líneas de las dos: la vieja escribe una
// después de que arrancó la nueva (mientras se apaga).
func (f *logsFixture) putDeploys() {
	one := uint64(1)
	f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
		Name: apiService, Labels: naming.Labels("auditfy", "staging", "api", 4), Replicas: &one,
	},
		docker.Task{ID: "t3oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0, SpecHash: "spec-3"},
		docker.Task{ID: "t4newnewnewn", Slot: 1, State: "running", DesiredState: "running", CreatedAt: deploy4At, SpecHash: "spec-4"})
	f.docker.AppendServiceLogs(apiService,
		docker.LogLine{Time: t0.Add(time.Minute), Stream: "stdout", TaskID: "t3oldoldoldo", Text: "vieja"},
		docker.LogLine{Time: deploy4At.Add(time.Second), Stream: "stdout", TaskID: "t4newnewnewn", Text: "nueva 1"},
		docker.LogLine{Time: deploy4At.Add(2 * time.Second), Stream: "stderr", TaskID: "t3oldoldoldo", Text: "vieja tarde"},
		docker.LogLine{Time: deploy4At.Add(3 * time.Second), Stream: "stdout", TaskID: "t4newnewnewn", Text: "nueva 2"},
	)
}

// listTasksCalls son las llamadas a ListTasks que recibió Docker.
func (f *logsFixture) listTasksCalls() int {
	n := 0
	for _, c := range f.docker.Calls() {
		if strings.HasPrefix(c, "ListTasks") {
			n++
		}
	}
	return n
}

// texts es "<tarea> <línea>" de cada línea ("-" sin tarea).
func texts(lines []dto.AppLogLine) []string {
	out := []string{}
	for _, l := range lines {
		task := "-"
		if l.Task != nil {
			task = *l.Task
		}
		out = append(out, task+" "+l.Line)
	}
	return out
}

// openAll abre el log, lo lee entero (sin follow) y devuelve sus líneas y
// las LogOptions con que se pidió a Docker.
func (f *logsFixture) openAll(t *testing.T, in dto.AppLogsRequest) ([]string, service.LogOptions) {
	t.Helper()
	s, err := f.u.Open(context.Background(), in)
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	lines := collect(t, s)
	if !errors.Is(s.Err(), io.EOF) {
		t.Fatalf("%+v: terminó con %v", in, s.Err())
	}
	opts := f.cluster.options()
	return texts(lines), opts[len(opts)-1]
}

func sameOptions(a, b service.LogOptions) bool {
	return a.Tail == b.Tail && a.Follow == b.Follow && a.Since.Equal(b.Since)
}

// deploy=current trae solo las líneas de las tareas de la versión actual (la
// de las que Swarm quiere corriendo), con los mismos nombres de tarea.
// Sin since, desde que se creó su primera tarea y con el tail pedido; con
// since, el más tardío de los dos (y tail 5000).
func TestAppLogsDeployCurrent(t *testing.T) {
	f := newLogsFixture(t)
	f.putDeploys()
	for _, c := range []struct {
		in    dto.AppLogsRequest
		lines []string
		opts  service.LogOptions
	}{
		{logsReq("api", "deploy", "current"), []string{"api.1 nueva 1", "api.1 nueva 2"}, service.LogOptions{Tail: 200, Since: deploy4At}},
		{logsReq("api", "deploy", "current", "tail", "1"), []string{"api.1 nueva 2"}, service.LogOptions{Tail: 1, Since: deploy4At}},
		{logsReq("api", "deploy", "current", "since", t0.Format(time.RFC3339Nano)), []string{"api.1 nueva 1", "api.1 nueva 2"},
			service.LogOptions{Tail: 5000, Since: deploy4At}},
		// La línea vieja de después de since tampoco sale.
		{logsReq("api", "deploy", "current", "since", deploy4At.Add(2*time.Second).Format(time.RFC3339Nano)), []string{"api.1 nueva 2"},
			service.LogOptions{Tail: 5000, Since: deploy4At.Add(2 * time.Second)}},
	} {
		lines, opts := f.openAll(t, c.in)
		if !slices.Equal(lines, c.lines) {
			t.Errorf("%+v: %q, esperaba %q", c.in, lines, c.lines)
		}
		if !sameOptions(opts, c.opts) {
			t.Errorf("%+v: %+v, esperaba %+v", c.in, opts, c.opts)
		}
	}

	// Un deploy que no cambió nada (el servicio lleva otro muelle.deploy, sin
	// tareas nuevas) no cambia lo que sale.
	tasks, err := f.docker.ListTasks(context.Background(), docker.TaskFilter{Service: apiService})
	if err != nil {
		t.Fatal(err)
	}
	one := uint64(1)
	f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
		Name: apiService, Labels: naming.Labels("auditfy", "staging", "api", 5), Replicas: &one,
	}, tasks...)
	lines, opts := f.openAll(t, logsReq("api", "deploy", "current"))
	if want := []string{"api.1 nueva 1", "api.1 nueva 2"}; !slices.Equal(lines, want) || !sameOptions(opts, service.LogOptions{Tail: 200, Since: deploy4At}) {
		t.Fatalf("después del deploy sin cambios: %q %+v", lines, opts)
	}
}

// Sin deploy (o vacío), todo como antes: las líneas de todos los deploys,
// las LogOptions de la query y una sola lectura de las tareas.
func TestAppLogsWithoutDeployKeepsAll(t *testing.T) {
	f := newLogsFixture(t)
	f.putDeploys()
	all := []string{"api.1 vieja", "api.1 nueva 1", "api.1 vieja tarde", "api.1 nueva 2"}
	for _, in := range []dto.AppLogsRequest{logsReq("api"), logsReq("api", "deploy", "")} {
		before := f.listTasksCalls()
		lines, opts := f.openAll(t, in)
		if !slices.Equal(lines, all) {
			t.Errorf("%+v: %q, esperaba %q", in, lines, all)
		}
		if !sameOptions(opts, service.LogOptions{Tail: 200}) {
			t.Errorf("%+v: %+v", in, opts)
		}
		if n := f.listTasksCalls() - before; n != 1 {
			t.Errorf("%+v: %d ListTasks, esperaba 1", in, n)
		}
	}
	lines, opts := f.openAll(t, logsReq("api", "since", deploy4At.Format(time.RFC3339Nano)))
	if want := all[1:]; !slices.Equal(lines, want) || !sameOptions(opts, service.LogOptions{Tail: 5000, Since: deploy4At}) {
		t.Fatalf("con since: %q %+v", lines, opts)
	}
}

// Con follow, un deploy nuevo durante el stream sigue saliendo (sus tareas
// aparecen después de abrir); una tarea que no está, una de la versión
// anterior y un pedazo sin su línea no salen. Se vuelven a leer las tareas una sola vez
// por id desconocido, como para su nombre.
func TestAppLogsDeployCurrentFollow(t *testing.T) {
	f := newLogsFixture(t)
	f.putDeploys()
	s, err := f.u.Open(context.Background(), logsReq("api", "deploy", "current", "follow", "1"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, want := range []string{"nueva 1", "nueva 2"} {
		if l := nextLine(t, s); l.Line != want {
			t.Fatalf("%q, esperaba %q", l.Line, want)
		}
	}
	before := f.listTasksCalls()
	at := deploy4At.Add(time.Hour)
	f.docker.SetTasks(apiService,
		docker.Task{ID: "t5fivefivefi", Slot: 1, State: "running", DesiredState: "running", CreatedAt: at, SpecHash: "spec-5"},
		docker.Task{ID: "t4newnewnewn", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: deploy4At, SpecHash: "spec-4"},
		docker.Task{ID: "t3oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0, SpecHash: "spec-3"})
	f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: at.Add(time.Second), Stream: "stdout", TaskID: "t5fivefivefi", Text: "deploy 5"})
	if l := nextLine(t, s); l.Line != "deploy 5" || *l.Task != "api.1" {
		t.Fatalf("la tarea del deploy nuevo: %+v", l)
	}
	f.docker.AppendServiceLogs(apiService,
		docker.LogLine{Time: at.Add(2 * time.Second), Stream: "stdout", TaskID: "zzzzzzzzzzzz", Text: "huérfana"},
		docker.LogLine{Time: at.Add(3 * time.Second), Stream: "stdout", TaskID: "t3oldoldoldo", Text: "vieja"},
		docker.LogLine{Time: at.Add(4 * time.Second), Stream: "stdout", TaskID: "t4newnewnewn", Text: "nueva 3"},
	)
	if l := nextLine(t, s); l.Line != "nueva 3" || *l.Task != "api.1" {
		t.Fatalf("después de la desconocida y la vieja: %+v", l)
	}
	f.docker.AppendServiceLogs(apiService,
		docker.LogLine{Time: at.Add(5 * time.Second), Stream: "stdout", TaskID: "zzzzzzzzzzzz", Text: "huérfana 2"},
		docker.LogLine{Time: at.Add(6 * time.Second), Stream: "stdout", TaskID: "t5fivefivefi", Text: "deploy 5 otra"},
	)
	if l := nextLine(t, s); l.Line != "deploy 5 otra" {
		t.Fatalf("después de la desconocida otra vez: %+v", l)
	}
	if n := f.listTasksCalls() - before; n != 2 {
		t.Fatalf("ListTasks después de abrir: %d, esperaba 2 (uno por id desconocido)", n)
	}
}

// Un pedazo de una línea larga sale con su línea; uno que llega sin ella
// (no se sabe de qué tarea es) no sale con deploy=current, y sí sin deploy.
func TestAppLogsDeployCurrentPieces(t *testing.T) {
	f := newLogsFixture(t)
	f.putDeploys()
	f.cluster.first = []service.LogLine{
		{Stream: "stderr", Text: "pedazo suelto"},
		{Time: deploy4At, Stream: "stdout", TaskID: "t4newnewnewn", Text: "larga "},
		{Stream: "stdout", Text: "fin"},
		{Time: deploy4At, Stream: "stdout", TaskID: "t3oldoldoldo", Text: "vieja larga "},
		{Stream: "stdout", Text: "fin"},
	}
	lines, _ := f.openAll(t, logsReq("api", "deploy", "current"))
	if want := []string{"api.1 larga fin", "api.1 nueva 1", "api.1 nueva 2"}; !slices.Equal(lines, want) {
		t.Fatalf("con deploy=current: %q, esperaba %q", lines, want)
	}
	lines, _ = f.openAll(t, logsReq("api"))
	if want := []string{"- pedazo suelto", "api.1 larga fin", "api.1 vieja larga fin"}; !slices.Equal(lines[:3], want) {
		t.Fatalf("sin deploy: %q, esperaba %q primero", lines, want)
	}
}

// Las versiones actuales son las de las tareas que Swarm quiere corriendo, y
// el log empieza en la primera tarea de esas versiones. Los reinicios de la
// versión actual salen todos; después de un rollback sale la versión a la
// que se volvió (también su tarea de antes del deploy que falló) y no la que
// falló. Sin tareas que Swarm quiere corriendo, o sin versiones, no filtra.
func TestAppLogsDeployCurrentChoice(t *testing.T) {
	one := uint64(1)
	type tl struct{ task, text string }
	for _, c := range []struct {
		name  string
		tasks []docker.Task
		logs  []tl
		lines []string
		opts  service.LogOptions
	}{
		{"reinicios de la actual", []docker.Task{
			{ID: "t2oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0, SpecHash: "spec-2"},
			{ID: "t3crashcrash", Slot: 1, State: "failed", DesiredState: "shutdown", CreatedAt: t0.Add(time.Minute), SpecHash: "spec-3"},
			{ID: "t3againagain", Slot: 1, State: "running", DesiredState: "running", CreatedAt: deploy4At, SpecHash: "spec-3"},
		}, []tl{{"t2oldoldoldo", "vieja"}, {"t3crashcrash", "antes del crash"}, {"t3againagain", "reiniciada"}},
			[]string{"api.1 antes del crash", "api.1 reiniciada"}, service.LogOptions{Tail: 200, Since: t0.Add(time.Minute)}},
		{"rollback: la versión a la que se volvió", []docker.Task{
			{ID: "t2backbackba", Slot: 1, State: "running", DesiredState: "running", CreatedAt: deploy4At.Add(time.Minute), SpecHash: "spec-2"},
			{ID: "t3failedfail", Slot: 1, State: "failed", DesiredState: "shutdown", CreatedAt: deploy4At, SpecHash: "spec-3"},
			{ID: "t2oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0, SpecHash: "spec-2"},
		}, []tl{{"t2oldoldoldo", "antes"}, {"t3failedfail", "falló"}, {"t2backbackba", "de vuelta"}},
			[]string{"api.1 antes", "api.1 de vuelta"}, service.LogOptions{Tail: 200, Since: t0}},
		{"nada corriendo: no filtra", []docker.Task{
			{ID: "t3oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0, SpecHash: "spec-3"},
			{ID: "t4newnewnewn", Slot: 1, State: "failed", DesiredState: "shutdown", CreatedAt: deploy4At, SpecHash: "spec-4"},
		}, []tl{{"t3oldoldoldo", "vieja"}, {"t4newnewnewn", "nueva"}, {"zzzzzzzzzzzz", "desconocida"}},
			[]string{"api.1 vieja", "api.1 nueva", "api.zzzzzzz desconocida"}, service.LogOptions{Tail: 200}},
		{"sin versiones: no filtra", []docker.Task{
			{ID: "t3oldoldoldo", Slot: 1, State: "shutdown", DesiredState: "shutdown", CreatedAt: t0},
			{ID: "t4newnewnewn", Slot: 1, State: "running", DesiredState: "running", CreatedAt: deploy4At},
		}, []tl{{"t3oldoldoldo", "vieja"}, {"t4newnewnewn", "nueva"}, {"zzzzzzzzzzzz", "desconocida"}},
			[]string{"api.1 vieja", "api.1 nueva", "api.zzzzzzz desconocida"}, service.LogOptions{Tail: 200}},
	} {
		f := newLogsFixture(t)
		f.docker.PutStackService(naming.Stack("auditfy", "staging", "api"), docker.Service{
			Name: apiService, Labels: naming.Labels("auditfy", "staging", "api", 4), Replicas: &one,
		}, c.tasks...)
		for i, l := range c.logs {
			f.docker.AppendServiceLogs(apiService, docker.LogLine{Time: deploy4At.Add(time.Duration(i+1) * time.Minute), Stream: "stdout", TaskID: l.task, Text: l.text})
		}
		lines, opts := f.openAll(t, logsReq("api", "deploy", "current"))
		if !slices.Equal(lines, c.lines) {
			t.Errorf("%s: %q, esperaba %q", c.name, lines, c.lines)
		}
		if !sameOptions(opts, c.opts) {
			t.Errorf("%s: %+v, esperaba %+v", c.name, opts, c.opts)
		}
	}
}
