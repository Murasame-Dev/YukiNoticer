package db

import "sync"

type ruleCache struct {
	mu sync.RWMutex

	fieldMapsLoaded bool
	fieldMaps       map[string]string

	blackWordsLoaded bool
	blackWords       []BlackWord

	sysConfig map[string]string
	sysLoaded map[string]bool
}

func newRuleCache() *ruleCache {
	return &ruleCache{
		sysConfig: make(map[string]string),
		sysLoaded: make(map[string]bool),
	}
}

func (c *ruleCache) getFieldMaps() (map[string]string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.fieldMapsLoaded {
		return nil, false
	}
	cp := make(map[string]string, len(c.fieldMaps))
	for k, v := range c.fieldMaps {
		cp[k] = v
	}
	return cp, true
}

func (c *ruleCache) setFieldMaps(m map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	c.fieldMaps = cp
	c.fieldMapsLoaded = true
}

func (c *ruleCache) invalidateFieldMaps() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fieldMapsLoaded = false
	c.fieldMaps = nil
}

func (c *ruleCache) getBlackWords() ([]BlackWord, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.blackWordsLoaded {
		return nil, false
	}
	cp := make([]BlackWord, len(c.blackWords))
	copy(cp, c.blackWords)
	return cp, true
}

func (c *ruleCache) setBlackWords(list []BlackWord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]BlackWord, len(list))
	copy(cp, list)
	c.blackWords = cp
	c.blackWordsLoaded = true
}

func (c *ruleCache) invalidateBlackWords() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blackWordsLoaded = false
	c.blackWords = nil
}

func (c *ruleCache) getSysConfig(key string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.sysLoaded[key] {
		return "", false
	}
	return c.sysConfig[key], true
}

func (c *ruleCache) setSysConfig(key, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sysConfig[key] = value
	c.sysLoaded[key] = true
}

func (c *ruleCache) invalidateSysConfig(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sysConfig, key)
	delete(c.sysLoaded, key)
}
