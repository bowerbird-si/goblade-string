package stringblade

import "github.com/bowerbird-si/goblade"

type boundedLoader struct {
	limit  int
	loader goblade.Loader
}

func (l boundedLoader) Load(name string) (goblade.Source, error) {
	source, err := l.loader.Load(name)
	if err != nil {
		return goblade.Source{}, err
	}
	if len(source.Text) > l.limit {
		return goblade.Source{}, errIncludedViewBytes
	}
	return source, nil
}

func (l boundedLoader) Exists(name string) bool { return l.loader.Exists(name) }
