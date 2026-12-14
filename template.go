package stringblade

import (
	"crypto/md5" // PHP-compatible display keys only.
	"encoding/hex"
	"time"
)

// Template holds a PHP StringView source and its cache settings. A nil TTL
// inherits the default. A pointer to zero disables reuse.
type Template struct {
	Source   string
	CacheKey string
	RefKey   string
	TTL      *time.Duration
	keySet   bool
}

// NewTemplate creates a template with the default cache settings.
func NewTemplate(source string) Template { return Template{Source: source} }

// WithCacheKey sets PHP's cache_key option.
func (t Template) WithCacheKey(key string) Template {
	t.CacheKey, t.keySet = key, true
	return t
}

func (t Template) hasExplicitKey() bool { return t.keySet || t.CacheKey != "" }

// WithRefKey sets PHP's templateRefKey option for diagnostics.
func (t Template) WithRefKey(key string) Template { t.RefKey = key; return t }

// WithTTL sets PHP's secondsTemplateCacheExpires option.
func (t Template) WithTTL(ttl time.Duration) Template { t.TTL = &ttl; return t }

// Name returns PHP's view name for a non-null string template.
func (t Template) Name() string { return phpDigest(t.Source) }

// EffectiveCacheKey returns the PHP-facing key. Internal cache identities use SHA-256.
func (t Template) EffectiveCacheKey() string {
	if t.hasExplicitKey() {
		return t.CacheKey
	}
	if t.Source == "" || t.Source == "0" {
		return phpDigest("_empty_template_")
	}
	return phpDigest(t.Source)
}

func phpDigest(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
