package stringblade

import "github.com/bowerbird-si/goblade"

// Limits bounds each trusted render. Zero fields inherit DefaultLimits.
type Limits struct {
	TemplateBytes, IncludedViewBytes, DataBytes, RequestBytes, OutputBytes int
	Depth, Iterations, Expansion, Work                                     int
}

// DefaultLimits returns the default trusted render budgets.
func DefaultLimits() Limits {
	return Limits{
		TemplateBytes: 256 << 10, IncludedViewBytes: 256 << 10,
		DataBytes: 256 << 10, RequestBytes: 256 << 10, OutputBytes: 1 << 20,
		Depth: 64, Iterations: 20_000, Expansion: 100_000, Work: 1 << 27,
	}
}

func (l *Limits) fill() bool {
	d := DefaultLimits()
	for p, fallback := range map[*int]int{
		&l.TemplateBytes: d.TemplateBytes, &l.IncludedViewBytes: d.IncludedViewBytes,
		&l.DataBytes: d.DataBytes, &l.RequestBytes: d.RequestBytes, &l.OutputBytes: d.OutputBytes,
		&l.Depth: d.Depth, &l.Iterations: d.Iterations, &l.Expansion: d.Expansion, &l.Work: d.Work,
	} {
		if *p < 0 {
			return false
		}
		if *p == 0 {
			*p = fallback
		}
	}
	return true
}

func (l Limits) bladeOptions() []goblade.Option {
	return []goblade.Option{
		goblade.MaxSourceBytes(max(l.TemplateBytes, l.IncludedViewBytes)),
		goblade.MaxParseDepth(l.Depth), goblade.MaxDepth(l.Depth),
		goblade.MaxDataDepth(l.Depth), goblade.MaxOutputBytes(l.OutputBytes),
		goblade.MaxIterations(l.Iterations), goblade.MaxExpansion(l.Expansion), goblade.MaxWork(l.Work),
	}
}
