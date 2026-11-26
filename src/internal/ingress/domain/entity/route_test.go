package entity

import (
	"errors"
	"slices"
	"testing"

	"github.com/CPU-commits/muelle/src/shared/domain/validate"
)

func TestValidatePathPrefix(t *testing.T) {
	for _, p := range []string{"/connections", "/api/v1/connections", "/webhooks", "/a", "/a-b_c.d/e~f", "/%40x"} {
		if err := ValidatePathPrefix("path_prefix", p); err != nil {
			t.Errorf("%q: %v, esperaba válido", p, err)
		}
	}
	for _, c := range []struct{ prefix, msg string }{
		{"", "tiene que empezar con /"},
		{"connections", "tiene que empezar con /"},
		{"/", "/ solo no es una regla: es el destino del dominio"},
		{"/a/", "no puede terminar con /"},
		{"/a//b", "no puede tener //"},
		{"//a", "no puede tener //"},
		{"/a/../b", "no puede tener segmentos . ni .."},
		{"/a/./b", "no puede tener segmentos . ni .."},
		{"/..", "no puede tener segmentos . ni .."},
		{"/a/.", "no puede tener segmentos . ni .."},
		{"/a?x", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a#x", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a*", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a{x}", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a}", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a b", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a\tb", "no puede tener ?, #, *, {, } ni espacios"},
		{"/a\nb", "no puede tener ?, #, *, {, } ni espacios"},
	} {
		err := ValidatePathPrefix("routes[0].path_prefix", c.prefix)
		ve, ok := errors.AsType[*validate.Error](err)
		if !ok || ve.Field != "routes[0].path_prefix" || ve.Message != c.msg {
			t.Errorf("%q: %v, esperaba routes[0].path_prefix: %s", c.prefix, err, c.msg)
		}
	}
}

// Las segmentaciones parecidas a . y .. son nombres comunes.
func TestValidatePathPrefixDotsInNames(t *testing.T) {
	for _, p := range []string{"/.well-known", "/a..b", "/a/...", "/v1.2"} {
		if err := ValidatePathPrefix("path_prefix", p); err != nil {
			t.Errorf("%q: %v, esperaba válido", p, err)
		}
	}
}

func TestSortRoutes(t *testing.T) {
	rs := []Route{{PathPrefix: "/webhooks"}, {PathPrefix: "/connections"}, {PathPrefix: "/api/v1/connections"}, {PathPrefix: "/api"}}
	SortByPrecedence(rs)
	var got []string
	for _, r := range rs {
		got = append(got, r.PathPrefix)
	}
	want := []string{"/api/v1/connections", "/connections", "/webhooks", "/api"}
	if !slices.Equal(got, want) {
		t.Fatalf("orden: %v, esperaba %v", got, want)
	}
}
