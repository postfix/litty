package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cel.dev/cel-go/cel"
	celast "cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/decls"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/ext"

	"litty/internal/config"
)

// CostLimit bounds one CEL evaluation.
const CostLimit = 100000

// Defaults of the options table.
const (
	DefaultPromptRows      = 6
	DefaultFooterRows      = 0
	DefaultLLMThreshold    = 0.95
	DefaultChoiceThreshold = 0.90
	ChoiceMargin           = 0.20
)

// DefaultOptionLine is the default `option_line` pattern.
const DefaultOptionLine = `^\W*(?P<key>\d)[.)]\s+(?P<label>.+?)[\s│\|]*$`

// AllowedKeys is the closed set of keys the free `keys` action may send.
var AllowedKeys = []string{"C-c", "C-d", "C-z", "C-l", "C-u", "Escape", "Up", "Down", "Left", "Right", "PageUp", "PageDown", "Tab", "BTab"}

// Facts are the pane facts a rule sees as `pane`.
type Facts struct {
	ID, Session, Window string
	Command, CWD        string
	Project             string
	IdleSeconds         int
}

// Question is one `llm` or `llm_choice` call of a condition. The variable
// `__llm_<n>` stands for Questions[n] in the compiled condition.
type Question struct {
	Text    string
	Options []string // llm_choice only
	Choice  bool
}

// Hit is one screen row covered by a match. Row is -1 for text that scrolled
// off the top before it was read. Text is the screen row's text (the joined
// line's text when the row is unknown).
type Hit struct {
	Row  int
	Text string
}

// Rule is a compiled rule.
type Rule struct {
	Name         string
	Line         int
	File         string // real path of the rules file; set by Engine.Load
	Priority     int
	Cooldown     time.Duration
	Stop         bool
	Input        string // "new_lines" or "screen"
	Program      string
	CursorLine   *regexp.Regexp // nil if unset
	PromptRows   int
	FooterRows   int
	OptionLine   *regexp.Regexp
	Model        string // resolved: the rule's, else the config's
	Threshold    float64
	AllowDontAsk bool
	MinPromptAge time.Duration // the gate sends only once the prompt has been on screen this long
	DryRun       bool
	Action       string
	ArgvLit      []bool // run: whether each argv element is a string literal
	Questions    []Question
	UsesIdle     bool // the condition reads pane.idle_seconds

	order  int
	llmIDs map[int64]int
	prog   cel.Program
	args   map[string]cel.Program
}

// CondEnv is everything a condition reads.
type CondEnv struct {
	Pane     Facts
	NewLines string
	Screen   string
	// Input is the text has_keyword, matches and extract read, RowMap maps
	// each of its lines to a screen row (nil: line i is row i) and Rows are
	// the screen rows that Hit.Text comes from.
	Input  string
	RowMap []int
	Rows   []string
}

// argSpec describes one action argument: its CEL type and whether it is required.
type argSpec struct {
	typ      *cel.Type
	required bool
}

var (
	strT     = cel.StringType
	boolT    = cel.BoolType
	strListT = cel.ListType(cel.StringType)
)

var actionSpecs = map[string]map[string]argSpec{
	"type":   {"text": {strT, true}, "enter": {boolT, false}},
	"keys":   {"keys": {strListT, true}},
	"answer": {"label": {strT, true}, "key": {strT, false}, "confirm": {boolT, false}},
	"popup":  {"text": {strT, true}, "target": {strT, false}},
	"run":    {"argv": {strListT, true}, "show": {strT, false}},
}

var enumArgs = map[string][]string{
	"popup.target": {"last_used", "source"},
	"run.show":     {"popup", "background"},
}

var keyArg = regexp.MustCompile(`^[A-Za-z0-9]$`)

// --- regexp cache -----------------------------------------------------------

var (
	reMu    sync.Mutex
	reCache = map[string]*regexp.Regexp{}
)

// cachedRE compiles an RE2 pattern once. The cache is emptied when it grows
// past 512 entries, which only dynamic patterns can cause.
func cachedRE(pat string) (*regexp.Regexp, error) {
	reMu.Lock()
	defer reMu.Unlock()
	if re, ok := reCache[pat]; ok {
		return re, nil
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, err
	}
	if len(reCache) >= 512 {
		clear(reCache)
	}
	reCache[pat] = re
	return re, nil
}

// --- the CEL environment ----------------------------------------------------

// Late-bound functions close over the evaluation's input and record hits, so
// one compiled program serves every pane at once.
var (
	baseOnce sync.Once
	baseEnv  *cel.Env
	baseErr  error
)

func lateFn(name, id string, ret *cel.Type, args ...*cel.Type) cel.EnvOption {
	return cel.Function(name, cel.Overload(id, args, ret, decls.LateFunctionBinding()))
}

func base() (*cel.Env, error) {
	baseOnce.Do(func() {
		baseEnv, baseErr = cel.NewEnv(
			ext.Strings(),
			cel.Variable("new_lines", cel.StringType),
			cel.Variable("screen", cel.StringType),
			cel.Variable("pane", cel.MapType(cel.StringType, cel.DynType)),
			lateFn("has_keyword", "litty_has_keyword", cel.BoolType, cel.ListType(cel.StringType)),
			lateFn("__matches", "litty_matches", cel.BoolType, cel.StringType),
			lateFn("extract", "litty_extract", cel.StringType, cel.StringType),
		)
	})
	return baseEnv, baseErr
}

// evalState is the per-evaluation state the late-bound functions close over.
type evalState struct {
	ce         *CondEnv
	lineStarts []int
	hits       []Hit
}

func (s *evalState) lines() []int {
	if s.lineStarts == nil {
		s.lineStarts = []int{0}
		for i := 0; i < len(s.ce.Input); i++ {
			if s.ce.Input[i] == '\n' {
				s.lineStarts = append(s.lineStarts, i+1)
			}
		}
	}
	return s.lineStarts
}

// hit records the rows covered by the byte range [start,end) of Input.
func (s *evalState) hit(start, end int) {
	ls := s.lines()
	line := func(off int) int { return sort.SearchInts(ls, off+1) - 1 }
	last := start
	if end > start {
		last = end - 1
	}
	for i := line(start); i <= line(last) && i < len(ls); i++ {
		row := i
		if s.ce.RowMap != nil {
			row = -1
			if i < len(s.ce.RowMap) {
				row = s.ce.RowMap[i]
			}
		}
		text := ""
		if row >= 0 && row < len(s.ce.Rows) {
			text = s.ce.Rows[row]
		} else {
			e := len(s.ce.Input)
			if i+1 < len(ls) {
				e = ls[i+1] - 1
			}
			text = s.ce.Input[ls[i]:e]
		}
		if !slices.ContainsFunc(s.hits, func(h Hit) bool { return h.Row == row && row >= 0 }) {
			s.hits = append(s.hits, Hit{row, text})
		}
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// maxMatches bounds how many matches of one call are recorded as hits.
const maxMatches = 64

func (s *evalState) hasKeyword(phrases []string) bool {
	in := s.ce.Input
	found := false
	for _, ph := range phrases {
		if ph == "" {
			continue
		}
		re, err := cachedRE("(?i)" + regexp.QuoteMeta(ph))
		if err != nil {
			continue
		}
		first, _ := utf8.DecodeRuneInString(ph)
		last, _ := utf8.DecodeLastRuneInString(ph)
		for _, m := range re.FindAllStringIndex(in, maxMatches) {
			// A phrase edge that is a word character must sit on a word boundary.
			if first < utf8.RuneSelf && isWordByte(byte(first)) && m[0] > 0 && isWordByte(in[m[0]-1]) {
				continue
			}
			if last < utf8.RuneSelf && isWordByte(byte(last)) && m[1] < len(in) && isWordByte(in[m[1]]) {
				continue
			}
			found = true
			s.hit(m[0], m[1])
		}
	}
	return found
}

func (s *evalState) matches(pat string) (bool, error) {
	re, err := cachedRE(pat)
	if err != nil {
		return false, err
	}
	ms := re.FindAllStringIndex(s.ce.Input, maxMatches)
	for _, m := range ms {
		s.hit(m[0], m[1])
	}
	return len(ms) > 0, nil
}

func (s *evalState) extract(pat string) (string, error) {
	re, err := cachedRE(pat)
	if err != nil {
		return "", err
	}
	m := re.FindStringSubmatchIndex(s.ce.Input)
	if m == nil || len(m) < 4 || m[2] < 0 {
		return "", nil
	}
	s.hit(m[2], m[3])
	return s.ce.Input[m[2]:m[3]], nil
}

func (s *evalState) funcs() map[string]cel.LateBoundFunction {
	str := func(v ref.Val) string { return string(v.(types.String)) }
	return map[string]cel.LateBoundFunction{
		"has_keyword": func(_ string, args ...ref.Val) ref.Val {
			native, err := args[0].ConvertToNative(reflect.TypeOf([]string{}))
			if err != nil {
				return types.NewErr("has_keyword: %v", err)
			}
			return types.Bool(s.hasKeyword(native.([]string)))
		},
		"__matches": func(_ string, args ...ref.Val) ref.Val {
			ok, err := s.matches(str(args[0]))
			if err != nil {
				return types.NewErr("matches: %v", err)
			}
			return types.Bool(ok)
		},
		"extract": func(_ string, args ...ref.Val) ref.Val {
			out, err := s.extract(str(args[0]))
			if err != nil {
				return types.NewErr("extract: %v", err)
			}
			return types.String(out)
		},
	}
}

func (ce *CondEnv) vars() map[string]any {
	return map[string]any{
		"new_lines": ce.NewLines,
		"screen":    ce.Screen,
		"pane": map[string]any{
			"id": ce.Pane.ID, "session": ce.Pane.Session, "window": ce.Pane.Window,
			"command": ce.Pane.Command, "cwd": ce.Pane.CWD, "project": ce.Pane.Project,
			"idle_seconds": int64(ce.Pane.IdleSeconds),
		},
	}
}

func llmVar(n int) string { return fmt.Sprintf("__llm_%d", n) }

// --- compiling --------------------------------------------------------------

func celErr(err error) error { return fmt.Errorf("%s", strings.TrimSpace(err.Error())) }

// rewritten is the outcome of walking one parsed expression.
type rewritten struct {
	questions []Question
	ids       map[int64]int // expression ID of each __llm variable -> n
	usesIdle  bool
	usesHits  bool // calls has_keyword, extract or the one-argument matches
}

// rewrite replaces every llm call by its `__llm_<n>` variable (when allowLLM)
// and reports whether the expression reads pane.idle_seconds.
func rewrite(a *cel.Ast, allowLLM bool) (rewritten, error) {
	out := rewritten{ids: map[int64]int{}}
	var firstErr error
	fail := func(format string, args ...any) {
		if firstErr == nil {
			firstErr = fmt.Errorf(format, args...)
		}
	}
	fac := celast.NewExprFactory()
	celast.PostOrderVisit(a.NativeRep().Expr(), celast.NewExprVisitor(func(e celast.Expr) {
		switch e.Kind() {
		case celast.IdentKind:
			if strings.HasPrefix(e.AsIdent(), "__llm_") {
				fail("the name %q is reserved", e.AsIdent())
			}
		case celast.SelectKind:
			if e.AsSelect().FieldName() == "idle_seconds" {
				out.usesIdle = true
			}
		case celast.LiteralKind:
			if v, ok := e.AsLiteral().(types.String); ok && v == "idle_seconds" {
				out.usesIdle = true
			}
		case celast.CallKind:
			c := e.AsCall()
			// The global one-argument matches(re) reads the rule's input; it is
			// renamed so it cannot clash with the standard library's matches.
			if !c.IsMemberFunction() && (c.FunctionName() == "has_keyword" || c.FunctionName() == "extract" ||
				(c.FunctionName() == "matches" && len(c.Args()) == 1)) {
				out.usesHits = true
			}
			if !c.IsMemberFunction() && c.FunctionName() == "matches" && len(c.Args()) == 1 {
				e.SetKindCase(fac.NewCall(e.ID(), "__matches", c.Args()...))
				return
			}
			if c.IsMemberFunction() || (c.FunctionName() != "llm" && c.FunctionName() != "llm_choice") {
				return
			}
			if !allowLLM {
				fail("%s is not allowed in an action argument", c.FunctionName())
				return
			}
			q, err := questionOf(c.FunctionName(), c.Args())
			if err != nil {
				fail("%v", err)
				return
			}
			out.ids[e.ID()] = len(out.questions)
			e.SetKindCase(fac.NewIdent(e.ID(), llmVar(len(out.questions))))
			out.questions = append(out.questions, q)
		}
	}))
	return out, firstErr
}

func stringLit(e celast.Expr) (string, bool) {
	if e.Kind() != celast.LiteralKind {
		return "", false
	}
	s, ok := e.AsLiteral().(types.String)
	return string(s), ok
}

func questionOf(fn string, args []celast.Expr) (Question, error) {
	want := 1
	if fn == "llm_choice" {
		want = 2
	}
	if len(args) != want {
		return Question{}, fmt.Errorf("%s takes %d argument(s)", fn, want)
	}
	text, ok := stringLit(args[0])
	if !ok {
		return Question{}, fmt.Errorf("the question of %s must be a string literal", fn)
	}
	q := Question{Text: text, Choice: fn == "llm_choice"}
	if q.Choice {
		if args[1].Kind() != celast.ListKind {
			return Question{}, fmt.Errorf("the options of llm_choice must be a list of string literals")
		}
		for _, el := range args[1].AsList().Elements() {
			o, ok := stringLit(el)
			if !ok {
				return Question{}, fmt.Errorf("the options of llm_choice must be string literals")
			}
			q.Options = append(q.Options, o)
		}
		if len(q.Options) == 0 {
			return Question{}, fmt.Errorf("llm_choice needs at least one option")
		}
	}
	return q, nil
}

// reparse turns the in-place rewritten native AST back into a *cel.Ast the
// checker accepts.
func reparse(a *cel.Ast) (*cel.Ast, error) {
	pb, err := cel.AstToParsedExpr(a)
	if err != nil {
		return nil, err
	}
	return cel.ParsedExprToAstWithSource(pb, a.Source()), nil
}

// checkType accepts an expression of the wanted type, or of dyn type (such as
// a pane field), which Eval then checks at run time.
func checkType(a *cel.Ast, want *cel.Type) bool {
	got := a.OutputType()
	if got.Kind() == cel.ListKind && got.Parameters()[0].Kind() == cel.DynKind {
		return want.Kind() == cel.ListKind // list(dyn), such as ["ls", pane.cwd]
	}
	return got.Kind() == cel.DynKind || want.IsAssignableType(got)
}

func optNum(rs RuleSrc, name string, def float64) float64 {
	if o, ok := rs.Options[name]; ok {
		return o.Val.Num
	}
	return def
}

func optBool(rs RuleSrc, name string, def bool) bool {
	if o, ok := rs.Options[name]; ok {
		return o.Val.Bool
	}
	return def
}

func optStr(rs RuleSrc, name string) string { return rs.Options[name].Val.Str }

func compileRE(pat, option string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, fmt.Errorf("option %s: %v", option, err)
	}
	return re, nil
}

// Compile checks one parsed rule and compiles its condition and arguments.
func Compile(rs RuleSrc, cfg config.Config) (*Rule, error) {
	r, err := compile(rs, cfg)
	if err != nil {
		return nil, fmt.Errorf("rule %q (line %d): %w", rs.Name, rs.Line, err)
	}
	return r, nil
}

func compile(rs RuleSrc, cfg config.Config) (*Rule, error) {
	r := &Rule{
		Name: rs.Name, Line: rs.Line, Action: rs.Action,
		Priority:     int(optNum(rs, "priority", 0)),
		Cooldown:     rs.Options["cooldown"].Val.Dur,
		Stop:         optBool(rs, "stop", true),
		Input:        "new_lines",
		Program:      optStr(rs, "program"),
		PromptRows:   int(optNum(rs, "prompt_rows", DefaultPromptRows)),
		FooterRows:   int(optNum(rs, "footer_rows", DefaultFooterRows)),
		Model:        optStr(rs, "model"),
		Threshold:    optNum(rs, "threshold", 0),
		AllowDontAsk: optBool(rs, "allow_dont_ask", false),
		MinPromptAge: time.Duration(optNum(rs, "min_prompt_age", 0) * float64(time.Second)),
		DryRun:       optBool(rs, "dry_run", false),
	}
	if o, ok := rs.Options["input"]; ok {
		r.Input = o.Val.Str
	}
	var err error
	if o, ok := rs.Options["cursor_line"]; ok {
		if r.CursorLine, err = compileRE(o.Val.Str, "cursor_line"); err != nil {
			return nil, err
		}
	}
	optLine := DefaultOptionLine
	if o, ok := rs.Options["option_line"]; ok {
		optLine = o.Val.Str
	}
	if r.OptionLine, err = compileRE(optLine, "option_line"); err != nil {
		return nil, err
	}
	// A menu whose options have no key is chosen by moving the selection: the
	// pattern then marks the selected row with a (?P<sel>...) group.
	names := r.OptionLine.SubexpNames()
	switch {
	case slices.Contains(names, "key"):
	case !slices.Contains(names, "sel"):
		return nil, fmt.Errorf("option option_line: the pattern needs a (?P<key>...) group, or (?P<sel>...) and (?P<label>...) groups")
	case !slices.Contains(names, "label"):
		return nil, fmt.Errorf("option option_line: a pattern with a (?P<sel>...) group and no key group needs a (?P<label>...) group")
	}
	switch rs.Action {
	case "type", "keys", "answer":
		if r.Program == "" {
			return nil, fmt.Errorf("action %s requires the option program", rs.Action)
		}
	}
	if rs.Action == "type" && r.CursorLine == nil {
		return nil, fmt.Errorf("action type requires the option cursor_line")
	}

	env, err := base()
	if err != nil {
		return nil, err
	}
	a, iss := env.Parse(rs.Cond)
	if iss.Err() != nil {
		return nil, celErr(iss.Err())
	}
	rw, err := rewrite(a, true)
	if err != nil {
		return nil, err
	}
	r.Questions, r.UsesIdle, r.llmIDs = rw.questions, rw.usesIdle, rw.ids
	// Without a hit the episode anchor is "idle", which ends when the screen text
	// changes, and the agent's own reply changes it: only a cooldown stops the loop.
	if rw.usesIdle && !rw.usesHits && (rs.Action == "type" || rs.Action == "keys") && r.Cooldown == 0 {
		return nil, fmt.Errorf("an idle-only type/keys rule needs a cooldown, since the agent's reply starts a new idle period (add [cooldown: 2m])")
	}
	if len(r.Questions) > 0 && r.Model == "" {
		r.Model = cfg.JevModel
	}
	if len(r.Questions) > 0 && r.Model == "" {
		return nil, fmt.Errorf("the condition uses llm, but there is no model: set the option model or jev_model in the config")
	}
	var vars []cel.EnvOption
	for i, q := range r.Questions {
		t := cel.BoolType
		if q.Choice {
			t = cel.StringType
		}
		vars = append(vars, cel.Variable(llmVar(i), t))
	}
	cenv, err := env.Extend(vars...)
	if err != nil {
		return nil, err
	}
	if a, err = reparse(a); err != nil {
		return nil, err
	}
	checked, iss := cenv.Check(a)
	if iss.Err() != nil {
		return nil, celErr(iss.Err())
	}
	if !checkType(checked, cel.BoolType) {
		return nil, fmt.Errorf("the condition must be bool, not %s", checked.OutputType())
	}
	if r.prog, err = cenv.Program(checked, cel.EvalOptions(cel.OptPartialEval), cel.CostLimit(CostLimit)); err != nil {
		return nil, err
	}
	if err := compileArgs(r, rs, env); err != nil {
		return nil, err
	}
	return r, nil
}

// compileArgs checks and compiles an action's arguments.
func compileArgs(r *Rule, rs RuleSrc, env *cel.Env) error {
	spec := actionSpecs[rs.Action]
	r.args = map[string]cel.Program{}
	given := map[string]bool{}
	for _, arg := range rs.Args {
		given[arg.Name] = true
		a, iss := env.Parse(arg.Expr)
		if iss.Err() != nil {
			return fmt.Errorf("argument %s: %w", arg.Name, celErr(iss.Err()))
		}
		root := a.NativeRep().Expr()
		if err := checkLiteralArg(r, rs.Action, arg.Name, root); err != nil {
			return fmt.Errorf("argument %s: %w", arg.Name, err)
		}
		if _, err := rewrite(a, false); err != nil {
			return fmt.Errorf("argument %s: %w", arg.Name, err)
		}
		checked, iss := env.Check(a)
		if iss.Err() != nil {
			return fmt.Errorf("argument %s: %w", arg.Name, celErr(iss.Err()))
		}
		if !checkType(checked, spec[arg.Name].typ) {
			return fmt.Errorf("argument %s must be %s, not %s", arg.Name, spec[arg.Name].typ, checked.OutputType())
		}
		prg, err := env.Program(checked, cel.CostLimit(CostLimit))
		if err != nil {
			return fmt.Errorf("argument %s: %w", arg.Name, err)
		}
		r.args[arg.Name] = prg
	}
	for name, s := range spec {
		if s.required && !given[name] {
			return fmt.Errorf("action %s requires the argument %s", rs.Action, name)
		}
	}
	return nil
}

// checkLiteralArg applies the checks that need the argument's syntax: keys
// and answer.key are literals from closed sets, argv[0] is a literal, and a
// literal enum value is one of its values.
func checkLiteralArg(r *Rule, action, name string, e celast.Expr) error {
	switch action + "." + name {
	case "keys.keys":
		if e.Kind() != celast.ListKind {
			return fmt.Errorf("must be a list literal of key names")
		}
		for _, el := range e.AsList().Elements() {
			k, ok := stringLit(el)
			if !ok {
				return fmt.Errorf("every key must be a string literal")
			}
			if !slices.Contains(AllowedKeys, k) {
				return fmt.Errorf("key %q is not allowed (allowed: %s)", k, strings.Join(AllowedKeys, " "))
			}
		}
	case "answer.key":
		k, ok := stringLit(e)
		if !ok || !keyArg.MatchString(k) {
			return fmt.Errorf("key must be a literal single letter or digit")
		}
	case "run.argv":
		if e.Kind() != celast.ListKind || len(e.AsList().Elements()) == 0 {
			return fmt.Errorf("argv must be a non-empty list literal")
		}
		for _, el := range e.AsList().Elements() {
			_, ok := stringLit(el)
			r.ArgvLit = append(r.ArgvLit, ok)
		}
		if !r.ArgvLit[0] {
			return fmt.Errorf("argv[0] must be a string literal")
		}
	}
	if vals, ok := enumArgs[action+"."+name]; ok {
		if v, lit := stringLit(e); lit && !slices.Contains(vals, v) {
			return fmt.Errorf("%q is not one of %s", v, strings.Join(vals, ", "))
		}
	}
	return nil
}

// --- evaluating -------------------------------------------------------------

// evalResult is the outcome of one (possibly partial) condition evaluation.
type evalResult struct {
	match   bool
	unknown []int // llm variables the answer still depends on, ascending
	hits    []Hit
}

func (r *Rule) eval(ce CondEnv, answers map[int]any) (evalResult, error) {
	st := &evalState{ce: &ce}
	vars := ce.vars()
	var unknown []*cel.AttributePatternType
	for i := range r.Questions {
		if v, ok := answers[i]; ok {
			vars[llmVar(i)] = v
		} else {
			unknown = append(unknown, cel.AttributePattern(llmVar(i)))
		}
	}
	pv, err := cel.PartialVars(vars, unknown...)
	if err != nil {
		return evalResult{}, err
	}
	act, err := cel.FunctionVars(pv, st.funcs())
	if err != nil {
		return evalResult{}, err
	}
	val, _, err := r.prog.Eval(act)
	if err != nil {
		return evalResult{}, celErr(err)
	}
	if u, ok := val.(*types.Unknown); ok {
		var out []int
		for _, id := range u.IDs() {
			if n, ok := r.llmByID(id); ok {
				out = append(out, n)
			}
		}
		sort.Ints(out)
		return evalResult{unknown: slices.Compact(out), hits: st.hits}, nil
	}
	b, ok := val.(types.Bool)
	if !ok {
		return evalResult{}, fmt.Errorf("the condition gave %s, not bool", val.Type().TypeName())
	}
	return evalResult{match: bool(b), hits: st.hits}, nil
}

// Eval evaluates the condition with every llm answer supplied. It is what the
// gate runs to re-check a rule against a fresh capture.
func (r *Rule) Eval(ce CondEnv, answers map[int]any) (bool, []Hit, error) {
	res, err := r.eval(ce, answers)
	if err != nil {
		return false, nil, err
	}
	if len(res.unknown) > 0 {
		return false, nil, fmt.Errorf("no answer for llm question %d", res.unknown[0])
	}
	return res.match, sortedHits(res.hits), nil
}

func sortedHits(h []Hit) []Hit {
	slices.SortStableFunc(h, func(a, b Hit) int { return a.Row - b.Row })
	return h
}

// EvalArgs evaluates the action arguments, fills the defaults and checks the
// enum values.
func (r *Rule) EvalArgs(ce CondEnv) (map[string]any, error) {
	st := &evalState{ce: &ce}
	act, err := cel.FunctionVars(ce.vars(), st.funcs())
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	switch r.Action {
	case "type":
		out["enter"] = true
	case "answer":
		out["confirm"] = false
	case "popup":
		out["target"] = "source"
	case "run":
		out["show"] = "popup"
	}
	for name, prg := range r.args {
		val, _, err := prg.Eval(act)
		if err != nil {
			return nil, fmt.Errorf("argument %s: %w", name, celErr(err))
		}
		var native any
		switch actionSpecs[r.Action][name].typ.Kind() {
		case cel.StringKind:
			native, err = val.ConvertToNative(reflect.TypeOf(""))
		case cel.BoolKind:
			native, err = val.ConvertToNative(reflect.TypeOf(false))
		default:
			native, err = val.ConvertToNative(reflect.TypeOf([]string{}))
		}
		if err != nil {
			return nil, fmt.Errorf("argument %s: %w", name, err)
		}
		if vals, ok := enumArgs[r.Action+"."+name]; ok && !slices.Contains(vals, native.(string)) {
			return nil, fmt.Errorf("argument %s: %q is not one of %s", name, native, strings.Join(vals, ", "))
		}
		out[name] = native
	}
	return out, nil
}

// llmByID maps the expression ID of an `__llm_<n>` variable back to n.
func (r *Rule) llmByID(id int64) (int, bool) {
	n, ok := r.llmIDs[id]
	return n, ok
}

// --- text helpers shared with the gate ---------------------------------------

// Normalize removes box-drawing characters (U+2500-U+257F) and collapses runs
// of whitespace, so a prompt redrawn with another border or width compares equal.
func Normalize(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 0x2500 && r <= 0x257F {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Digest is the SHA-256 (hex) of the normalized rows from..to (inclusive,
// clamped to rows).
func Digest(rows []string, from, to int) string {
	from, to = max(from, 0), min(to, len(rows)-1)
	h := sha256.New()
	for i := from; i <= to; i++ {
		h.Write([]byte(Normalize(rows[i])))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}
