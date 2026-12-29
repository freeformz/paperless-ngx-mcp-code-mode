// Package policy holds the call policies of PAPERLESS_MCP_POLICIES: CEL
// expressions that every api.* call of execute must satisfy before it is
// sent. The built-in default, read-only|op.onlyReads, keeps the server
// read-only. See docs/PRD.md section 5.4.
//
// The package imports nothing of this module's, so the config package can
// use Set as a field type.
package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/ext"
)

// The special values of PAPERLESS_MCP_POLICIES.
const (
	// None alone means no policies: every call is allowed.
	None = "NONE"
	// DefaultText is the list when PAPERLESS_MCP_POLICIES is unset.
	DefaultText = builtinName + "|" + builtinExpr

	builtinName = "read-only"
	builtinExpr = "op.onlyReads"
)

// costLimit bounds one evaluation; an evaluation over it refuses the call.
// It allows a few thousand comprehension steps, far more than a policy over
// one call's arguments needs.
const costLimit = 100_000

// exprMax is how much of an expression a refusal quotes.
const exprMax = 300

// readOnlyPOSTs are the POST operations that only read, with the reason;
// checked against the views in paperless-ngx 3.5.1 and 3.6.3. op.onlyReads
// is true for them. PRD 5.4 lists them and the POSTs considered and left out.
var readOnlyPOSTs = map[string]string{
	"documents_selection_data_create": "it only counts tags, correspondents, document types, storage paths and custom fields across the selected documents.",
	"storage_paths_test":              "it only renders a storage-path template against a document.",
	"bulk_download":                   "it only builds a ZIP of the selected documents, in a temporary file that it deletes.",
}

// OnlyReadsReason is why the write operation id only reads, if it is on the
// allow-list.
func OnlyReadsReason(id string) (string, bool) {
	r, ok := readOnlyPOSTs[id]
	return r, ok
}

// MissingFromAllowList returns the allow-listed operationIds that ids lacks,
// sorted, such as those a newer paperless renamed.
func MissingFromAllowList(ids []string) []string {
	var missing []string
	for id := range readOnlyPOSTs {
		if !slices.Contains(ids, id) {
			missing = append(missing, id)
		}
	}
	slices.Sort(missing)
	return missing
}

// Op is what a policy knows of the operation, as op.
type Op struct {
	OperationID string   `cel:"operationId"`
	Method      string   `cel:"method"`
	Path        string   `cel:"path"`
	Tags        []string `cel:"tags"`
	IsWrite     bool     `cel:"isWrite"`
	// OnlyReads is true for reads and for the allow-listed POSTs.
	OnlyReads bool `cel:"onlyReads"`
}

// NewOp returns the Op of an operation, with OnlyReads worked out.
func NewOp(id, method, path string, tags []string, isWrite bool) Op {
	_, allowed := readOnlyPOSTs[id]
	return Op{OperationID: id, Method: method, Path: path, Tags: tags, IsWrite: isWrite, OnlyReads: !isWrite || allowed}
}

// Policy is one compiled line of the list.
type Policy struct {
	Name string
	Expr string
	prg  cel.Program
}

// IsDefault reports whether p is the built-in read-only policy.
func (p Policy) IsDefault() bool { return p.Name == builtinName && p.Expr == builtinExpr }

// Short is p's expression, cut to about 300 characters.
func (p Policy) Short() string {
	if len(p.Expr) <= exprMax {
		return p.Expr
	}
	cut := exprMax
	for cut > 0 && p.Expr[cut]&0xC0 == 0x80 {
		cut--
	}
	return p.Expr[:cut] + "…"
}

// Set is the list of policies. The zero Set has none, like NONE. Its fields
// are unexported, so the env package doesn't treat it as nested config.
type Set struct {
	policies []Policy
}

// Policies returns the list, in order.
func (s Set) Policies() []Policy { return slices.Clone(s.policies) }

// UnmarshalText implements encoding.TextUnmarshaler for the env package.
func (s *Set) UnmarshalText(text []byte) error {
	p, err := Parse(string(text))
	if err != nil {
		return err
	}
	*s = p
	return nil
}

// Default returns the built-in list.
func Default() Set {
	s, err := Parse(DefaultText)
	if err != nil {
		// DefaultText is a constant that TestDefault compiles, so this can't
		// happen; returning no policies would allow every write.
		return Set{policies: []Policy{{Name: builtinName, Expr: builtinExpr}}}
	}
	return s
}

var nameRE = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Parse parses a list: one NAME|EXPRESSION per line, blank lines and lines
// starting with # skipped, or NONE alone. Every expression is compiled and
// must be a bool. All the lines' errors are reported together.
func Parse(text string) (Set, error) {
	env, err := newEnv()
	if err != nil {
		return Set{}, err
	}
	var (
		s     Set
		errs  []error
		none  bool
		lines int
		seen  = map[string]bool{}
	)
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		if line == None {
			none = true
			continue
		}
		name, expr, ok := strings.Cut(line, "|")
		name, expr = strings.TrimSpace(name), strings.TrimSpace(expr)
		switch {
		case !ok, strings.HasPrefix(expr, "|"):
			// "a || b" splits into a and "| b": a policy without a name.
			errs = append(errs, fmt.Errorf("line %d: want NAME|EXPRESSION, or NONE alone", i+1))
			continue
		case !nameRE.MatchString(name):
			errs = append(errs, fmt.Errorf("line %d: invalid name %q: use lower-case letters, digits, - and _", i+1, name))
			continue
		case seen[name]:
			errs = append(errs, fmt.Errorf("line %d: duplicate name %q", i+1, name))
			continue
		case expr == "":
			errs = append(errs, fmt.Errorf("line %d: no expression after %q", i+1, name+"|"))
			continue
		}
		seen[name] = true
		prg, err := compile(env, expr)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: policy %s: %w", i+1, name, err))
			continue
		}
		s.policies = append(s.policies, Policy{Name: name, Expr: expr, prg: prg})
	}
	switch {
	case none && lines > 1:
		errs = append(errs, errors.New("NONE must be the only line"))
	case lines == 0:
		errs = append(errs, errors.New("no policies; use NONE to allow every call"))
	}
	if len(errs) > 0 {
		return Set{}, errors.Join(errs...)
	}
	return s, nil
}

func newEnv() (*cel.Env, error) {
	return cel.NewEnv(
		ext.NativeTypes(reflect.TypeFor[Op](), ext.ParseStructTags(true)),
		cel.Variable("op", cel.ObjectType("policy.Op")),
		cel.Variable("params", cel.MapType(cel.StringType, cel.DynType)),
		cel.Variable("body", cel.DynType),
	)
}

func compile(env *cel.Env, expr string) (cel.Program, error) {
	ast, iss := env.Compile(expr)
	if iss.Err() != nil {
		return nil, iss.Err()
	}
	if t := ast.OutputType(); !t.IsExactType(cel.BoolType) && !t.IsExactType(cel.DynType) {
		return nil, fmt.Errorf("the expression must be a bool, not %s", t)
	}
	return env.Program(ast, cel.EvalOptions(cel.OptPartialEval), cel.CostLimit(costLimit))
}

// Refusal is one policy's refusal of a call.
type Refusal struct {
	Policy  string `json:"policy"`
	Message string `json:"message"`
}

// Check evaluates every policy for a call and returns the refusals, in
// order. params and body are the call's values after validation; when
// validation failed (valid is false), they are left unknown, so only the
// policies that can decide from op alone refuse. An evaluation error refuses
// the call.
func (s Set) Check(op Op, params map[string]any, body any, valid bool) []Refusal {
	var vars any
	if valid {
		if params == nil {
			params = map[string]any{}
		}
		vars = map[string]any{"op": op, "params": normalize(params), "body": normalize(body)}
	} else {
		pv, err := unknownArgs(op)
		if err != nil {
			return s.refuseAll(err)
		}
		vars = pv
	}
	var out []Refusal
	for _, p := range s.policies {
		v, err := p.eval(vars)
		switch {
		case err != nil:
			out = append(out, Refusal{p.Name, fmt.Sprintf("policy %s failed: %v; the call is refused", p.Name, err)})
		case v == Refuses:
			out = append(out, Refusal{p.Name, p.refusal(op)})
		}
	}
	return out
}

func (s Set) refuseAll(err error) []Refusal {
	out := make([]Refusal, len(s.policies))
	for i, p := range s.policies {
		out[i] = Refusal{p.Name, fmt.Sprintf("policy %s failed: %v; the call is refused", p.Name, err)}
	}
	return out
}

// Verdict is what a policy says of an operation before its arguments are
// known.
type Verdict int

const (
	// Allows: every call is allowed, whatever its arguments.
	Allows Verdict = iota
	// MayRefuse: it depends on params or body.
	MayRefuse
	// Refuses: every call is refused.
	Refuses
)

func (v Verdict) String() string {
	switch v {
	case Allows:
		return "Allows"
	case MayRefuse:
		return "MayRefuse"
	case Refuses:
		return "Refuses"
	}
	return fmt.Sprintf("Verdict(%d)", int(v))
}

// Classify returns each policy's verdict on op, with params and body
// unknown, in order.
func (s Set) Classify(op Op) []Verdict {
	vars, err := unknownArgs(op)
	out := make([]Verdict, len(s.policies))
	for i, p := range s.policies {
		if err != nil {
			out[i] = Refuses
			continue
		}
		v, err := p.eval(vars)
		if err != nil {
			v = Refuses // an evaluation error refuses every call
		}
		out[i] = v
	}
	return out
}

// Count is how many operations one policy refuses, may refuse and allows.
type Count struct {
	Name                       string
	Refuses, MayRefuse, Allows int
}

// Counts classifies every op under every policy, for the startup log.
func (s Set) Counts(ops []Op) []Count {
	out := make([]Count, len(s.policies))
	for i, p := range s.policies {
		out[i].Name = p.Name
	}
	for _, op := range ops {
		for i, v := range s.Classify(op) {
			switch v {
			case Refuses:
				out[i].Refuses++
			case MayRefuse:
				out[i].MayRefuse++
			default:
				out[i].Allows++
			}
		}
	}
	return out
}

func unknownArgs(op Op) (any, error) {
	return cel.PartialVars(map[string]any{"op": op}, cel.AttributePattern("params"), cel.AttributePattern("body"))
}

// eval runs p: Allows, Refuses, or MayRefuse for a result that depends on
// unknown values.
func (p Policy) eval(vars any) (Verdict, error) {
	if p.prg == nil {
		return Refuses, errors.New("not compiled")
	}
	out, _, err := p.prg.Eval(vars)
	if err != nil {
		return Refuses, err
	}
	if types.IsUnknown(out) {
		return MayRefuse, nil
	}
	b, ok := out.Value().(bool)
	if !ok {
		return Refuses, fmt.Errorf("the result is %s, not a bool", out.Type().TypeName())
	}
	if b {
		return Allows, nil
	}
	return Refuses, nil
}

// refusal is the message for p refusing a call of op.
func (p Policy) refusal(op Op) string {
	if p.IsDefault() {
		return op.OperationID + " is a write, and the server is read-only by default. To allow writes, set PAPERLESS_MCP_POLICIES (see the README)."
	}
	return "refused by policy " + p.Name + ": " + p.Short()
}

// normalize turns the json.Numbers of a decoded value into int64 or
// float64, which CEL understands.
func normalize(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = normalize(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}
		return out
	}
	return v
}
