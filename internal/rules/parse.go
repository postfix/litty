// Package rules parses and evaluates litty's .rules files: a name, options,
// a CEL condition and one action per rule.
package rules

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ValueKind is the lexical kind of an option value.
type ValueKind int

const (
	KindString ValueKind = iota
	KindNumber
	KindDuration
	KindBool
	KindName
)

// Value is one option value. Str holds a string or a name.
type Value struct {
	Kind ValueKind
	Str  string
	Num  float64
	Dur  time.Duration
	Bool bool
}

// Option is one `name: value` pair of a rule header.
type Option struct {
	Name      string
	Val       Value
	Line, Col int
}

// Arg is one `name=CEL` argument of an action. Expr is the trimmed CEL text.
type Arg struct {
	Name      string
	Expr      string
	Line, Col int
}

// RuleSrc is a parsed but not yet compiled rule.
type RuleSrc struct {
	Name      string
	Line      int
	Options   map[string]Option
	Cond      string
	CondLine  int // position of the first byte after "{"
	CondCol   int
	Action    string
	ActionPos [2]int // line, column of the action name
	Args      []Arg
}

// ParseError is a syntax or option error with its position (1-based).
type ParseError struct {
	Line, Col int
	Msg       string
}

func (e *ParseError) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Msg) }

// optionKinds lists every option and the value kinds it accepts.
var optionKinds = map[string][]ValueKind{
	"priority":       {KindNumber},
	"cooldown":       {KindDuration},
	"stop":           {KindBool},
	"input":          {KindName},
	"program":        {KindName, KindString},
	"cursor_line":    {KindString},
	"prompt_rows":    {KindNumber},
	"footer_rows":    {KindNumber},
	"option_line":    {KindString},
	"model":          {KindString},
	"threshold":      {KindNumber},
	"min_prompt_age": {KindNumber},
	"allow_dont_ask": {KindBool},
	"dry_run":        {KindBool},
}

// actionArgs lists every action and its argument names.
var actionArgs = map[string][]string{
	"type":   {"text", "enter"},
	"keys":   {"keys"},
	"answer": {"label", "key", "confirm"},
	"popup":  {"text", "target"},
	"run":    {"argv", "show"},
}

type parser struct {
	src  []byte
	pos  int
	line []int // byte offset of the start of each line
}

func newParser(src []byte) *parser {
	p := &parser{src: src, line: []int{0}}
	for i, c := range src {
		if c == '\n' {
			p.line = append(p.line, i+1)
		}
	}
	return p
}

// lc converts a byte offset to a 1-based line and column (in bytes).
func (p *parser) lc(off int) (int, int) {
	lo, hi := 0, len(p.line)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if p.line[mid] <= off {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo + 1, off - p.line[lo] + 1
}

func (p *parser) errAt(off int, format string, a ...any) error {
	l, c := p.lc(off)
	return &ParseError{l, c, fmt.Sprintf(format, a...)}
}

// skip passes whitespace and `#` comments.
func (p *parser) skip() {
	for p.pos < len(p.src) {
		switch c := p.src[p.pos]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case c == '#':
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func isNameStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool     { return c >= '0' && c <= '9' }

func (p *parser) name() (string, int, bool) {
	start := p.pos
	if p.pos >= len(p.src) || !isNameStart(p.src[p.pos]) {
		return "", start, false
	}
	for p.pos < len(p.src) && (isNameStart(p.src[p.pos]) || isDigit(p.src[p.pos])) {
		p.pos++
	}
	return string(p.src[start:p.pos]), start, true
}

func (p *parser) expect(c byte, what string) error {
	p.skip()
	if p.pos >= len(p.src) || p.src[p.pos] != c {
		return p.errAt(p.pos, "expected %s", what)
	}
	p.pos++
	return nil
}

// str reads a double-quoted STRING with Go escapes.
func (p *parser) str() (string, error) {
	start := p.pos
	if p.pos >= len(p.src) || p.src[p.pos] != '"' {
		return "", p.errAt(p.pos, "expected a double-quoted string")
	}
	p.pos++
	for p.pos < len(p.src) && p.src[p.pos] != '"' && p.src[p.pos] != '\n' {
		if p.src[p.pos] == '\\' {
			p.pos++
		}
		p.pos++
	}
	if p.pos >= len(p.src) || p.src[p.pos] != '"' {
		return "", p.errAt(start, "unterminated string")
	}
	p.pos++
	s, err := strconv.Unquote(string(p.src[start:p.pos]))
	if err != nil {
		return "", p.errAt(start, "bad string: %v", err)
	}
	return s, nil
}

// value reads an option value: STRING, NUMBER, DURATION, BOOL or NAME.
func (p *parser) value() (Value, error) {
	p.skip()
	if p.pos >= len(p.src) {
		return Value{}, p.errAt(p.pos, "expected an option value")
	}
	c := p.src[p.pos]
	switch {
	case c == '"':
		s, err := p.str()
		return Value{Kind: KindString, Str: s}, err
	case isDigit(c) || c == '-':
		start := p.pos
		p.pos++
		for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
			p.pos++
		}
		if p.pos+1 < len(p.src) && p.src[p.pos] == '.' && isDigit(p.src[p.pos+1]) {
			p.pos++
			for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
				p.pos++
			}
		}
		numEnd := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= 'a' && p.src[p.pos] <= 'z' {
			p.pos++
		}
		n, err := strconv.ParseFloat(string(p.src[start:numEnd]), 64)
		if err != nil {
			return Value{}, p.errAt(start, "bad number")
		}
		if p.pos == numEnd {
			return Value{Kind: KindNumber, Num: n}, nil
		}
		d, err := time.ParseDuration(string(p.src[start:p.pos]))
		if err != nil {
			return Value{}, p.errAt(start, "bad duration %q", p.src[start:p.pos])
		}
		return Value{Kind: KindDuration, Dur: d}, nil
	}
	n, off, ok := p.name()
	if !ok {
		return Value{}, p.errAt(p.pos, "expected an option value")
	}
	_ = off
	switch n {
	case "true", "false":
		return Value{Kind: KindBool, Bool: n == "true"}, nil
	}
	return Value{Kind: KindName, Str: n}, nil
}

func kindOK(kinds []ValueKind, k ValueKind) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}

func (p *parser) options(rs *RuleSrc) error {
	for {
		p.skip()
		n, off, ok := p.name()
		if !ok {
			return p.errAt(p.pos, "expected an option name")
		}
		kinds, known := optionKinds[n]
		if !known {
			return p.errAt(off, "unknown option %q", n)
		}
		if _, dup := rs.Options[n]; dup {
			return p.errAt(off, "duplicate option %q", n)
		}
		if err := p.expect(':', "':'"); err != nil {
			return err
		}
		p.skip()
		vpos := p.pos
		v, err := p.value()
		if err != nil {
			return err
		}
		if !kindOK(kinds, v.Kind) {
			return p.errAt(vpos, "option %q: wrong value type", n)
		}
		if err := checkOptionValue(n, v); err != nil {
			return p.errAt(vpos, "%v", err)
		}
		l, c := p.lc(off)
		rs.Options[n] = Option{Name: n, Val: v, Line: l, Col: c}
		p.skip()
		if p.pos < len(p.src) && p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		return p.expect(']', "',' or ']'")
	}
}

// checkOptionValue applies the range rules that depend on the option name.
func checkOptionValue(name string, v Value) error {
	switch name {
	case "priority", "prompt_rows", "footer_rows":
		if v.Num != float64(int(v.Num)) {
			return fmt.Errorf("option %q must be an integer", name)
		}
		if name != "priority" && v.Num < 0 {
			return fmt.Errorf("option %q must not be negative", name)
		}
	case "min_prompt_age":
		// The gate waits at most as long as its typing wait.
		if v.Num < 0 || v.Num > 30 {
			return fmt.Errorf("option %q must be between 0 and 30 seconds", name)
		}
	case "threshold":
		if v.Num <= 0 || v.Num > 1 {
			return fmt.Errorf("option %q must be in (0, 1]", name)
		}
	case "cooldown":
		if v.Dur < 0 {
			return fmt.Errorf("option %q must not be negative", name)
		}
	case "input":
		if v.Str != "new_lines" && v.Str != "screen" {
			return fmt.Errorf("option %q must be new_lines or screen", name)
		}
	}
	return nil
}

// cel scans CEL text from p.pos up to, but not including, the first byte at
// depth 0 for which end returns true. It tracks (), [] and {} nesting, skips
// strings (plain, raw, triple-quoted; backslash escapes skipped) and `//`
// comments. It returns the text and the offset where it began.
func (p *parser) cel(end func(c byte) bool) (string, int, error) {
	start := p.pos
	var stack []byte
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == '"' || c == '\'':
			if err := p.skipString(c); err != nil {
				return "", start, err
			}
			continue
		case c == '/' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '/':
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
			continue
		case len(stack) == 0 && end(c):
			return string(p.src[start:p.pos]), start, nil
		case c == '(' || c == '[' || c == '{':
			stack = append(stack, c)
		case c == ')' || c == ']' || c == '}':
			if len(stack) == 0 {
				return "", start, p.errAt(p.pos, "unbalanced %q", c)
			}
			open := stack[len(stack)-1]
			if !(open == '(' && c == ')' || open == '[' && c == ']' || open == '{' && c == '}') {
				return "", start, p.errAt(p.pos, "mismatched %q", c)
			}
			stack = stack[:len(stack)-1]
		}
		p.pos++
	}
	return "", start, p.errAt(start, "unterminated expression")
}

// skipString advances past the string literal that starts at p.pos.
func (p *parser) skipString(q byte) error {
	start := p.pos
	triple := p.pos+2 < len(p.src) && p.src[p.pos+1] == q && p.src[p.pos+2] == q
	if triple {
		p.pos += 3
	} else {
		p.pos++
	}
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == '\\':
			p.pos += 2
		case c == q && !triple:
			p.pos++
			return nil
		case c == q && p.pos+2 < len(p.src) && p.src[p.pos+1] == q && p.src[p.pos+2] == q:
			p.pos += 3
			return nil
		case c == '\n' && !triple:
			return p.errAt(start, "unterminated string")
		default:
			p.pos++
		}
	}
	return p.errAt(start, "unterminated string")
}

func (p *parser) rule() (RuleSrc, error) {
	rs := RuleSrc{Options: map[string]Option{}}
	kw, off, _ := p.name()
	if kw != "rule" {
		return rs, p.errAt(off, "expected \"rule\"")
	}
	p.skip()
	npos := p.pos
	name, err := p.str()
	if err != nil {
		return rs, err
	}
	if name == "" {
		return rs, p.errAt(npos, "empty rule name")
	}
	rs.Name = name
	rs.Line, _ = p.lc(off)
	p.skip()
	if p.pos < len(p.src) && p.src[p.pos] == '[' {
		p.pos++
		if err := p.options(&rs); err != nil {
			return rs, err
		}
	}
	if err := p.expect('{', "'{'"); err != nil {
		return rs, err
	}
	cond, cstart, err := p.cel(func(c byte) bool { return c == '}' })
	if err != nil {
		return rs, err
	}
	rs.Cond = cond
	rs.CondLine, rs.CondCol = p.lc(cstart)
	p.pos++ // the closing brace
	p.skip()
	if !strings.HasPrefix(string(p.src[p.pos:min(p.pos+2, len(p.src))]), "->") {
		return rs, p.errAt(p.pos, "expected '->'")
	}
	p.pos += 2
	p.skip()
	an, aoff, ok := p.name()
	if !ok {
		return rs, p.errAt(p.pos, "expected an action name")
	}
	argNames, known := actionArgs[an]
	if !known {
		return rs, p.errAt(aoff, "unknown action %q", an)
	}
	rs.Action = an
	rs.ActionPos[0], rs.ActionPos[1] = p.lc(aoff)
	if err := p.expect('(', "'('"); err != nil {
		return rs, err
	}
	p.skip()
	if p.pos < len(p.src) && p.src[p.pos] == ')' {
		p.pos++
		return rs, nil
	}
	for {
		p.skip()
		n, noff, ok := p.name()
		if !ok {
			return rs, p.errAt(p.pos, "expected an argument name")
		}
		valid := false
		for _, a := range argNames {
			valid = valid || a == n
		}
		if !valid {
			return rs, p.errAt(noff, "action %q has no argument %q", an, n)
		}
		for _, a := range rs.Args {
			if a.Name == n {
				return rs, p.errAt(noff, "duplicate argument %q", n)
			}
		}
		if err := p.expect('=', "'='"); err != nil {
			return rs, err
		}
		expr, estart, err := p.cel(func(c byte) bool { return c == ',' || c == ')' })
		if err != nil {
			return rs, err
		}
		l, c := p.lc(noff)
		_ = estart
		rs.Args = append(rs.Args, Arg{Name: n, Expr: strings.TrimSpace(expr), Line: l, Col: c})
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		p.pos++ // ')'
		return rs, nil
	}
}

// Parse parses the text of one .rules file. Errors carry line and column.
func Parse(src []byte) ([]RuleSrc, error) {
	p := newParser(src)
	var out []RuleSrc
	for {
		p.skip()
		if p.pos >= len(p.src) {
			return out, nil
		}
		r, err := p.rule()
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
}
