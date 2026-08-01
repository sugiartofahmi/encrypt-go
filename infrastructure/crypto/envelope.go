package crypto

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// KMS abstracts AWS KMS / Vault Transit / GCP KMS. The KEK never leaves
// the KMS; only the wrapped DEK moves. scope is passed as encryption
// context so a wrapped DEK for "customer:A" can't be unwrapped as
// "customer:B".
type KMS interface {
	Wrap(ctx context.Context, scope string, plainDEK []byte) (wrapped []byte, kekID string, err error)
	Unwrap(ctx context.Context, scope string, wrapped []byte) (plainDEK []byte, err error)
}

type KeyStatus string

const (
	KeyActive     KeyStatus = "active"
	KeyDeprecated KeyStatus = "deprecated"
	KeyDestroyed  KeyStatus = "destroyed"
)

type KeyRecord struct {
	ID      int64
	Scope   string // "global" | "customer:<uuid>"
	Wrapped []byte
	KEKID   string
	Version int
	Status  KeyStatus
}

type KeyStore interface {
	GetMany(ctx context.Context, ids []int64) ([]KeyRecord, error)
	ActiveFor(ctx context.Context, scope string) (KeyRecord, error)
	Insert(ctx context.Context, rec KeyRecord) (KeyRecord, error)
	MarkDestroyed(ctx context.Context, id int64) error
}

var ErrNoActiveKey = errors.New("crypto: no active key for scope")

type cacheEntry struct {
	dek       *DEK
	expiresAt time.Time
}

type call struct {
	wg  sync.WaitGroup
	dek *DEK
	err error
}

// Provider handles DEK unwrap + cache. Cache hit ratio dominates
// performance here, not the cipher choice: a KMS unwrap is tens of ms,
// AES-GCM on 1KB is microseconds.
type Provider struct {
	kms   KMS
	store KeyStore
	ttl   time.Duration

	mu    sync.RWMutex
	cache map[int64]*cacheEntry

	// inflight collapses concurrent unwraps for the same key into one KMS call.
	inflight map[int64]*call

	Hits   atomic.Int64
	Misses atomic.Int64
}

func NewProvider(kms KMS, store KeyStore, ttl time.Duration) *Provider {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &Provider{
		kms:      kms,
		store:    store,
		ttl:      ttl,
		cache:    make(map[int64]*cacheEntry),
		inflight: make(map[int64]*call),
	}
}

func (p *Provider) fromCache(id int64) (*DEK, bool) {
	p.mu.RLock()
	e, ok := p.cache[id]
	p.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return nil, false
	}
	return e.dek, true
}

func (p *Provider) put(rec KeyRecord, raw []byte) *DEK {
	d := &DEK{ID: rec.ID, Version: rec.Version, raw: raw, subkeys: map[string][]byte{}}
	p.mu.Lock()
	p.cache[rec.ID] = &cacheEntry{dek: d, expiresAt: time.Now().Add(p.ttl)}
	p.mu.Unlock()
	return d
}

func (p *Provider) unwrapOnce(ctx context.Context, rec KeyRecord) (*DEK, error) {
	p.mu.Lock()
	if c, ok := p.inflight[rec.ID]; ok {
		p.mu.Unlock()
		c.wg.Wait()
		return c.dek, c.err
	}
	c := &call{}
	c.wg.Add(1)
	p.inflight[rec.ID] = c
	p.mu.Unlock()

	raw, err := p.kms.Unwrap(ctx, rec.Scope, rec.Wrapped)
	if err == nil {
		c.dek = p.put(rec, raw)
	}
	c.err = err
	c.wg.Done()

	p.mu.Lock()
	delete(p.inflight, rec.ID)
	p.mu.Unlock()
	return c.dek, c.err
}

// Get fetches a single key. Use GetMany on list/pagination paths.
func (p *Provider) Get(ctx context.Context, id int64) (*DEK, error) {
	m, err := p.GetMany(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	d, ok := m[id]
	if !ok {
		return nil, errors.New("crypto: key not found or destroyed")
	}
	return d, nil
}

// GetMany batch-unwraps: listing N rows costs one KeyStore round-trip plus
// unwraps only for keys not already cached.
func (p *Provider) GetMany(ctx context.Context, ids []int64) (map[int64]*DEK, error) {
	out := make(map[int64]*DEK, len(ids))
	var missing []int64

	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if d, ok := p.fromCache(id); ok {
			p.Hits.Add(1)
			out[id] = d
			continue
		}
		p.Misses.Add(1)
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return out, nil
	}

	recs, err := p.store.GetMany(ctx, missing)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if rec.Status == KeyDestroyed || len(rec.Wrapped) == 0 {
			// Crypto-shredded: row stays, content is permanently unreadable.
			// Not an error -- caller decides whether to skip or show a tombstone.
			continue
		}
		d, err := p.unwrapOnce(ctx, rec)
		if err != nil {
			return nil, err
		}
		out[rec.ID] = d
	}
	return out, nil
}

// Active fetches the active DEK for a scope, creating one if none exists.
func (p *Provider) Active(ctx context.Context, scope string) (*DEK, error) {
	rec, err := p.store.ActiveFor(ctx, scope)
	if err == nil {
		if d, ok := p.fromCache(rec.ID); ok {
			p.Hits.Add(1)
			return d, nil
		}
		p.Misses.Add(1)
		return p.unwrapOnce(ctx, rec)
	}
	if !errors.Is(err, ErrNoActiveKey) {
		return nil, err
	}
	return p.createDEK(ctx, scope, 1)
}

func (p *Provider) createDEK(ctx context.Context, scope string, version int) (*DEK, error) {
	raw := make([]byte, KeySize)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	wrapped, kekID, err := p.kms.Wrap(ctx, scope, raw)
	if err != nil {
		return nil, err
	}
	rec, err := p.store.Insert(ctx, KeyRecord{
		Scope: scope, Wrapped: wrapped, KEKID: kekID,
		Version: version, Status: KeyActive,
	})
	if err != nil {
		return nil, err
	}
	return p.put(rec, raw), nil
}

// Shred destroys a DEK. Every ciphertext under it -- including old
// backups -- becomes permanently unreadable. This is how "right to
// erasure" holds even against backups.
func (p *Provider) Shred(ctx context.Context, keyID int64) error {
	p.mu.Lock()
	if e, ok := p.cache[keyID]; ok {
		e.dek.Zeroize()
		delete(p.cache, keyID)
	}
	p.mu.Unlock()
	return p.store.MarkDestroyed(ctx, keyID)
}
