package fit

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// DepthForm is the depth a client asks for: quick when left out.
type DepthForm struct {
	Depth string `json:"depth"`
}

func (f *DepthForm) Rules() validation.Rules {
	return validation.For(f, DepthRule(&f.Depth))
}

// DepthRule checks a form's depth field.
func DepthRule(depth *string) rule.FieldRules {
	return rule.Field(depth, rule.In(string(Quick), string(Full)))
}

// DepthOf is the depth a checked field asks for.
func DepthOf(depth string) Depth {
	if depth == string(Full) {
		return Full
	}
	return Quick
}
