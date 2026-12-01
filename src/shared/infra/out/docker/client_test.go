package docker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/pkg/authconfig"
	"github.com/moby/moby/api/types/swarm"

	"github.com/CPU-commits/muelle/src/shared/domain/entity"
)

// fakeAPI es un daemon de Docker de mentira por HTTP: responde lo que diga
// routes ("MÉTODO /ruta" sin la versión) y guarda las peticiones.
type fakeAPI struct {
	mu       sync.Mutex
	requests []*http.Request
	routes   map[string]func(w http.ResponseWriter, r *http.Request)
}

var versionPrefix = regexp.MustCompile(`^/v[0-9.]+`)

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := versionPrefix.ReplaceAllString(r.URL.Path, "")
	if path == "/_ping" {
		w.Header().Set("Api-Version", "1.55")
		w.Write([]byte("OK"))
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, r.Clone(context.Background()))
	f.mu.Unlock()
	if h, ok := f.routes[r.Method+" "+path]; ok {
		h(w, r)
		return
	}
	apiError(w, http.StatusNotImplemented, "ruta no simulada: "+r.Method+" "+path)
}

func (f *fakeAPI) last(t *testing.T) *http.Request {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("no llegó ninguna petición")
	}
	return f.requests[len(f.requests)-1]
}

func apiError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"message": msg})
}

func apiJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func newFakeAPIClient(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) (*Client, *fakeAPI) {
	t.Helper()
	f := &fakeAPI{routes: routes}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := New(Options{Host: "tcp://" + strings.TrimPrefix(srv.URL, "http://")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, f
}

func TestDistributionDigestSendsRegistryAuth(t *testing.T) {
	const digest = "sha256:" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
	c, f := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /distribution/ghcr.io/x/api:sha-1/json": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, map[string]any{"Descriptor": map[string]any{
				"mediaType": "application/vnd.oci.image.index.v1+json", "digest": digest, "size": 1,
			}})
		},
	})
	got, err := c.DistributionDigest(context.Background(), "ghcr.io/x/api:sha-1",
		&RegistryAuth{Host: "ghcr.io", Username: "bot", Password: "s3cr3t"})
	if err != nil {
		t.Fatal(err)
	}
	if got != digest {
		t.Fatalf("digest = %q", got)
	}
	ac, err := authconfig.Decode(f.last(t).Header.Get("X-Registry-Auth"))
	if err != nil || ac.Username != "bot" || ac.Password != "s3cr3t" || ac.ServerAddress != "ghcr.io" {
		t.Fatalf("X-Registry-Auth = %+v (%v)", ac, err)
	}

	// Anónimo: sin credenciales en el header.
	if _, err := c.DistributionDigest(context.Background(), "ghcr.io/x/api:sha-1", nil); err != nil {
		t.Fatal(err)
	}
	if h := f.last(t).Header.Get("X-Registry-Auth"); h != "" {
		if ac, _ := authconfig.Decode(h); ac != nil && (ac.Username != "" || ac.Password != "") {
			t.Fatalf("anónimo mandó credenciales: %+v", ac)
		}
	}
}

func TestErrorMapping(t *testing.T) {
	c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /distribution/ghcr.io/x/no:1/json": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusNotFound, "manifest unknown")
		},
		"GET /distribution/ghcr.io/x/privada:1/json": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusUnauthorized, "unauthorized")
		},
		"POST /networks/create": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusConflict, "network with name auditfy_staging already exists")
		},
		"DELETE /networks/auditfy_staging": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusForbidden, "error while removing network: network auditfy_staging has active endpoints")
		},
		// Una red overlay attachable con un contenedor conectado tiene una tarea de Swarm: el daemon responde 400.
		"DELETE /networks/auditfy_production": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusBadRequest, "rpc error: code = FailedPrecondition desc = network naidvm70mi5cd0a271hnzv0rw is in use by task derwfmwgprla2fdbq980fqug9")
		},
		// Justo después de borrarla, el nodo todavía la conoce por nombre y el cluster ya no.
		"DELETE /networks/recien_borrada": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusInternalServerError, "network rrko0zuejk03zm9yn937txnfm not found")
		},
		// En una overlay, desconectar dos veces es un 500 con este texto.
		"POST /networks/auditfy_production/disconnect": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusInternalServerError, "container aa22cfaa5766 is not connected to network auditfy_production")
		},
		"DELETE /networks/mala": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusBadRequest, "invalid network name")
		},
		"POST /networks/auditfy_staging/connect": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusForbidden, "endpoint with name muelle-caddy already exists in network auditfy_staging")
		},
		"POST /networks/auditfy_staging/disconnect": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusForbidden, "container muelle-caddy is not connected to network auditfy_staging")
		},
		"GET /containers/muelle-caddy/json": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusNotFound, "No such container: muelle-caddy")
		},
		"GET /info": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusInternalServerError, "algo raro")
		},
	})
	ctx := context.Background()
	_, err := c.DistributionDigest(ctx, "ghcr.io/x/no:1", nil)
	check(t, "imagen inexistente", err, ErrNotFound)
	_, err = c.DistributionDigest(ctx, "ghcr.io/x/privada:1", nil)
	check(t, "imagen sin permiso", err, ErrDenied)
	_, err = c.CreateNetwork(ctx, NetworkSpec{Name: "auditfy_staging", Driver: "overlay"})
	check(t, "red repetida", err, ErrConflict)
	check(t, "red en uso", c.RemoveNetwork(ctx, "auditfy_staging"), ErrConflict)
	check(t, "red de swarm en uso por una tarea", c.RemoveNetwork(ctx, "auditfy_production"), ErrConflict)
	check(t, "red recién borrada", c.RemoveNetwork(ctx, "recien_borrada"), ErrNotFound)
	check(t, "overlay: no conectado", c.DisconnectNetwork(ctx, "auditfy_production", "muelle-caddy"), ErrNotFound)
	if err := c.RemoveNetwork(ctx, "mala"); err == nil || errors.Is(err, ErrConflict) {
		t.Errorf("un 400 que no es \"en uso\" no es ErrConflict: %v", err)
	}
	check(t, "ya conectado", c.ConnectNetwork(ctx, "auditfy_staging", "muelle-caddy", nil), ErrConflict)
	check(t, "no conectado", c.DisconnectNetwork(ctx, "auditfy_staging", "muelle-caddy"), ErrNotFound)
	_, err = c.InspectContainer(ctx, "muelle-caddy")
	check(t, "contenedor inexistente", err, ErrNotFound)

	// Un error que no es de ninguno de los tipos no se marca como tal.
	_, err = c.Info(ctx)
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error interno del daemon: %v", err)
	}
}

func check(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, esperaba %v", what, err, want)
	}
}

// Sin daemon, todo da ErrUnavailable, que es el error compartido que cmd/http
// responde con 503.
func TestUnavailable(t *testing.T) {
	c, err := New(Options{Host: "unix://" + t.TempDir() + "/no-hay-docker.sock"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	err = c.Ping(context.Background())
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, entity.ErrDockerUnavailable) {
		t.Fatalf("Ping sin daemon: %v", err)
	}
	if _, err := c.ListServices(context.Background(), nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("ListServices sin daemon: %v", err)
	}
}

func TestListServicesFiltersByLabel(t *testing.T) {
	c, f := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /services": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, []map[string]any{{
				"ID": "s1",
				"Spec": map[string]any{
					"Name":   "auditfy_staging_api_api",
					"Labels": map[string]string{"muelle.app": "api"},
					"Mode":   map[string]any{"Replicated": map[string]any{"Replicas": 2}},
					"TaskTemplate": map[string]any{
						"ContainerSpec": map[string]any{
							"Image":       "ghcr.io/x/api@sha256:abc",
							"Healthcheck": map[string]any{"Test": []string{"CMD", "wget", "-q"}},
						},
						"Resources": map[string]any{"Limits": map[string]any{"MemoryBytes": 512 << 20, "NanoCPUs": 1500000000}},
					},
				},
				"ServiceStatus": map[string]any{"RunningTasks": 1, "DesiredTasks": 2},
				"UpdateStatus":  map[string]any{"State": "rollback_completed", "Message": "rollback completed"},
			}})
		},
	})
	got, err := c.ListServices(context.Background(), map[string]string{"muelle.app": "api", "muelle.stage": "staging"})
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(f.last(t).URL.RawQuery)
	var filters map[string]map[string]bool
	if err := json.Unmarshal([]byte(q.Get("filters")), &filters); err != nil {
		t.Fatalf("filters=%q: %v", q.Get("filters"), err)
	}
	if !filters["label"]["muelle.app=api"] || !filters["label"]["muelle.stage=staging"] || q.Get("status") != "true" {
		t.Fatalf("query: %v", q)
	}
	if len(got) != 1 {
		t.Fatalf("servicios: %+v", got)
	}
	s := got[0]
	if s.Name != "auditfy_staging_api_api" || s.Replicas == nil || *s.Replicas != 2 || s.RunningTasks != 1 || s.DesiredTasks != 2 ||
		!s.HasHealthcheck || s.Image != "ghcr.io/x/api@sha256:abc" || s.Update == nil || s.Update.State != UpdateRollbackCompleted ||
		s.MemoryLimitBytes != 512<<20 || s.NanoCPUs != 1500000000 {
		t.Fatalf("servicio: %+v (update %+v)", s, s.Update)
	}
}

// Docker filtra las tareas por las etiquetas de la tarea, no las del servicio:
// ListTasks con Labels busca primero los servicios con esas etiquetas.
func TestListTasksFiltersByServiceLabels(t *testing.T) {
	c, f := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /services": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, []map[string]any{
				{"ID": "s1", "Spec": map[string]any{"Name": "auditfy_staging_api_api", "Labels": map[string]string{"muelle.app": "api"}}},
				{"ID": "s2", "Spec": map[string]any{"Name": "auditfy_staging_api_worker", "Labels": map[string]string{"muelle.app": "api"}}},
			})
		},
		"GET /tasks": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, []map[string]any{
				{"ID": "t1", "ServiceID": "s1", "Slot": 1, "DesiredState": "running", "CreatedAt": "2026-10-12T10:00:00Z",
					"Status": map[string]any{"State": "running", "ContainerStatus": map[string]any{"ContainerID": "c1"}},
					"Spec":   map[string]any{"ContainerSpec": map[string]any{"Image": "ghcr.io/x/api@sha256:abc"}}},
				{"ID": "t2", "ServiceID": "s2", "Slot": 1, "DesiredState": "running", "CreatedAt": "2026-10-12T11:00:00Z",
					"Status": map[string]any{"State": "failed", "Err": "task: non-zero exit (1)"}},
				// Una tarea de otro servicio que el daemon no debió devolver no pasa.
				{"ID": "t3", "ServiceID": "otro", "DesiredState": "running", "Status": map[string]any{"State": "running"}},
			})
		},
	})
	got, err := c.ListTasks(context.Background(), TaskFilter{Labels: map[string]string{"muelle.app": "api"}, DesiredState: TaskRunning})
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(f.last(t).URL.RawQuery)
	var filters map[string]map[string]bool
	if err := json.Unmarshal([]byte(q.Get("filters")), &filters); err != nil {
		t.Fatalf("filters=%q: %v", q.Get("filters"), err)
	}
	if !filters["service"]["s1"] || !filters["service"]["s2"] || !filters["desired-state"]["running"] || len(filters["label"]) != 0 {
		t.Fatalf("filtros de /tasks: %v", filters)
	}
	if len(got) != 2 || got[0].ID != "t2" || got[0].Err != "task: non-zero exit (1)" || got[1].ContainerID != "c1" {
		t.Fatalf("tareas (de la más nueva a la más vieja): %+v", got)
	}
	if got[1].Image != "ghcr.io/x/api@sha256:abc" || len(got[1].SpecHash) != 64 || got[0].SpecHash == "" || got[0].SpecHash == got[1].SpecHash {
		t.Fatalf("la imagen y el hash del spec: %+v", got)
	}

	// Sin servicios con esas etiquetas no hay tareas, y no se lista todo.
	c2, f2 := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /services": func(w http.ResponseWriter, r *http.Request) { apiJSON(w, []any{}) },
	})
	got, err = c2.ListTasks(context.Background(), TaskFilter{Labels: map[string]string{"muelle.app": "nada"}})
	if err != nil || len(got) != 0 {
		t.Fatalf("sin servicios: %+v %v", got, err)
	}
	if r := f2.last(t); !strings.HasSuffix(r.URL.Path, "/services") {
		t.Fatalf("no debió pedir /tasks: %s", r.URL.Path)
	}
}

// El SpecHash de una tarea es el sha256 (hex) del JSON de su spec: las tareas
// de un deploy lo comparten, también los reinicios; un deploy que cambia el
// contenedor da tareas con otro. Un spec vacío también tiene hash.
func TestToTaskSpecHash(t *testing.T) {
	spec := func(image string) swarm.TaskSpec {
		return swarm.TaskSpec{ContainerSpec: &swarm.ContainerSpec{
			Image: image, Env: []string{"A=1"}, Labels: map[string]string{"b": "2", "a": "1", "c": "3"},
		}}
	}
	first := toTask(swarm.Task{ID: "t1", Slot: 1, Spec: spec("x:1")})
	restart := toTask(swarm.Task{ID: "t2", Slot: 1, Spec: spec("x:1"), Status: swarm.TaskStatus{State: swarm.TaskStateRunning}})
	other := toTask(swarm.Task{ID: "t3", Slot: 1, Spec: spec("x:2")})
	raw, _ := json.Marshal(spec("x:1"))
	sum := sha256.Sum256(raw)
	if first.SpecHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash: %q, esperaba el sha256 del JSON del spec", first.SpecHash)
	}
	if restart.SpecHash != first.SpecHash {
		t.Fatalf("el mismo spec dio otro hash: %q y %q", first.SpecHash, restart.SpecHash)
	}
	if other.SpecHash == first.SpecHash {
		t.Fatalf("otra imagen dio el mismo hash: %q", other.SpecHash)
	}
	if empty := toTask(swarm.Task{ID: "t4"}); len(empty.SpecHash) != 64 || empty.SpecHash != toTask(swarm.Task{ID: "t5"}).SpecHash {
		t.Fatalf("spec vacío: %q", empty.SpecHash)
	}
}

// Un nodo que no es manager (o sin Swarm) responde 503: para muelle es lo
// mismo que Docker caído (§13).
func TestSwarmNotActiveIsUnavailable(t *testing.T) {
	c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /services": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusServiceUnavailable, "This node is not a swarm manager. Use \"docker swarm init\" or \"docker swarm join\" to connect this node to swarm and try again.")
		},
	})
	_, err := c.ListServices(context.Background(), nil)
	check(t, "sin swarm", err, ErrUnavailable)
}

// InspectImage mira el nodo local, no el registry: ingress lo usa para saber
// si tiene que bajar la imagen de muelle-caddy antes de crearlo.
func TestInspectImage(t *testing.T) {
	c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /images/ghcr.io/cpu-commits/muelle-caddy:v1/json": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, map[string]any{
				"Id":          "sha256:111",
				"RepoTags":    []string{"ghcr.io/cpu-commits/muelle-caddy:v1"},
				"RepoDigests": []string{"ghcr.io/cpu-commits/muelle-caddy@sha256:222"},
			})
		},
		"GET /images/ghcr.io/cpu-commits/muelle-caddy:v2/json": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusNotFound, "No such image: ghcr.io/cpu-commits/muelle-caddy:v2")
		},
	})
	img, err := c.InspectImage(context.Background(), "ghcr.io/cpu-commits/muelle-caddy:v1")
	if err != nil {
		t.Fatal(err)
	}
	if img.ID != "sha256:111" || len(img.RepoTags) != 1 || img.RepoDigests[0] != "ghcr.io/cpu-commits/muelle-caddy@sha256:222" {
		t.Fatalf("imagen: %+v", img)
	}
	_, err = c.InspectImage(context.Background(), "ghcr.io/cpu-commits/muelle-caddy:v2")
	check(t, "imagen que no está en el nodo", err, ErrNotFound)
}

// Un puerto del host ocupado al arrancar un contenedor (muelle-caddy, o la
// prueba de puertos de install) es ErrPortInUse: el daemon responde 500 y
// solo el texto lo distingue, sea otro contenedor o un proceso del host.
func TestStartContainerPortInUse(t *testing.T) {
	for _, msg := range []string{
		"driver failed programming external connectivity on endpoint muelle-caddy (abc): Bind for 0.0.0.0:80 failed: port is already allocated",
		"failed to set up container networking: driver failed programming external connectivity on endpoint muelle-caddy (abc): failed to bind host port for 0.0.0.0:443:172.17.0.2:443/tcp: address already in use",
	} {
		c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
			"POST /containers/muelle-caddy/start": func(w http.ResponseWriter, r *http.Request) {
				apiError(w, http.StatusInternalServerError, msg)
			},
		})
		err := c.StartContainer(context.Background(), "muelle-caddy")
		if !errors.Is(err, ErrPortInUse) {
			t.Fatalf("%q: %v, esperaba ErrPortInUse", msg, err)
		}
	}
	c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"POST /containers/muelle-caddy/start": func(w http.ResponseWriter, r *http.Request) {
			apiError(w, http.StatusInternalServerError, "otro error")
		},
	})
	if err := c.StartContainer(context.Background(), "muelle-caddy"); err == nil || errors.Is(err, ErrPortInUse) {
		t.Fatalf("otro error: %v", err)
	}
}

// Ports son los que se pidieron al crear el contenedor (HostConfig) y
// PublishedPorts los que Docker publica de verdad mientras corre
// (NetworkSettings.Ports): un contenedor rearrancado tras ErrPortInUse corre
// sin publicarlos, y así se nota.
func TestInspectContainerPorts(t *testing.T) {
	c, _ := newFakeAPIClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /containers/muelle-caddy/json": func(w http.ResponseWriter, r *http.Request) {
			apiJSON(w, map[string]any{
				"Id": "abc", "Name": "/muelle-caddy",
				"Config": map[string]any{"Image": "caddy:x"},
				"State":  map[string]any{"Status": "running", "Running": true},
				"HostConfig": map[string]any{"PortBindings": map[string]any{
					"80/tcp":  []map[string]string{{"HostPort": "80"}},
					"443/tcp": []map[string]string{{"HostPort": "443"}},
				}},
				"NetworkSettings": map[string]any{"Ports": map[string]any{
					"80/tcp":   []map[string]string{{"HostIp": "0.0.0.0", "HostPort": "80"}, {"HostIp": "::", "HostPort": "80"}},
					"443/tcp":  nil,
					"2019/tcp": nil,
				}},
			})
		},
	})
	got, err := c.InspectContainer(context.Background(), "muelle-caddy")
	if err != nil {
		t.Fatal(err)
	}
	wantPorts := []PortBinding{{HostPort: 80, ContainerPort: 80, Protocol: "tcp"}, {HostPort: 443, ContainerPort: 443, Protocol: "tcp"}}
	wantPublished := []PortBinding{
		{HostIP: "0.0.0.0", HostPort: 80, ContainerPort: 80, Protocol: "tcp"},
		{HostIP: "::", HostPort: 80, ContainerPort: 80, Protocol: "tcp"},
	}
	if !reflect.DeepEqual(got.Ports, wantPorts) || !reflect.DeepEqual(got.PublishedPorts, wantPublished) {
		t.Fatalf("Ports %+v\nPublishedPorts %+v", got.Ports, got.PublishedPorts)
	}
}
