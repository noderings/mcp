package service

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCreateVMIntentFingerprintStableAcrossSSHKeyOrder(t *testing.T) {
	a := uuid.NewString()
	b := uuid.NewString()
	left := createVMIntentFingerprint("sub", "org", "web-1", "plan", "region", "DISTRO_UBUNTU_24_04", []string{a, b})
	right := createVMIntentFingerprint("sub", "org", "web-1", "plan", "region", "DISTRO_UBUNTU_24_04", []string{b, a})
	require.Equal(t, left, right)
}

func TestCreateVMIntentFingerprintChangesWithIdentityOrArgs(t *testing.T) {
	base := []string{uuid.NewString()}
	fp := func(subject, org, host string) string {
		return createVMIntentFingerprint(subject, org, host, "plan", "region", "DISTRO_UBUNTU_24_04", base)
	}
	require.NotEqual(t, fp("a", "org", "web-1"), fp("b", "org", "web-1"))
	require.NotEqual(t, fp("a", "org-1", "web-1"), fp("a", "org-2", "web-1"))
	require.NotEqual(t, fp("a", "org", "web-1"), fp("a", "org", "web-2"))
}

func TestCreateVMKeyCacheMintsThenReuses(t *testing.T) {
	var cache createVMKeyCache
	first := cache.resolve("intent-a", "")
	require.NoError(t, uuid.Validate(first))
	require.Equal(t, first, cache.resolve("intent-a", ""))
	require.NotEqual(t, first, cache.resolve("intent-b", ""))
}

func TestCreateVMKeyCacheProvidedKeyPassthrough(t *testing.T) {
	var cache createVMKeyCache
	given := uuid.NewString()
	require.Equal(t, given, cache.resolve("intent-a", given))
	require.Equal(t, given, cache.resolve("intent-a", ""))

	other := uuid.NewString()
	require.Equal(t, given, cache.resolve("intent-a", other), "a later explicit key must not unbind the intent")
	require.Equal(t, given, cache.resolve("intent-a", ""), "omitted retries keep the first bound key")
}

func TestCreateVMKeyCacheCapsSize(t *testing.T) {
	var cache createVMKeyCache
	first := cache.resolve("keep", "")
	for i := 0; i < maxCreateVMKeys; i++ {
		cache.resolve(uuid.NewString(), "")
	}
	require.Less(t, len(cache.keys), maxCreateVMKeys)
	require.NotEqual(t, first, cache.resolve("keep", ""), "eviction drops prior intents so a new key is minted")
}

func TestCreateVMKeyCacheConcurrentMint(t *testing.T) {
	var cache createVMKeyCache
	const n = 32
	got := make([]string, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			got[i] = cache.resolve("same", "")
		}(i)
	}
	wg.Wait()
	require.NoError(t, uuid.Validate(got[0]))
	for i := 1; i < n; i++ {
		require.Equal(t, got[0], got[i])
	}
}
