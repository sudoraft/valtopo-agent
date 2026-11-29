package localui

import (
	"net/netip"
	"time"
)

// Sign-in failures are counted per client address, so a client that keeps guessing locks out only itself: another
// allowed machine, or the administrator on this machine, can still sign in. Every loopback address (127.0.0.0/8
// and ::1) shares a single bucket: a local user could otherwise pick a fresh 127.x.y.z address for every few
// guesses and brute-force the password from this machine. An IPv6 client counts by its /64 network for the same
// reason: a single machine usually owns the whole /64 and can use a new address for every few guesses.

// maxFailureBuckets caps the per-address map, so a flood of addresses cannot exhaust memory.
const maxFailureBuckets = 1024

// failureBucket is the failure counter and lockout of one client address.
type failureBucket struct {
	failures    int
	lockedUntil time.Time
	last        time.Time
}

// failureKey is the bucket an address counts against.
func failureKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "?" // unparsable addresses share one bucket
	}
	addr = addr.Unmap().WithZone("")
	if addr.IsLoopback() {
		return "loopback"
	}
	if addr.Is6() {
		if network, err := addr.Prefix(64); err == nil {
			return network.String()
		}
	}
	return addr.String()
}

// lockedFor returns how long the address must still wait; the caller holds s.mu.
func (s *Server) lockedFor(ip string) time.Duration {
	if bucket := s.bucketOf(ip); bucket != nil {
		return max(0, time.Until(bucket.lockedUntil))
	}
	return 0
}

// bucketOf returns the address's bucket (nil if it has none); the caller holds s.mu. An address without a bucket of
// its own counts against the overflow bucket while the map is full.
func (s *Server) bucketOf(ip string) *failureBucket {
	if bucket := s.failures[failureKey(ip)]; bucket != nil {
		return bucket
	}
	if len(s.failures) >= maxFailureBuckets {
		return s.failures[overflowKey]
	}
	return nil
}

// overflowKey is the bucket shared by new addresses while the map is full.
const overflowKey = "overflow"

// lockWait returns how long the address must still wait before its password is checked.
func (s *Server) lockWait(ip string) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lockedFor(ip)
}

// countFailure counts a wrong password for the address; after freeAttempts every failure doubles its wait.
func (s *Server) countFailure(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, now := failureKey(ip), time.Now()
	bucket := s.failures[key]
	if bucket == nil {
		if len(s.failures) >= maxFailureBuckets {
			s.pruneFailures(now)
		}
		if len(s.failures) >= maxFailureBuckets {
			// Still full of active lockouts: further addresses share one bucket instead of growing the map.
			key = overflowKey
		}
		if bucket = s.failures[key]; bucket == nil {
			bucket = &failureBucket{}
			s.failures[key] = bucket
		}
	}
	bucket.failures++
	bucket.last = now
	if bucket.failures >= freeAttempts {
		delay := time.Second << min(bucket.failures-freeAttempts, 10)
		bucket.lockedUntil = now.Add(min(delay, maxLockout))
	}
}

// pruneFailures drops buckets whose lockout ended and whose last failure is older than the longest lockout; the
// caller holds s.mu.
func (s *Server) pruneFailures(now time.Time) {
	for key, bucket := range s.failures {
		if now.After(bucket.lockedUntil) && now.Sub(bucket.last) > maxLockout {
			delete(s.failures, key)
		}
	}
}

// resetFailures clears the address's counter after a correct password.
func (s *Server) resetFailures(ip string) {
	s.mu.Lock()
	delete(s.failures, failureKey(ip))
	s.mu.Unlock()
}
