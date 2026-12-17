// Package logfilter compiles the CEL expression entered in the Request logs
// search box into a parameterized PostgreSQL WHERE fragment over request_logs.
//
// The CEL environment mirrors internal/rules (same cel-go engine, same
// checked-AST flow) but is typed over the request_logs columns instead of
// routing variables. Compilation and translation happen before any SQL runs:
// expressions that do not type-check as bool, or that use operators which
// cannot be pushed down to PostgreSQL, are rejected with an error so the admin
// handler can answer HTTP 400 instead of silently ignoring the filter.
//
// Every literal in the expression becomes a bind parameter; no user-supplied
// text is ever interpolated into SQL. Placeholders start at $1 and the
// returned Args slice is in placeholder order, so callers must merge them into
// their argument list before appending any other filter arguments.
//
// Supported:
//   - field ==, !=, <, <=, >, >= literal or field (numbers, strings, bools,
//     timestamps via timestamp("..."))
//   - &&, ||, !
//   - string methods contains, startsWith, endsWith, matches (RE2 in CEL vs
//     POSIX ERE in PostgreSQL; simple patterns agree, inline flags such as
//     (?i) do not)
//   - field in [literal, ...] (string or numeric lists)
//   - size(field) / field.size() for string fields (char_length)
//   - a bare bool field (stream, fallback) as a condition
//
// Unsupported (rejected with an error): arithmetic, concatenation, macros
// such as exists()/filter(), ternary ?:, map membership, comparing computed
// expressions, and non-literal arguments to string methods or in lists.
// has() is rejected by the CEL compiler itself because every field is a
// top-level variable backed by a NOT NULL column, so presence tests do not
// apply.
package logfilter

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"cel.dev/cel-go/cel"
	celast "cel.dev/cel-go/common/ast"
)

type kind int

const (
	kindString kind = iota
	kindInt
	kindDouble
	kindBool
	kindTimestamp
)

type field struct {
	column string
	kind   kind
}

// fields maps the CEL variable names exposed by the logs environment to the
// request_logs columns. Keep this in sync with the aigw-logs environment in
// internal/lsp/lsp.go.
var fields = map[string]field{
	"model":             {column: "model", kind: kindString},
	"upstream_model":    {column: "upstream_model", kind: kindString},
	"provider":          {column: "provider_name", kind: kindString},
	"routing":           {column: "routing_name", kind: kindString},
	"api_key":           {column: "api_key_name", kind: kindString},
	"provider_id":       {column: "provider_id::text", kind: kindString},
	"routing_id":        {column: "routing_id::text", kind: kindString},
	"api_key_id":        {column: "api_key_id::text", kind: kindString},
	"api_schema":        {column: "api_schema", kind: kindString},
	"request_id":        {column: "request_id", kind: kindString},
	"client_ip":         {column: "client_ip", kind: kindString},
	"error":             {column: "error", kind: kindString},
	"status":            {column: "status_code", kind: kindInt},
	"stream":            {column: "stream", kind: kindBool},
	"fallback":          {column: "fallback_used", kind: kindBool},
	"latency_ms":        {column: "latency_ms", kind: kindInt},
	"ttft_ms":           {column: "ttft_ms", kind: kindInt},
	"prompt_tokens":     {column: "prompt_tokens", kind: kindInt},
	"completion_tokens": {column: "completion_tokens", kind: kindInt},
	"cache_read_tokens": {column: "cache_read_tokens", kind: kindInt},
	"total_tokens":      {column: "total_tokens", kind: kindInt},
	"attempt_count":     {column: "attempt_count", kind: kindInt},
	"audio_seconds":     {column: "audio_seconds::float8", kind: kindDouble},
	"audio_characters":  {column: "audio_characters", kind: kindInt},
	"cost":              {column: "cost::float8", kind: kindDouble},
	"time":              {column: "created_at", kind: kindTimestamp},
}

var env = mustEnv()

func mustEnv() *cel.Env {
	opts := []cel.EnvOption{
		// Let cost (double) be compared with plain integer literals such as
		// cost > 1; equals still requires matching numeric types.
		cel.CrossTypeNumericComparisons(true),
	}
	for name, f := range fields {
		var t *cel.Type
		switch f.kind {
		case kindString:
			t = cel.StringType
		case kindInt:
			t = cel.IntType
		case kindDouble:
			t = cel.DoubleType
		case kindBool:
			t = cel.BoolType
		case kindTimestamp:
			t = cel.TimestampType
		}
		opts = append(opts, cel.Variable(name, t))
	}
	e, err := cel.NewEnv(opts...)
	if err != nil {
		panic(fmt.Sprintf("logfilter: build CEL environment: %v", err))
	}
	return e
}

// Filter is a translated log search: a boolean SQL expression over
// request_logs with placeholders numbered from $1, plus the argument values
// in placeholder order.
type Filter struct {
	Clause string
	Args   []any
}

type cached struct {
	filter *Filter
	err    error
}

var cache sync.Map

// Compile parses, type-checks and translates expr. Results (including errors)
// are cached by expression, mirroring internal/rules.
func Compile(expr string) (*Filter, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, errors.New("invalid filter: expression is empty")
	}
	if hit, ok := cache.Load(expr); ok {
		c := hit.(cached)
		return c.filter, c.err
	}
	f, err := compile(expr)
	cache.Store(expr, cached{filter: f, err: err})
	return f, err
}

func compile(expr string) (*Filter, error) {
	checked, issues := env.Compile(expr)
	if issues != nil && issues.Err() != nil {
		return nil, fmt.Errorf("invalid filter: %w", issues.Err())
	}
	if !checked.OutputType().IsExactType(cel.BoolType) {
		return nil, fmt.Errorf("invalid filter: expression must return a bool, got %s", checked.OutputType())
	}
	t := &translator{}
	clause, err := t.clause(checked.NativeRep().Expr())
	if err != nil {
		return nil, err
	}
	return &Filter{Clause: clause, Args: t.args}, nil
}

type translator struct {
	args []any
}

func (t *translator) bind(v any) string {
	t.args = append(t.args, v)
	return fmt.Sprintf("$%d", len(t.args))
}

var sqlOp = map[string]string{
	"_==_": "=",
	"_!=_": "<>",
	"_<_":  "<",
	"_<=_": "<=",
	"_>_":  ">",
	"_>=_": ">=",
}

// clause translates a bool-valued expression into a SQL condition.
func (t *translator) clause(e celast.Expr) (string, error) {
	switch e.Kind() {
	case celast.IdentKind:
		name := e.AsIdent()
		f, ok := fields[name]
		if ok && f.kind == kindBool {
			return f.column, nil
		}
		return "", fmt.Errorf("unsupported filter: %q is not a condition, compare it with a value", name)
	case celast.LiteralKind:
		if v, ok := e.AsLiteral().Value().(bool); ok {
			if v {
				return "TRUE", nil
			}
			return "FALSE", nil
		}
		return "", fmt.Errorf("unsupported filter: expression must return a bool")
	case celast.CallKind:
		call := e.AsCall()
		fn := call.FunctionName()
		switch fn {
		case "_&&_", "_||_":
			if call.IsMemberFunction() || len(call.Args()) != 2 {
				return "", fmt.Errorf("unsupported filter: malformed %s", fn)
			}
			lhs, err := t.clause(call.Args()[0])
			if err != nil {
				return "", err
			}
			rhs, err := t.clause(call.Args()[1])
			if err != nil {
				return "", err
			}
			op := "AND"
			if fn == "_||_" {
				op = "OR"
			}
			return "(" + lhs + " " + op + " " + rhs + ")", nil
		case "!_":
			if call.IsMemberFunction() || len(call.Args()) != 1 {
				return "", fmt.Errorf("unsupported filter: malformed logical not")
			}
			inner, err := t.clause(call.Args()[0])
			if err != nil {
				return "", err
			}
			return "(NOT " + inner + ")", nil
		case "_==_", "_!=_", "_<_", "_<=_", "_>_", "_>=_":
			if call.IsMemberFunction() || len(call.Args()) != 2 {
				return "", fmt.Errorf("unsupported filter: malformed comparison %s", fn)
			}
			lhs, err := t.operand(call.Args()[0])
			if err != nil {
				return "", err
			}
			rhs, err := t.operand(call.Args()[1])
			if err != nil {
				return "", err
			}
			return "(" + lhs.sql + " " + sqlOp[fn] + " " + rhs.sql + ")", nil
		case "@in":
			if call.IsMemberFunction() || len(call.Args()) != 2 {
				return "", fmt.Errorf("unsupported filter: malformed \"in\"")
			}
			return t.membership(call)
		case "contains", "startsWith", "endsWith", "matches":
			return t.stringCall(call)
		default:
			return "", fmt.Errorf("unsupported function %q in filter", fn)
		}
	default:
		return "", fmt.Errorf("unsupported expression in filter")
	}
}

type operand struct {
	sql  string
	kind kind
}

// operand translates a value-producing expression (field, literal, timestamp
// or string size) used as one side of a comparison.
func (t *translator) operand(e celast.Expr) (operand, error) {
	switch e.Kind() {
	case celast.IdentKind:
		name := e.AsIdent()
		f, ok := fields[name]
		if !ok {
			return operand{}, fmt.Errorf("unknown field %q in filter", name)
		}
		return operand{sql: f.column, kind: f.kind}, nil
	case celast.LiteralKind:
		return t.literal(e)
	case celast.CallKind:
		call := e.AsCall()
		switch call.FunctionName() {
		case "timestamp":
			if call.IsMemberFunction() || len(call.Args()) != 1 {
				return operand{}, fmt.Errorf("unsupported filter: malformed timestamp()")
			}
			s, ok := stringLiteral(call.Args()[0])
			if !ok {
				return operand{}, fmt.Errorf("unsupported filter: timestamp() requires a string literal like timestamp(\"2026-01-02T15:04:05Z\")")
			}
			ts, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return operand{}, fmt.Errorf("unsupported filter: invalid timestamp %q: %v", s, err)
			}
			return operand{sql: t.bind(ts), kind: kindTimestamp}, nil
		case "size":
			col, err := t.sizeTarget(call)
			if err != nil {
				return operand{}, err
			}
			return operand{sql: "char_length(" + col + ")", kind: kindInt}, nil
		default:
			return operand{}, fmt.Errorf("unsupported expression %s(...) in filter", call.FunctionName())
		}
	default:
		return operand{}, fmt.Errorf("unsupported expression in filter")
	}
}

func (t *translator) literal(e celast.Expr) (operand, error) {
	switch v := e.AsLiteral().Value().(type) {
	case string:
		return operand{sql: t.bind(v), kind: kindString}, nil
	case int64:
		return operand{sql: t.bind(v), kind: kindInt}, nil
	case uint64:
		if v > math.MaxInt64 {
			return operand{}, fmt.Errorf("unsupported filter: integer literal %d is out of range", v)
		}
		return operand{sql: t.bind(int64(v)), kind: kindInt}, nil
	case float64:
		return operand{sql: t.bind(v), kind: kindDouble}, nil
	case bool:
		return operand{sql: t.bind(v), kind: kindBool}, nil
	default:
		return operand{}, fmt.Errorf("unsupported literal %v in filter", e.AsLiteral().Value())
	}
}

func (t *translator) membership(call celast.CallExpr) (string, error) {
	lhs, err := t.operand(call.Args()[0])
	if err != nil {
		return "", err
	}
	rhs := call.Args()[1]
	if rhs.Kind() != celast.ListKind {
		return "", fmt.Errorf("unsupported filter: \"in\" requires a list of literal values")
	}
	elems := rhs.AsList().Elements()
	if len(elems) == 0 {
		return "FALSE", nil
	}
	placeholders := make([]string, 0, len(elems))
	for _, el := range elems {
		if el.Kind() != celast.LiteralKind {
			return "", fmt.Errorf("unsupported filter: \"in\" list may only contain literal values")
		}
		lit, err := t.literal(el)
		if err != nil {
			return "", err
		}
		placeholders = append(placeholders, lit.sql)
	}
	return "(" + lhs.sql + " IN (" + strings.Join(placeholders, ", ") + "))", nil
}

func (t *translator) stringCall(call celast.CallExpr) (string, error) {
	fn := call.FunctionName()
	var target, arg celast.Expr
	if call.IsMemberFunction() {
		if len(call.Args()) != 1 {
			return "", fmt.Errorf("unsupported filter: malformed %s()", fn)
		}
		target, arg = call.Target(), call.Args()[0]
	} else {
		// matches(model, "...") is the global form of the same call.
		if fn != "matches" || len(call.Args()) != 2 {
			return "", fmt.Errorf("unsupported filter: %s() must be called as a method on a string field", fn)
		}
		target, arg = call.Args()[0], call.Args()[1]
	}
	if target == nil || target.Kind() != celast.IdentKind {
		return "", fmt.Errorf("unsupported filter: %s() must be called directly on a string field", fn)
	}
	f, ok := fields[target.AsIdent()]
	if !ok || f.kind != kindString {
		return "", fmt.Errorf("unsupported filter: %s() must be called on a string field", fn)
	}
	s, ok := stringLiteral(arg)
	if !ok {
		return "", fmt.Errorf("unsupported filter: %s() requires a string literal argument", fn)
	}
	ph := t.bind(s)
	switch fn {
	case "contains":
		return "(strpos(" + f.column + ", " + ph + ") > 0)", nil
	case "startsWith":
		return "starts_with(" + f.column + ", " + ph + ")", nil
	case "endsWith":
		return "(right(" + f.column + ", char_length(" + ph + ")) = " + ph + ")", nil
	case "matches":
		return "(" + f.column + " ~ " + ph + ")", nil
	}
	return "", fmt.Errorf("unsupported function %q in filter", fn)
}

func (t *translator) sizeTarget(call celast.CallExpr) (string, error) {
	var target celast.Expr
	if call.IsMemberFunction() {
		if len(call.Args()) != 0 {
			return "", fmt.Errorf("unsupported filter: malformed size()")
		}
		target = call.Target()
	} else if len(call.Args()) == 1 {
		target = call.Args()[0]
	}
	if target == nil || target.Kind() != celast.IdentKind {
		return "", fmt.Errorf("unsupported filter: size() only supports string fields")
	}
	f, ok := fields[target.AsIdent()]
	if !ok || f.kind != kindString {
		return "", fmt.Errorf("unsupported filter: size() only supports string fields")
	}
	return f.column, nil
}

func stringLiteral(e celast.Expr) (string, bool) {
	if e == nil || e.Kind() != celast.LiteralKind {
		return "", false
	}
	s, ok := e.AsLiteral().Value().(string)
	return s, ok
}
