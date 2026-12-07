package daemon

import (
	"errors"
	"strconv"
)

// leaf is one pane cell of a tmux layout.
type leaf struct {
	pane string // "%<number>"
	w, h int
}

// parseLayout reads tmux's layout grammar: "<checksum>,<cell>", where a cell
// is "WxH,X,Y" followed by ",<pane number>" for a pane, or by "{...}" (side by
// side) or "[...]" (stacked) around comma-separated cells. The checksum is
// not verified: tmux produced the string.
func parseLayout(s string) ([]leaf, error) {
	p := layoutParser{s: s}
	for p.i < len(s) && s[p.i] != ',' {
		p.i++
	}
	if p.i == 0 || p.i >= len(s) {
		return nil, errors.New("layout: no checksum")
	}
	p.i++
	if err := p.cell(); err != nil {
		return nil, err
	}
	if p.i != len(s) {
		return nil, errors.New("layout: trailing text")
	}
	return p.leaves, nil
}

type layoutParser struct {
	s      string
	i      int
	leaves []leaf
}

func (p *layoutParser) num() (int, error) {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if start == p.i {
		return 0, errors.New("layout: number expected")
	}
	return strconv.Atoi(p.s[start:p.i])
}

func (p *layoutParser) expect(c byte) error {
	if p.i >= len(p.s) || p.s[p.i] != c {
		return errors.New("layout: " + string(c) + " expected")
	}
	p.i++
	return nil
}

func (p *layoutParser) cell() error {
	w, err := p.num()
	if err != nil {
		return err
	}
	if err := p.expect('x'); err != nil {
		return err
	}
	h, err := p.num()
	if err != nil {
		return err
	}
	for range 2 { // ",X" and ",Y"
		if err := p.expect(','); err != nil {
			return err
		}
		if _, err := p.num(); err != nil {
			return err
		}
	}
	if p.i >= len(p.s) {
		return errors.New("layout: cell has no pane number or children")
	}
	switch p.s[p.i] {
	case ',':
		p.i++
		n, err := p.num()
		if err != nil {
			return err
		}
		p.leaves = append(p.leaves, leaf{"%" + strconv.Itoa(n), w, h})
		return nil
	case '{', '[':
		closer := byte('}')
		if p.s[p.i] == '[' {
			closer = ']'
		}
		p.i++
		for {
			if err := p.cell(); err != nil {
				return err
			}
			if p.i < len(p.s) && p.s[p.i] == ',' {
				p.i++
				continue
			}
			return p.expect(closer)
		}
	}
	return errors.New("layout: unexpected character")
}
