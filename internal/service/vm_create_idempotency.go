package service

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/noderings/mcp/internal/auth"
)

// Bound to this process. Multi-replica HTTP must use session affinity
// (see architecture Q6); a restart starts a new intent.
const maxCreateVMKeys = 256

// createVMKeyCache remembers the UUID minted for a create-VM intent so a later
// tool call with the same arguments reuses it. The backend requires a client
// key; the model is a poor source of one, so the service is the client.
type createVMKeyCache struct {
	mu   sync.Mutex
	keys map[string]string
}

func (c *createVMKeyCache) resolve(fingerprint, provided string) string {
	provided = strings.TrimSpace(provided)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keys == nil {
		c.keys = make(map[string]string)
	}
	if k := c.keys[fingerprint]; k != "" {
		return k
	}
	if len(c.keys) >= maxCreateVMKeys {
		c.keys = make(map[string]string, maxCreateVMKeys)
	}
	if provided != "" {
		c.keys[fingerprint] = provided
		return provided
	}
	k := uuid.NewString()
	c.keys[fingerprint] = k
	return k
}

func (s *Service) createVMScope(ctx context.Context) (subject, org string) {
	id, err := auth.FromContext(ctx)
	if err == nil {
		subject = id.Subject
		org = strings.TrimSpace(id.OrgID)
	}
	if org == "" {
		org = s.orgID
	}
	return subject, org
}

func createVMIntentFingerprint(subject, org, hostname, planID, regionID, distro string, sshKeyIDs []string) string {
	keys := append([]string(nil), sshKeyIDs...)
	sort.Strings(keys)
	return strings.Join([]string{
		subject,
		org,
		strings.TrimSpace(hostname),
		strings.TrimSpace(planID),
		strings.TrimSpace(regionID),
		distro,
		strings.Join(keys, ","),
	}, "\x1f")
}
