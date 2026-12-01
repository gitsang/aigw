package rules

import (
	"fmt"
	"sync"

	"cel.dev/cel-go/cel"
)

var env = mustEnv()

var programs sync.Map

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
