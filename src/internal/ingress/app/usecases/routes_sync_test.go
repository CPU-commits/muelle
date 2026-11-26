package usecases

import (
	"strings"
	"testing"

	"github.com/CPU-commits/muelle/src/internal/ingress/app/dto"
)

// Un PUT que cambia las reglas manda a Caddy una configuración que las trae
// (contrato §3.2): el matcher de host y path, antes de la ruta del host, al
// upstream de la app de destino. Con [] vuelve a la de antes.
func TestReplaceDomainRoutesLoadsCaddy(t *testing.T) {
	f, _ := newRoutesUCFixture(t)
	f.syncer.Sync(t.Context(), true)
	before := f.lastLoad(t)
	f.replaceRoutes(t, []dto.RouteInput{{PathPrefix: "/connections", App: "infra", TargetService: "extractor", TargetPort: 8080}})
	load := f.lastLoad(t)
	rule := `{"match":[{"host":["` + dnsHost + `"],"path":["/connections","/connections/*"]}],` +
		`"handle":[{"handler":"reverse_proxy","upstreams":[{"dial":"auditfy_staging_infra_extractor:8080"}]}],"terminal":true}`
	catchAll := `{"match":[{"host":["` + dnsHost + `"]}],"handle":[{"handler":"reverse_proxy","upstreams":[{"dial":"auditfy_staging_api_api:3000"}]}],"terminal":true}`
	if !strings.Contains(load, rule+","+catchAll) {
		t.Fatalf("POST /load sin la regla antes del catch-all:\n%s", load)
	}
	f.replaceRoutes(t, []dto.RouteInput{})
	if got := f.lastLoad(t); got != before {
		t.Fatalf("sin reglas, la configuración no es la de antes:\n%s\n%s", got, before)
	}
}
