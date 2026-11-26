package service

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/CPU-commits/muelle/src/internal/ingress/domain/entity"
	shared "github.com/CPU-commits/muelle/src/shared/domain/entity"
	"github.com/CPU-commits/muelle/src/shared/domain/naming"
)

// Route es la ruta de un dominio: hostname → upstream por la red del stage.
type Route struct {
	Hostname, Upstream string
	TLS                entity.TLSMode
	// OriginCA es el certificado de Cloudflare Origin CA con que se sirve el
	// host (contrato §3.7); nil: el de ACME, según TLS.
	OriginCA *OriginPEM
	// Paths son las reglas de ruta del dominio, en el orden en que se
	// prueban (entity.SortByPrecedence: el prefijo más largo primero); lo que
	// no coincide con ninguna va a Upstream. nil sin reglas.
	Paths []PathRoute
}

// PathRoute es una regla de ruta: lo que pide Prefix, o algo debajo de
// Prefix/, va a Upstream con la ruta completa.
type PathRoute struct {
	Prefix, Upstream string
}

// PanelRoute es la ruta del panel (contrato §3.4).
type PanelRoute struct {
	Hostname, Upstream string
	AllowedCIDRs       []string // [] = cualquiera; nunca nil
	TLS                entity.TLSMode
	// OriginCA es el certificado de Origin CA del panel, como en Route.
	OriginCA *OriginPEM
}

// ProxyConfig es la configuración completa de Caddy como datos (D1 del plan
// de la Fase 3): qué host va a qué upstream, con qué TLS, y las IPs del
// panel. El JSON de Caddy lo arma el adaptador (caddy.Render). El token y
// las claves de Origin CA van en claro: String, GoString, LogValue y
// MarshalJSON los ocultan, como en shared.ProxySettings (las claves, con los
// métodos de OriginPEM).
type ProxyConfig struct {
	Panel           *PanelRoute // nil sin panel_domain
	Routes          []Route     // por hostname; nunca nil
	ACMEEmail       string
	CloudflareToken string
	InternalCA      bool // solo integración: la CA interna de Caddy en vez de ACME
}

// BuildProxyConfig arma la configuración desde los ajustes, la zona del panel
// (panel_cf_zone_id, "" si no cae en una zona visible), los dominios, sus
// reglas de ruta (por id de dominio; nil sin reglas), las apps (por id) y lo
// de Origin CA (los active con su clave, lo observado y la hora). Es pura
// (contrato §3.4 y §8 del spec), y se llama solo con el proxy habilitado:
//   - el panel va a muelle_muelle:8080, con cloudflare si hay token y zona;
//   - cada dominio va a <proyecto>_<stage>_<app>_<servicio>:<puerto>, en
//     cualquier estado (DNS-01 puede emitir igual);
//   - sin token, todo va por http, aunque el dominio diga cloudflare;
//   - se saltan el dominio cuyo hostname es el del panel (la ruta del panel
//     gana) y el que no tiene su app en apps;
//   - las reglas de ruta de cada dominio van en Paths, ordenadas con
//     entity.SortByPrecedence, cada una a <proyecto>_<stage>_<app>_<servicio>:<puerto>
//     de su app; se salta la regla cuya app no está en apps o no es del
//     proyecto y el stage del dominio (Caddy no comparte red con otro stage);
//   - con los certificados de Cloudflare en uso (OriginOn), un host que se
//     sirve con Origin CA (OriginServes, la regla de la API) lleva su
//     certificado en OriginCA (contrato §3.7).
func BuildProxyConfig(p shared.ProxySettings, panelZoneID string, domains []entity.Domain, routes map[int64][]entity.Route,
	apps map[int64]App, internalCA bool, origin OriginInputs) ProxyConfig {
	cfg := ProxyConfig{
		Routes:          []Route{},
		ACMEEmail:       p.ACMEEmail,
		CloudflareToken: p.CloudflareToken,
		InternalCA:      internalCA,
	}
	hasToken := p.CloudflareToken != ""
	on := OriginOn(p, true)
	pemFor := func(t OriginTarget) *OriginPEM {
		if !on {
			return nil
		}
		c, ok := origin.Certs[t.Hostname]
		if !ok || !OriginServes(t, origin.Hosts[t.Hostname], &c, origin.Now) {
			return nil
		}
		return &OriginPEM{CertPEM: c.CertPEM, KeyPEM: c.KeyPEM}
	}
	if p.PanelDomain != "" {
		tls := entity.TLSHTTP
		if hasToken && panelZoneID != "" {
			tls = entity.TLSCloudflare
		}
		cidrs := slices.Clone(p.PanelAllowedCIDRs)
		if cidrs == nil {
			cidrs = []string{}
		}
		cfg.Panel = &PanelRoute{
			Hostname:     p.PanelDomain,
			Upstream:     naming.Upstream(naming.MuelleService, naming.MuellePort),
			AllowedCIDRs: cidrs,
			TLS:          tls,
			OriginCA:     pemFor(PanelOriginTarget(p.PanelDomain, panelZoneID)),
		}
	}
	for _, d := range domains {
		if p.PanelDomain != "" && strings.EqualFold(d.Hostname, p.PanelDomain) {
			continue
		}
		app, ok := apps[d.AppID]
		if !ok {
			continue
		}
		tls := d.TLSMode
		if !hasToken || tls != entity.TLSCloudflare {
			tls = entity.TLSHTTP
		}
		cfg.Routes = append(cfg.Routes, Route{
			Hostname: d.Hostname,
			Upstream: naming.Upstream(naming.Service(app.Project, app.Stage, app.Slug, d.TargetService), d.TargetPort),
			TLS:      tls,
			OriginCA: pemFor(DomainOriginTarget(d)),
			Paths:    pathRoutes(app, routes[d.ID], apps),
		})
	}
	slices.SortStableFunc(cfg.Routes, func(a, b Route) int { return cmp.Compare(a.Hostname, b.Hostname) })
	return cfg
}

// pathRoutes son las reglas rs de un dominio de app, en el orden de
// entity.SortByPrecedence, sin las de una app que no está en apps o no es
// del proyecto y el stage de app; nil si no queda ninguna. No reordena rs.
func pathRoutes(app App, rs []entity.Route, apps map[int64]App) []PathRoute {
	rs = slices.Clone(rs)
	entity.SortByPrecedence(rs)
	var out []PathRoute
	for _, r := range rs {
		target, ok := apps[r.AppID]
		if !ok || target.Project != app.Project || target.Stage != app.Stage {
			continue
		}
		out = append(out, PathRoute{
			Prefix:   r.PathPrefix,
			Upstream: naming.Upstream(naming.Service(target.Project, target.Stage, target.Slug, r.TargetService), r.TargetPort),
		})
	}
	return out
}

// redacted es c con el token como "***" (si hay).
func (c ProxyConfig) redacted() ProxyConfig {
	if c.CloudflareToken != "" {
		c.CloudflareToken = "***"
	}
	return c
}

// plainProxyConfig es ProxyConfig sin métodos: MarshalJSON lo usa para no
// volver a llamarse.
type plainProxyConfig ProxyConfig

// String oculta el token. Muestra el panel por valor (un %+v de un puntero
// solo daría su dirección).
func (c ProxyConfig) String() string {
	r := c.redacted()
	panel := "<nil>"
	if r.Panel != nil {
		panel = fmt.Sprintf("%+v", *r.Panel)
	}
	return fmt.Sprintf("{Panel:%s Routes:%+v ACMEEmail:%s CloudflareToken:%s InternalCA:%t}",
		panel, r.Routes, r.ACMEEmail, r.CloudflareToken, r.InternalCA)
}

// GoString es String para %#v.
func (c ProxyConfig) GoString() string { return c.String() }

// LogValue es String para slog: el JSONHandler serializaría el struct.
func (c ProxyConfig) LogValue() slog.Value { return slog.StringValue(c.String()) }

// MarshalJSON es el struct con el token como "***", para un ProxyConfig
// dentro de otro valor que se serializa. Lo que se manda a Caddy no sale de
// acá: lo arma caddy.Render.
func (c ProxyConfig) MarshalJSON() ([]byte, error) {
	return json.Marshal(plainProxyConfig(c.redacted()))
}
