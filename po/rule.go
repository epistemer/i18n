package po

import (
	"errors"
	"strconv"
	"strings"

	"github.com/epistemer/i18n/internal/plural"
)

// Limits on a file's plural rule. The longest one that tools write is about
// 300 bytes and six levels deep.
const (
	maxRule  = 2000
	maxDepth = 100
)

var errRule = errors.New("not a plural rule")

// expr is a rule, or a part of one: C's arithmetic on unsigned numbers. It
// gives false when a division by zero makes it mean nothing.
type expr func(n uint64) (uint64, bool)

// parseRule reads a Plural-Forms field: nplurals=2; plural=(n != 1);
func parseRule(field string) (count int, rule expr, err error) {
	if len(field) > maxRule {
		return 0, nil, errRule
	}
	for part := range strings.SplitSeq(field, ";") {
		name, value, _ := strings.Cut(part, "=")
		switch strings.TrimSpace(name) {
		case "nplurals":
			if count, err = strconv.Atoi(strings.TrimSpace(value)); err != nil || count < 1 || count > plural.Count {
				return 0, nil, errRule
			}
		case "plural":
			p := parser{s: value}
			if rule, err = p.ternary(0); err != nil {
				return 0, nil, err
			}
			if p.peek() != "" {
				return 0, nil, errRule
			}
		}
	}
	if count == 0 || rule == nil {
		return 0, nil, errRule
	}
	return count, rule, nil
}

// parser is a recursive descent over C's expressions, as far as gettext takes
// them.
type parser struct{ s string }

// peek returns the next token without taking it, or "" at the end.
func (p *parser) peek() string {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return ""
	}
	if len(p.s) > 1 {
		switch two := p.s[:2]; two {
		case "||", "&&", "==", "!=", "<=", ">=":
			return two
		}
	}
	i := 0
	for i < len(p.s) && p.s[i] >= '0' && p.s[i] <= '9' {
		i++
	}
	return p.s[:max(i, 1)]
}

func (p *parser) take(token string) bool {
	if p.peek() != token {
		return false
	}
	p.s = p.s[len(token):]
	return true
}

func (p *parser) ternary(depth int) (expr, error) {
	if depth > maxDepth {
		return nil, errRule
	}
	cond, err := p.binary(0, depth+1)
	if err != nil || !p.take("?") {
		return cond, err
	}
	yes, err := p.ternary(depth + 1)
	if err != nil {
		return nil, err
	}
	if !p.take(":") {
		return nil, errRule
	}
	no, err := p.ternary(depth + 1)
	if err != nil {
		return nil, err
	}
	return func(n uint64) (uint64, bool) {
		c, ok := cond(n)
		if !ok {
			return 0, false
		}
		if c != 0 {
			return yes(n)
		}
		return no(n)
	}, nil
}

// levels are the binary operators, those that bind least first.
var levels = [][]string{{"||"}, {"&&"}, {"==", "!="}, {"<=", ">=", "<", ">"}, {"+", "-"}, {"*", "/", "%"}}

func (p *parser) binary(level, depth int) (expr, error) {
	if level == len(levels) {
		return p.unary(depth)
	}
	left, err := p.binary(level+1, depth)
	if err != nil {
		return nil, err
	}
	for {
		op := ""
		for _, x := range levels[level] {
			if p.take(x) {
				op = x
				break
			}
		}
		if op == "" {
			return left, nil
		}
		right, err := p.binary(level+1, depth)
		if err != nil {
			return nil, err
		}
		a := left
		left = func(n uint64) (uint64, bool) {
			x, ok := a(n)
			if !ok {
				return 0, false
			}
			// C doesn't look at the right side of these two when the left settles it.
			if op == "||" && x != 0 {
				return 1, true
			}
			if op == "&&" && x == 0 {
				return 0, true
			}
			y, ok := right(n)
			if !ok {
				return 0, false
			}
			return apply(op, x, y)
		}
	}
}

func apply(op string, x, y uint64) (uint64, bool) {
	var is bool
	switch op {
	case "+":
		return x + y, true
	case "-":
		return x - y, true
	case "*":
		return x * y, true
	case "/", "%":
		if y == 0 {
			return 0, false
		}
		if op == "/" {
			return x / y, true
		}
		return x % y, true
	case "||", "&&":
		is = y != 0 // x is settled
	case "==":
		is = x == y
	case "!=":
		is = x != y
	case "<=":
		is = x <= y
	case ">=":
		is = x >= y
	case "<":
		is = x < y
	case ">":
		is = x > y
	}
	if is {
		return 1, true
	}
	return 0, true
}

func (p *parser) unary(depth int) (expr, error) {
	if depth > maxDepth {
		return nil, errRule
	}
	switch token := p.peek(); {
	case p.take("!"):
		x, err := p.unary(depth + 1)
		if err != nil {
			return nil, err
		}
		return func(n uint64) (uint64, bool) {
			v, ok := x(n)
			if v == 0 {
				return 1, ok
			}
			return 0, ok
		}, nil
	case p.take("("):
		x, err := p.ternary(depth + 1)
		if err != nil {
			return nil, err
		}
		if !p.take(")") {
			return nil, errRule
		}
		return x, nil
	case p.take("n"):
		return func(n uint64) (uint64, bool) { return n, true }, nil
	default:
		v, err := strconv.ParseUint(token, 10, 64)
		if err != nil {
			return nil, errRule
		}
		p.take(token)
		return func(uint64) (uint64, bool) { return v, true }, nil
	}
}

// match finds which msgstr of a file holds each form of a language, by the
// numbers the forms are for: a tool that saves a file may write a rule of its
// own, with the forms in another order. It gives false when the rule puts two
// numbers of one form in different places, or one outside the count.
func match(count int, rule expr, lang *plural.Rules) (index [plural.Count]int, ok bool) {
	for i := range index {
		index[i] = -1
	}
	check := func(n uint64) bool {
		i, ok := rule(n)
		if !ok || i >= uint64(count) {
			return false
		}
		at := &index[lang.Form(n)]
		if *at < 0 {
			*at = int(i)
		}
		return *at == int(i)
	}
	for n := range uint64(1201) {
		if !check(n) {
			return index, false
		}
	}
	// Larger ones that some language tells apart. Exact millions aren't tried:
	// some tools' rules have a form for them that this package folds away.
	for _, n := range []uint64{
		2_000, 3_000, 10_000, 20_000, 21_000, 40_000, 60_000, 80_000, 100_000, 100_001, 101_000,
		120_000, 140_000, 160_000, 180_000, 200_000, 300_000, 1_100_000, 1_140_000, 1_200_000,
	} {
		if !check(n) {
			return index, false
		}
	}
	for _, u := range lang.Uses {
		if index[u.Form] < 0 {
			return index, false // no number above is for it
		}
	}
	return index, true
}
