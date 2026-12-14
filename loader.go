package stringblade

import (
	"fmt"

	"github.com/bowerbird-si/goblade"
)

type boundedLoader struct {
	limit  int
	loader goblade.Loader
}

func (l boundedLoader) Load(name string) (goblade.Source, error) {
	source, err := l.loader.Load(name)
	if err != nil {
		return goblade.Source{}, fmt.Errorf("%w: %w", errLoaderFailed, err)
	}
	if len(source.Text) > l.limit {
		return goblade.Source{}, errIncludedViewBytes
	}
	return source, nil
}

func (l boundedLoader) Exists(name string) bool { return l.loader.Exists(name) }

type rootLoader struct {
	rootView string
	source   string
	app      boundedLoader
}

func (l rootLoader) Load(name string) (goblade.Source, error) {
	if name == l.rootView {
		return goblade.Source{Name: l.rootView, Text: l.source}, nil
	}
	return l.app.Load(name)
}

func (l rootLoader) Exists(name string) bool {
	if name == l.rootView {
		return true
	}
	return l.app.Exists(name)
}
