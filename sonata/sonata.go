package main

import (
	"fmt"
	"sync"
	"time"
)

// Implement a Cache with Set(key, value, ttl) and Get(key) returning (value, ok).
//  It must be safe for concurrent use. Expired keys must not be returned

type Cache struct {
	m map[string]Data
	mut sync.Mutex
}
type Data struct {
	val string
	ttl time.Time
}

func (c *Cache) Set(key string, val string, ttl time.Time) {
	d := Data{
		val: val,
		ttl: ttl,
	}
	c.mut.Lock()
	c.m[key] = d
	c.mut.Unlock()
}

func (c *Cache) Get(key string) string {
	d, ok := c.m[key]
	if !ok {
		return ""
	}
	if d.ttl.Before(time.Now()) {
		return ""
	}
	return d.val
}

func main() {
 var mut sync.Mutex

	c := Cache{m: make(map[string]Data), mut: mut}
	c.Set("key", "value", time.Now().Add(5*time.Minute))

	fmt.Println(c.Get("key"))

}
