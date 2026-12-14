package stringblade

import (
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"sync"
	"time"
)

const maxKeyBytes = 1024

type identity [sha256.Size]byte

func cacheID(parts ...string) identity {
	h := sha256.New()
	var size [8]byte
	for _, part := range parts {
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		h.Write(size[:])
		h.Write([]byte(part))
	}
	var id identity
	h.Sum(id[:0])
	return id
}

// CacheStats reports the retained root source bytes and cumulative cache activity.
type CacheStats struct {
	Entries, Bytes                    int
	Hits, Misses, Evictions, Compiles uint64
}

type cacheItem[T any] struct {
	key, digest identity
	size        int
	at          time.Time
	value       T
}

type cache[T any] struct {
	mu             sync.Mutex
	entries, bytes int
	index          map[identity]*list.Element
	order          list.List
	stats          CacheStats
}

func (c *cache[T]) remove(el *list.Element) {
	item := el.Value.(*cacheItem[T])
	delete(c.index, item.key)
	c.order.Remove(el)
	c.stats.Bytes -= item.size
}

func (c *cache[T]) get(key, digest identity, size int, now time.Time, bypass bool, fresh func(time.Time) bool, create func() T) *cacheItem[T] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !bypass {
		if el := c.index[key]; el != nil {
			item := el.Value.(*cacheItem[T])
			if item.digest == digest && fresh(item.at) {
				c.order.MoveToFront(el)
				c.stats.Hits++
				return item
			}
			c.remove(el)
		}
	}
	c.stats.Misses++
	item := &cacheItem[T]{key: key, digest: digest, size: size, at: now, value: create()}
	if bypass || c.entries == 0 || size > c.bytes {
		return item
	}
	for len(c.index) >= c.entries || size > c.bytes-c.stats.Bytes {
		c.remove(c.order.Back())
		c.stats.Evictions++
	}
	if c.index == nil {
		c.index = make(map[identity]*list.Element)
	}
	c.index[key] = c.order.PushFront(item)
	c.stats.Bytes += size
	return item
}

func (c *cache[T]) touch(item *cacheItem[T], now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el := c.index[item.key]; el != nil && el.Value == item && now.After(item.at) {
		item.at = now
	}
}

func (c *cache[T]) forget(key identity) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el := c.index[key]; el != nil {
		c.remove(el)
		return true
	}
	return false
}

func (c *cache[T]) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.index = nil
	c.order.Init()
	c.stats.Bytes = 0
}

func (c *cache[T]) snapshot() CacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	stats := c.stats
	stats.Entries = len(c.index)
	return stats
}
