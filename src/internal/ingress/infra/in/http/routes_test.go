package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CPU-commits/muelle/src/cmd/http/httptestutil"
)

const routesPath = apiPath + "/domains/api.tudominio.cl/routes"

// expectBody comprueba el status y el cuerpo exacto (sin el salto de línea final).
func expectBody(t *testing.T, w *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	httptestutil.Expect(t, w, status)
	if got := strings.TrimSpace(w.Body.String()); got != want {
		t.Fatalf("cuerpo:\n%s\nesperaba\n%s", got, want)
	}
}

// GET y PUT {app}/domains/{hostname}/routes (contrato §3.2): PUT, solo con
// sesión, reemplaza todas las reglas y responde las nuevas por path_prefix;
// GET las lista, también con un token en su alcance.
func TestHTTPDomainRoutes(t *testing.T) {
	f := newDomainsFixture(t)
	f.create(t, "api.tudominio.cl")

	w := f.client.Do("GET", routesPath, nil, httptestutil.WithSession("s"))
	expectBody(t, w, http.StatusOK, `{"routes":[]}`)

	w = f.client.Do("PUT", routesPath, map[string]any{"routes": []map[string]any{
		{"path_prefix": "/webhooks", "app": "infra", "target_service": "worker", "target_port": 9000},
		{"path_prefix": "/connections", "app": "infra", "target_service": "extractor", "target_port": 8080},
	}}, httptestutil.WithSession("s"))
	two := `{"routes":[{"path_prefix":"/connections","app":"infra","target_service":"extractor","target_port":8080},` +
		`{"path_prefix":"/webhooks","app":"infra","target_service":"worker","target_port":9000}]}`
	expectBody(t, w, http.StatusOK, two)

	// Con un token del stage, GET lee; con uno de otro stage, out_of_scope.
	w = f.client.Do("GET", routesPath, nil, httptestutil.WithBearer("tok"))
	expectBody(t, w, http.StatusOK, two)
	w = f.client.Do("GET", routesPath, nil, httptestutil.WithBearer("otro"))
	httptestutil.Expect(t, w, http.StatusForbidden)
	if code := httptestutil.ErrorCode(t, w); code != "out_of_scope" {
		t.Fatalf("GET con un token de otro stage: %s", code)
	}

	// PUT con token: 403 token_not_allowed, y las reglas siguen.
	w = f.client.Do("PUT", routesPath, map[string]any{"routes": []any{}}, httptestutil.WithBearer("tok"))
	httptestutil.Expect(t, w, http.StatusForbidden)
	if code := httptestutil.ErrorCode(t, w); code != "token_not_allowed" {
		t.Fatalf("PUT con token: %s", code)
	}

	// PUT con sesión reemplaza todo.
	w = f.client.Do("PUT", routesPath, `{"routes":[{"path_prefix":"/api/v1","app":"api","target_service":"api","target_port":3001}]}`,
		httptestutil.WithSession("s"))
	one := `{"routes":[{"path_prefix":"/api/v1","app":"api","target_service":"api","target_port":3001}]}`
	expectBody(t, w, http.StatusOK, one)
	w = f.client.Do("GET", routesPath, nil, httptestutil.WithSession("s"))
	expectBody(t, w, http.StatusOK, one)

	// [] las borra todas.
	w = f.client.Do("PUT", routesPath, `{"routes":[]}`, httptestutil.WithSession("s"))
	expectBody(t, w, http.StatusOK, `{"routes":[]}`)
	w = f.client.Do("GET", routesPath, nil, httptestutil.WithSession("s"))
	expectBody(t, w, http.StatusOK, `{"routes":[]}`)
}

// Los errores, con el formato y los códigos de siempre: 422 invalid con el
// campo de la regla, 400 invalid_json y 404 not_found.
func TestHTTPDomainRoutesErrors(t *testing.T) {
	f := newDomainsFixture(t)
	f.create(t, "api.tudominio.cl")

	w := f.client.Do("PUT", routesPath, `{"routes":[{"path_prefix":"connections","app":"infra","target_service":"x","target_port":80}]}`,
		httptestutil.WithSession("s"))
	expectBody(t, w, http.StatusUnprocessableEntity,
		`{"error":{"code":"invalid","message":"routes[0].path_prefix: tiene que empezar con /"}}`)

	for _, c := range []struct{ body, msg string }{
		{`{"routes":null}`, "routes: es obligatorio: [] borra todas las reglas"},
		{`{}`, "routes: es obligatorio: [] borra todas las reglas"},
		{`{"routes":[{"path_prefix":"/a","app":"infra","target_service":"x","target_port":80},{"path_prefix":"/a","app":"infra","target_service":"x","target_port":80}]}`,
			"routes[1].path_prefix: está repetido"},
		{`{"routes":[{"path_prefix":"/a","app":"nada","target_service":"x","target_port":80}]}`,
			`routes[0].app: no hay una app "nada" en auditfy/staging`},
		{`{"routes":[{"path_prefix":"/a","app":"api","target_service":"web","target_port":80}]}`,
			`routes[0].target_service: en una app de formulario tiene que ser "api", el nombre de la app`},
		{`{"routes":[{"path_prefix":"/a","app":"infra","target_service":"x","target_port":0}]}`, "routes[0].target_port: "},
	} {
		expectError(t, f.client, "PUT", routesPath, c.body, 422, "invalid", c.msg)
	}
	expectError(t, f.client, "PUT", routesPath, `{"routes":[],"x":1}`, 400, "invalid_json", "")
	expectError(t, f.client, "PUT", routesPath, `{"routes":[{"path_prefix":"/a","app":"infra","target_service":"x","target_port":"80"}]}`,
		400, "invalid_json", "")
	expectError(t, f.client, "PUT", apiPath+"/domains/nada.tudominio.cl/routes", `{"routes":[]}`, 404, "not_found", "")
	expectError(t, f.client, "GET", apiPath+"/domains/nada.tudominio.cl/routes", nil, 404, "not_found", "")
	// El dominio es de api, no de infra.
	expectError(t, f.client, "GET", "/api/v1/projects/auditfy/stages/staging/apps/infra/domains/api.tudominio.cl/routes", nil, 404, "not_found", "")
}
