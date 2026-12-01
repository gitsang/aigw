// Package rules compiles and evaluates routing rules written in CEL.
//
// A rule is a boolean expression over three string variables describing the
// inbound request: provider (the prefix before the first "/" of the requested
// model, empty when there is none), model (the remainder) and api_schema (the
// inbound protocol id, e.g. "chat.completions"). An empty expression matches
// every request.
package rules

import (
	"fmt"
	"sync"

	"cel.dev/cel-go/cel"
)

// env is the single routing environment: the three string variables and the
// standard CEL functions/macros. It is safe for concurrent use.
var env = mustEnv()

// programs caches compiled programs by expression for the request hot path.
// cel.Program is safe for concurrent evaluation.
var programs sync.Map // map[string]cel.Program

func mustEnv() *cel.Env {
	e, err := cel.NewEnv(
		cel.Variable("provider", cel.StringType),
		cel.Variable("model", cel.StringType),
		cel.Variable("api_schema", cel.StringType),
	)
	if err != nil {
		panic(fmt.Sprintf("rules: build CEL environment: %v", err))
	}
	return e
}

// Validate compiles expr for the routing environment. "" is valid (match all).
// The expression must evaluate to a bool; unknown identifiers and type errors
// are rejected here, before the rule is stored.
func Validate(expr string) error {
	if expr == "" {
		return nil
	}
	if _, ok := programs.Load(expr); ok {
		return nil
	}
	ast, issues := env.Compile(expr)
	if issues != nil && issues.Err() != nil {
		return fmt.Errorf("invalid rule: %w", issues.Err())
	}
	if !ast.OutputType().IsExactType(cel.BoolType) {
		return fmt.Errorf("invalid rule: expression must return a bool, got %s", ast.OutputType())
	}
	prog, err := env.Program(ast)
	if err != nil {
		return fmt.Errorf("invalid rule: %w", err)
	}
	programs.Store(expr, prog)
	return nil
}

// Match evaluates expr against the request variables. "" matches everything.
// A runtime evaluation error returns (false, err); callers treat that as a
// non-match and log it.
func Match(expr, provider, model, apiSchema string) (bool, error) {
	if expr == "" {
		return true, nil
	}
	prog, err := program(expr)
	if err != nil {
		return false, err
	}
	out, _, err := prog.Eval(map[string]any{
		"provider":   provider,
		"model":      model,
		"api_schema": apiSchema,
	})
	if err != nil {
		return false, err
	}
	v, ok := out.Value().(bool)
	if !ok {
		return false, fmt.Errorf("rule result is not a bool: %v", out.Value())
	}
	return v, nil
}

// program returns the cached compiled program for expr, compiling it on first
// use. Validate normally warms the cache when a routing is saved.
func program(expr string) (cel.Program, error) {
	if cached, ok := programs.Load(expr); ok {
		return cached.(cel.Program), nil
	}
	if err := Validate(expr); err != nil {
		return nil, err
	}
	cached, _ := programs.Load(expr)
	return cached.(cel.Program), nil
}
