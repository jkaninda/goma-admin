package services

import (
	"sort"
	"testing"

	"github.com/jkaninda/goma-admin/internal/gomaconfig"
)

// The catalog the UI offers must match the types the targeted gateway
// release implements, so a new or removed type is caught on regeneration.
func TestMiddlewareCatalogMatchesGateway(t *testing.T) {
	var catalog []string
	for _, m := range middlewareTypes {
		catalog = append(catalog, m.Type)
		if m.AliasOf != "" && !gomaconfig.IsBuiltinType(m.AliasOf) {
			t.Errorf("%s is an alias of unknown type %s", m.Type, m.AliasOf)
		}
	}
	sort.Strings(catalog)
	gateway := gomaconfig.MiddlewareTypes()
	sort.Strings(gateway)
	if len(catalog) != len(gateway) {
		t.Fatalf("catalog has %d types, gateway %s has %d:\n catalog %v\n gateway %v",
			len(catalog), gomaconfig.GatewayVersion(), len(gateway), catalog, gateway)
	}
	for i := range catalog {
		if catalog[i] != gateway[i] {
			t.Fatalf("catalog %v\ngateway %v", catalog, gateway)
		}
	}
}
