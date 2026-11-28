// Package gomaconfig knows the shape of Goma Gateway 1.x route and middleware
// configuration: which keys exist, which 0.x keys were removed and what
// replaced them. Admin stores route and middleware config as free-form JSON, so
// this package is what keeps that JSON acceptable to the gateway.
//
// The key schema in schema.json is generated from the gateway's own Go types by
// gen/generate.sh; regenerate it when targeting a new gateway release.
package gomaconfig

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

//go:embed schema.json
var schemaJSON []byte

// node is one level of the key schema. An object lists its Keys, a list
// describes its Items, and an Open node accepts any keys (a map or an
// interface in the gateway's types). A nil node is a scalar.
type node struct {
	Keys  map[string]*node `json:"keys"`
	Items *node            `json:"items"`
	Open  bool             `json:"open"`
}

type schemaFile struct {
	GatewayVersion string           `json:"gatewayVersion"`
	Route          *node            `json:"route"`
	Config         *node            `json:"config"`
	Middleware     *node            `json:"middleware"`
	Rules          map[string]*node `json:"rules"`
	Types          []string         `json:"types"`
}

var schema = mustLoadSchema()

func mustLoadSchema() schemaFile {
	var s schemaFile
	if err := json.Unmarshal(schemaJSON, &s); err != nil {
		panic(fmt.Sprintf("gomaconfig: invalid embedded schema.json: %v", err))
	}
	if s.Route == nil || s.Middleware == nil || s.Config == nil || len(s.Rules) == 0 {
		panic("gomaconfig: embedded schema.json is incomplete")
	}
	return s
}

// GatewayVersion is the Goma Gateway release the schema was generated from.
func GatewayVersion() string { return schema.GatewayVersion }

// MiddlewareTypes lists every built-in middleware type the gateway accepts,
// including aliases such as basic/basicAuth.
func MiddlewareTypes() []string {
	return append([]string(nil), schema.Types...)
}

// IsBuiltinType reports whether t is a middleware type the gateway implements
// itself. Any other type is looked up as a plugin.
func IsBuiltinType(t string) bool {
	_, ok := ruleSchema(t)
	return ok
}

// ruleSchema returns the rule schema for a type. rateLimit is also accepted in
// lower case by the gateway.
func ruleSchema(t string) (*node, bool) {
	if n, ok := schema.Rules[t]; ok {
		return n, true
	}
	if strings.EqualFold(t, "rateLimit") {
		return schema.Rules["rateLimit"], true
	}
	return nil, false
}

// unknownKeys walks value against n and reports every key the gateway would
// not recognise, as dotted paths under prefix. foldCase matches keys the way
// encoding/json does, which is how the gateway decodes middleware rules;
// routes are decoded from YAML and match exactly.
func unknownKeys(n *node, value any, prefix string, foldCase bool) []string {
	if n == nil || n.Open {
		return nil
	}
	var found []string
	if n.Items != nil {
		list, ok := asList(value)
		if !ok {
			return nil
		}
		for i, item := range list {
			found = append(found, unknownKeys(n.Items, item, fmt.Sprintf("%s[%d]", prefix, i), foldCase)...)
		}
		return found
	}
	if n.Keys == nil {
		return nil
	}
	m, ok := asMap(value)
	if !ok {
		// Scalars where an object is expected are left to the gateway's own
		// decoder; several types accept a string shorthand.
		return nil
	}
	for _, key := range sortedKeys(m) {
		child, known := lookupKey(n.Keys, key, foldCase)
		path := joinPath(prefix, key)
		if !known {
			found = append(found, path)
			continue
		}
		found = append(found, unknownKeys(child, m[key], path, foldCase)...)
	}
	return found
}

func lookupKey(keys map[string]*node, key string, foldCase bool) (*node, bool) {
	if n, ok := keys[key]; ok {
		return n, true
	}
	if foldCase {
		for k, n := range keys {
			if strings.EqualFold(k, key) {
				return n, true
			}
		}
	}
	return nil, false
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// asMap returns value as a string-keyed map. Config arrives from JSON, YAML
// and the database, so named map types (such as models.JSONB) are accepted
// too.
func asMap(value any) (map[string]any, bool) {
	switch m := value.(type) {
	case map[string]any:
		return m, true
	case nil:
		return nil, false
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return nil, false
	}
	out := make(map[string]any, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		out[iter.Key().String()] = iter.Value().Interface()
	}
	return out, true
}

func asList(value any) ([]any, bool) {
	switch l := value.(type) {
	case []any:
		return l, true
	case nil:
		return nil, false
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := range out {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}
