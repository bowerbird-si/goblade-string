package stringblade

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/goblade/translate"
)

type conformanceCase struct {
	ID                          string
	PHP, Rust                   *string
	Data, Setup, Model, Options map[string]any
	Views                       map[string]string
	RustViews                   map[string]string `json:"rust_views"`
}

type phpFailure struct{ Class, Message string }

type phpFixture struct {
	Out          *string
	Exit         *int
	Error        *phpFailure
	First        *string
	Key, Name    *string
	Expired      map[string]bool
	EffectiveTTL any `json:"effective_ttl"`
}

type fixtureModel struct {
	table, id string
	at        int64
	dated     bool
	fields    map[string]any
}

func (m fixtureModel) Table() string                 { return m.table }
func (m fixtureModel) ID() string                    { return m.id }
func (m fixtureModel) UpdatedAt() (int64, bool)      { return m.at, m.dated }
func (m fixtureModel) Field(k string) (string, bool) { s, ok := m.fields[k].(string); return s, ok }

func textValue(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func object(v any) map[string]any                 { m, _ := v.(map[string]any); return m }

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestConformance(t *testing.T) {
	seen := map[string]bool{}
	for _, group := range []string{"blade", "db", "string"} {
		var cases []conformanceCase
		var oracle struct{ Cases map[string]phpFixture }
		readJSON(t, "testdata/cases/"+group+".json", &cases)
		readJSON(t, "testdata/conformance/"+group+".json", &oracle)
		if len(cases) != len(oracle.Cases) {
			t.Fatalf("%s: %d inputs, %d fixtures", group, len(cases), len(oracle.Cases))
		}
		for _, c := range cases {
			f, ok := oracle.Cases[c.ID]
			if !ok || seen[c.ID] {
				t.Fatalf("missing or duplicate fixture %q", c.ID)
			}
			seen[c.ID] = true
			t.Run(c.ID, func(t *testing.T) { checkFixture(t, c, f, group) })
		}
	}
	if len(seen) != 165 {
		t.Fatalf("replayed %d fixtures, want 165", len(seen))
	}
}

func fixtureSource(c conformanceCase) string {
	switch c.ID {
	case "blade.loops-for":
		return "@for(i := 1; i <= 3; i++)[{{ i }}]@endfor"
	case "blade.loops-foreach":
		return "@foreach(item in items){{ loop.Iteration }}={{ item }};@endforeach"
	case "blade.loops-while":
		return "@let(n := 2)@while(n > 0){{ n }}@code(n--)@endwhile"
	case "blade.class-style-attributes":
		return `<input @class({base: true, active: yes}) @style({'display: block': true, 'color: red': yes}) @checked(yes) @selected(no) @disabled(yes) @readonly(no) @required(yes)>`
	case "blade.helpers-forms":
		return `<input type="hidden" name="_token" value="{{ request.session_token }}" autocomplete="off">|<input type="hidden" name="_method" value="PATCH">`
	case "blade.helpers-auth-can-env":
		return "@if(request.user != nil)member @else guest @endif  @if(request.abilities.edit)edit @endif @if(request.environment == 'production')prod @endif"
	case "blade.helpers-guest":
		return "@if(request.user ?? false)member @else guest @endif"
	case "blade.helpers-error", "string.view.with-errors":
		return "{{ request.errors.email[0] }}"
	case "string.custom-conditions-string-only":
		return "@oracleOpen(hour)open @else closed @endoracleOpen"
	case "string.helpers":
		return "{{ upper(word) }}"
	case "db.array-access", "string.view.array-access":
		return "{{ test ?? 'empty' }}"
	case "string.view.get-data":
		return "{{ word }}"
	case "string.compiler.compile-string", "string.compiler.set-view-data":
		return "Hi {{ word }}"
	case "string.compiler.echo-format":
		return "{{ upper(word) }}"
	case "string.compiler.custom-tags":
		return "[[ word ]]|<% word %>|(( word ))"
	case "db.compiler-copied-tags-extension":
		return "ORIGINAL << word >>"
	case "db.cache.expiry-invalid-date":
		return "body"
	}
	if c.Rust != nil {
		return *c.Rust
	}
	if c.PHP != nil {
		return *c.PHP
	}
	return ""
}

func directiveUpper(ctx *goblade.DirectiveContext) (goblade.HTML, error) {
	return goblade.TrustedHTML(strings.ToUpper(fmt.Sprint(ctx.Args[0].Value))), nil
}

func checkFixture(t *testing.T, c conformanceCase, f phpFixture, group string) {
	now := time.Unix(1_796_378_400, 0)
	loaderViews := make(map[string]string)
	for _, layer := range []map[string]string{c.Views, c.RustViews} {
		for name, source := range layer {
			loaderViews[name] = source
		}
	}
	for name, source := range loaderViews {
		if (c.ID == "blade.components-directive-slot" || c.ID == "blade.components-anonymous-props") && name == "components.card" {
			loaderViews[name] = strings.NewReplacer("slot.trim()", "slot", "title: String = 'Default'", "{title: 'Default'}").Replace(source)
		}
	}
	var bladeOpts []goblade.Option
	var engineExtraOpts []Option
	switch c.ID {
	case "db.compiler-copied-directive", "string.custom-directives", "string.config.autoload-directives-enabled":
		bladeOpts = append(bladeOpts, goblade.WithDirectiveFunc("oracleUpper", directiveUpper))
	case "string.custom-conditions-both", "string.custom-conditions-string-only":
		bladeOpts = append(bladeOpts, goblade.WithCondition("oracleOpen", func(ctx *goblade.DirectiveContext) (bool, error) { return fmt.Sprint(ctx.Args[0].Value) == "12", nil }))
	case "string.compiler.extend", "db.compiler-copied-tags-extension":
		bladeOpts = append(bladeOpts, goblade.WithPrecompiler(func(src goblade.Source) (string, error) {
			return strings.ReplaceAll(strings.ReplaceAll(src.Text, "ORIGINAL", "EXTENDED"), "<< word >>", "{{ word }}"), nil
		}))
	case "string.composers":
		name := NewTemplate(fixtureSource(c)).Name()
		engineExtraOpts = append(engineExtraOpts,
			WithCreator(name, func(ctx goblade.ViewContext) (map[string]any, error) { return object(c.Setup["creator"]), nil }),
			WithComposer(name, func(ctx goblade.ViewContext) (map[string]any, error) { return object(c.Setup["composer"]), nil }))
	case "blade.helpers-translation":
		translator, err := translate.New("en", "en", translate.MemoryLoader{"en/oracle.json": map[string]any{"welcome": "Welcome"}})
		if err != nil {
			t.Fatal(err)
		}
		bladeOpts = append(bladeOpts, goblade.WithTranslator(translator))
	}
	if envMap := object(c.Setup["env"]); envMap != nil {
		if raw := textValue(envMap, "STRING_BLADE_CACHE_TIMEOUT"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				t.Fatal(err)
			}
			engineExtraOpts = append(engineExtraOpts, WithDefaultTTL(time.Duration(n)*time.Second))
		}
	}
	defaultField := textValue(c.Options, "model_default_field")
	dbCache, _ := c.Options["cache"].(bool)
	engineOpts := []Option{
		WithLoader(goblade.MemoryLoader(loaderViews)), WithClock(func() time.Time { return now }),
		WithStrictMissingKeys(true), WithShared(object(c.Setup["shared"])),
		WithDBOptions(DBOptions{DefaultField: defaultField, Cache: dbCache}), WithBladeOptions(bladeOpts...),
	}
	engineOpts = append(engineOpts, engineExtraOpts...)
	b, err := New(engineOpts...)
	if err != nil {
		t.Fatal(err)
	}
	source := fixtureSource(c)
	tpl := NewTemplate(source).WithRefKey(textValue(c.Setup, "templateRefKey"))
	if key, ok := c.Setup["cache_key"].(string); ok {
		tpl = tpl.WithCacheKey(key)
	}
	data := mergeData(c.Data)
	opts := []RenderOption{WithMergeData(object(c.Setup["merge_data"]))}
	switch c.ID {
	case "blade.helpers-auth-can-env", "blade.helpers-guest", "blade.helpers-forms", "blade.helpers-error", "string.view.with-errors":
		opts = append(opts, WithRequestData(mergeData(c.Setup, map[string]any{"environment": "production"})))
	case "string.helpers", "string.compiler.echo-format":
		data["upper"] = strings.ToUpper
	case "string.compiler.compile-string", "string.compiler.set-view-data":
		data["word"] = "value"
	case "string.data.renderables":
		fragment, err := b.RenderStr("<b>{{ title }}</b>", data)
		if err != nil {
			t.Fatal(err)
		}
		data["fragment"] = fragment
	case "string.view.with", "db.with":
		data = mergeData(data, object(c.Setup["with"]), map[string]any{"word": "fluent"})
	case "db.nest":
		fragment, err := b.RenderStr(loaderViews["fragment"], data)
		if err != nil {
			t.Fatal(err)
		}
		data["fragment"] = goblade.TrustedHTML(fragment)
	}
	switch raw := c.Setup["secondsTemplateCacheExpires"].(type) {
	case float64:
		tpl = tpl.WithTTL(time.Duration(raw) * time.Second)
	case string:
		if n, err := strconv.Atoi(raw); err == nil {
			tpl = tpl.WithTTL(time.Duration(n) * time.Second)
		}
	}
	switch c.ID {
	case "string.config.cache-timeout-null", "string.compiler.is-expired-compiler-default":
		tpl = tpl.WithTTL(0)
	}
	if f.EffectiveTTL != nil {
		effective := b.DefaultTTL()
		if tpl.TTL != nil {
			effective = *tpl.TTL
		}
		switch v := f.EffectiveTTL.(type) {
		case float64:
			if time.Duration(v)*time.Second != effective {
				t.Fatalf("effective TTL %v, PHP %v", effective, v)
			}
		case string:
			if strconv.Itoa(int(effective/time.Second)) != v {
				t.Fatalf("effective TTL %v, PHP %q", effective, v)
			}
		}
	}
	var render func() (string, error)
	var model fixtureModel
	var field string
	if group == "db" {
		model = readFixtureModel(t, c)
		explicitField := textValue(c.Options, "field")
		contentField := textValue(c.Options, "content_field")
		field = explicitField
		if field == "" {
			field = contentField
		}
		if field == "" {
			field = b.DBOptions().DefaultField
		}
		if _, ok := model.Field(field); ok {
			model.fields[field] = source
		}
		switch {
		case explicitField != "":
			render = func() (string, error) { return b.RenderDB(model, data, append(opts, WithField(explicitField))...) }
		case contentField != "":
			render = func() (string, error) { return b.RenderDBField(model, contentField, data, opts...) }
		default:
			render = func() (string, error) { return b.RenderDB(model, data, opts...) }
		}
		if c.ID == "db.cache.key-punctuation" {
			if f.Key == nil || *f.Key != "752dd5e8d709753bcddde248e4a2b84f" {
				t.Fatalf("PHP punctuation key missing or changed: %v", f.Key)
			}
			if got := DBCacheKey(model.table, field, model.id); got != "9bf8129a94dd8be558d34d860669d3f8" {
				t.Fatalf("key %s, want 9bf8129a94dd8be558d34d860669d3f8", got)
			}
		} else if f.Key != nil {
			if got := DBCacheKey(model.table, field, model.id); got != *f.Key {
				t.Fatalf("key %s, want %s", got, *f.Key)
			}
		}
	} else {
		render = func() (string, error) { return b.RenderTemplate(tpl, data, opts...) }
		if f.Key != nil && (c.PHP == nil || *c.PHP == source || tpl.CacheKey != "") {
			if got := tpl.EffectiveCacheKey(); got != *f.Key {
				t.Fatalf("key %s, PHP %s", got, *f.Key)
			}
		}
		if f.Name != nil && *f.Name != "StringViewTemplate" && c.PHP != nil && *c.PHP == source && tpl.Name() != *f.Name {
			t.Fatalf("name %s, PHP %s", tpl.Name(), *f.Name)
		}
	}
	operation := textValue(c.Setup, "operation")
	if operation == "reuse" {
		first, err := render()
		if err != nil || f.First == nil || first != *f.First {
			t.Fatalf("first = %q, %v; PHP %v", first, err, f.First)
		}
		checkExpiry(t, b, render, &now, c, f)
		if group == "db" {
			model.fields[field] = textValue(c.Setup, "second_rust")
		} else {
			tpl.Source = textValue(c.Setup, "second_rust")
		}
	}
	if operation == "expiry" && len(f.Expired) > 0 && f.Error == nil {
		checkExpiry(t, b, render, &now, c, f)
	}
	if c.ID == "string.view.render-sections" {
		sections, err := b.RenderSections("@section('body')Body @endsection", nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(sections)
		compareFixture(t, c.ID, string(out), err, f)
		return
	}
	out, err := render()
	compareFixture(t, c.ID, out, err, f)
}

func readFixtureModel(t *testing.T, c conformanceCase) fixtureModel {
	t.Helper()
	m := fixtureModel{table: textValue(c.Model, "table"), fields: mergeData(object(c.Model["fields"]))}
	switch id := c.Model["id"].(type) {
	case []any:
		parts := make([]string, len(id))
		for i, part := range id {
			parts[i] = fmt.Sprint(part)
		}
		m.id = strings.Join(parts, "_")
	case nil:
	default:
		m.id = fmt.Sprint(id)
	}
	if s := textValue(c.Model, "updated_at"); s != "" && c.ID != "db.cache.expiry-invalid-date" {
		at, err := time.Parse(time.DateTime, s)
		if err != nil {
			t.Fatal(err)
		}
		m.at, m.dated = at.Unix(), true
	}
	return m
}

func checkExpiry(t *testing.T, b *StringBlade, render func() (string, error), now *time.Time, c conformanceCase, f phpFixture) {
	t.Helper()
	age, _ := c.Setup["age"].(float64)
	if textValue(c.Setup, "operation") == "expiry" && c.ID != "string.compiler.is-expired-missing" {
		*now = now.Add(-time.Duration(age) * time.Second)
		if _, err := render(); err != nil {
			t.Fatal(err)
		}
	}
	*now = now.Add(time.Duration(age) * time.Second)
	force, _ := c.Setup["force"].(bool)
	b.SetForceRecompile(force)
	before := b.Stats().Compiles
	if _, err := render(); err != nil {
		t.Fatal(err)
	}
	expired := b.Stats().Compiles != before
	for _, key := range []string{"compiled", "checked", "before_second"} {
		if want, ok := f.Expired[key]; ok && expired != want {
			t.Fatalf("%s: expired %v, PHP %v", key, expired, want)
		}
	}
}

type expectedDivergence struct {
	out     string
	kind    error
	message string
	php     *phpFailure
	phpOut  *string
	phpExit *int
}

func compareFixture(t *testing.T, id, out string, err error, f phpFixture) {
	t.Helper()
	if d, ok := divergences[id]; ok {
		if d.php != nil {
			if f.Error == nil || *f.Error != *d.php {
				t.Fatalf("PHP error = %#v, want %#v", f.Error, d.php)
			}
		} else {
			if f.Error != nil {
				t.Fatalf("unexpected PHP error = %#v", f.Error)
			}
			if d.phpOut == nil {
				t.Fatalf("divergence %s must pin php or phpOut", id)
			}
			if f.Out == nil || *f.Out != *d.phpOut {
				t.Fatalf("PHP out = %v, want %q", f.Out, *d.phpOut)
			}
			if d.phpExit != nil {
				if f.Exit == nil || *f.Exit != *d.phpExit {
					t.Fatalf("PHP exit = %v, want %d", f.Exit, *d.phpExit)
				}
			} else if f.Exit != nil {
				t.Fatalf("unexpected PHP exit = %d", *f.Exit)
			}
		}
		if d.kind != nil {
			var bladeErr *goblade.Error
			message := ""
			if errors.As(err, &bladeErr) {
				message = bladeErr.Message
			}
			if !errors.Is(err, d.kind) || out != "" || message != d.message {
				t.Fatalf("render = %q, %v (message %q), want %v (%q)", out, err, message, d.kind, d.message)
			}
		} else if err != nil || out != d.out {
			t.Fatalf("render = %q, %v; want %q", out, err, d.out)
		}
		return
	}
	if f.Error != nil {
		t.Fatalf("unmapped PHP exception %#v; Go = %q, %v", f.Error, out, err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if f.Out == nil {
		t.Fatalf("fixture %s has neither output nor an exception", id)
	}
	if out != *f.Out {
		t.Fatalf("render = %q, PHP = %q", out, *f.Out)
	}
}
