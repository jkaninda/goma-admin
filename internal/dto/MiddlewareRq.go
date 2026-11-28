package dto

import "github.com/jkaninda/goma-admin/internal/models"

type CreateMiddlewareRq struct {
	Body struct {
		Name   string       `json:"name" required:"true" minLength:"2" description:"Middleware name" example:"rate-limit"`
		Type   string       `json:"type" required:"true" description:"Middleware type" example:"rateLimit"`
		Config models.JSONB `json:"config" required:"true" description:"Full Goma middleware configuration (paths, rule, etc.)"`
	} `json:"body"`
}

type UpdateMiddlewareRq struct {
	ID   int `param:"id" required:"true" description:"Middleware ID"`
	Body struct {
		Name   string       `json:"name" required:"true" minLength:"2" description:"Middleware name"`
		Type   string       `json:"type" required:"true" description:"Middleware type"`
		Config models.JSONB `json:"config" required:"true" description:"Full Goma middleware configuration"`
	} `json:"body"`
}

type MiddlewareByIDRq struct {
	ID int `param:"id" required:"true" description:"Middleware ID"`
}

type SearchMiddlewareRq struct {
	Query string `query:"q" required:"true" description:"Search query"`
}

type MiddlewareTypeInfo struct {
	Type        string `json:"type" description:"Middleware type key used in config"`
	Name        string `json:"name" description:"Human-readable name"`
	Description string `json:"description" description:"What this middleware does"`
	Category    string `json:"category" description:"Category: auth, security, traffic, transform, performance, observability"`
	AliasOf     string `json:"aliasOf,omitempty" description:"Canonical type when this is an alias the gateway also accepts"`
}
