package client

import (
	"sort"
	"sync"
	"time"

	"masterdnsvpn-go/internal/config"
	"masterdnsvpn-go/internal/logger"
)

// CandidateState is the authoritative lifecycle state of one resolver path.
type CandidateState uint8

const (
	StateUntested CandidateState = iota
	StateChecking
	StateActive
	StateStandby
	StateRejected
)

func (s CandidateState) String() string {
	switch s {
	case StateUntested:
		return "Untested"
	case StateChecking:
		return "Checking"
	case StateActive:
		return "Active"
	case StateStandby:
		return "Standby"
	case StateRejected:
		return "Rejected"
	default:
		return "Unknown"
	}
}

type resolverCandidate struct {
	conn               Connection
	state              CandidateState
	checkingFrom       CandidateState
	stats              *connectionStats
	checkedAt          time.Time
	failureReason      string
	initialAttemptDone bool
	generation         uint64
}

// ResolverPool owns qualification, recovery, active-cap, and standby state.
// Balancer connections are a projection of this pool's Active set, not a
// separate source of candidate validity.
type ResolverPool struct {
	mu                 sync.RWMutex
	candidates         []resolverCandidate
	indexByKey         map[string]int
	maxActive          int
	targetEndpoints    int
	sessionUploadMTU   int
	sessionDownloadMTU int
	healthCursor       int
	scoreCursor        uint64
	onChange           func(Connection, bool)
}

func NewResolverPool(maxActive int, _ *logger.Logger) *ResolverPool {
	return &ResolverPool{maxActive: maxActive, indexByKey: make(map[string]int)}
}

func (p *ResolverPool) SetOnChange(fn func(Connection, bool)) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

func (p *ResolverPool) SetConnections(connections []*Connection) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.candidates = make([]resolverCandidate, 0, len(connections))
	p.indexByKey = make(map[string]int, len(connections))
	for _, conn := range connections {
		if conn == nil || conn.Key == "" {
			continue
		}
		copyConn := *conn
		copyConn.IsValid = false
		copyConn.Probed = false
		copyConn.BurstThroughputKBps = 0
		copyConn.BurstLossRatio = 0
		copyConn.BurstSampleCount = 0
		copyConn.BurstMeasured = false
		idx := len(p.candidates)
		p.indexByKey[copyConn.Key] = idx
		p.candidates = append(p.candidates, resolverCandidate{conn: copyConn, state: StateUntested})
	}
	p.mu.Unlock()
}

func (p *ResolverPool) SetTargetEndpoints(target int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.targetEndpoints = max(0, target)
	p.mu.Unlock()
}

func (p *ResolverPool) SetMaxActive(limit int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.maxActive = max(0, limit)
	p.mu.Unlock()
	p.Optimize()
}

func (p *ResolverPool) SetSessionMTU(upload, download int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.sessionUploadMTU, p.sessionDownloadMTU = upload, download
	p.mu.Unlock()
	p.Optimize()
}

func (p *ResolverPool) SessionMTU() (int, int) {
	if p == nil {
		return 0, 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.sessionUploadMTU, p.sessionDownloadMTU
}

func (p *ResolverPool) TotalCount() int {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.candidates)
}

func (p *ResolverPool) CheckedCount() int {
	if p==nil{return 0}
	p.mu.RLock();defer p.mu.RUnlock()
	n:=0
	for i:=range p.candidates { if p.candidates[i].initialAttemptDone { n++ } }
	return n
}

// ResetInitialScan clears the outcome of a failed initial qualification pass
// before the client retries it. Ordinary health rechecks do not call this.
func (p *ResolverPool) ResetInitialScan() {
	if p == nil {
		return
	}
	p.mu.Lock()
	callbacks := make([]resolverCandidate, len(p.candidates))
	p.sessionUploadMTU = 0
	p.sessionDownloadMTU = 0
	p.healthCursor = 0
	for i := range p.candidates {
		c := &p.candidates[i]
		c.generation++
		c.state = StateUntested
		c.checkingFrom = StateUntested
		c.initialAttemptDone = false
		c.checkedAt = time.Time{}
		c.failureReason = ""
		c.conn.IsValid = false
		c.conn.Probed = false
		c.conn.UploadMTUBytes = 0
		c.conn.UploadMTUChars = 0
		c.conn.DownloadMTUBytes = 0
		c.conn.MTUResolveTime = 0
		c.conn.BurstThroughputKBps = 0
		c.conn.BurstLossRatio = 0
		c.conn.BurstSampleCount = 0
		c.conn.BurstMeasured = false
		callbacks[i] = *c
	}
	notify := p.onChange
	p.mu.Unlock()

	if notify != nil {
		for i := range callbacks {
			notify(callbacks[i].conn, false)
		}
	}
}

func (p *ResolverPool) ActiveCount() int { return len(p.ActiveResolvers()) }

func (p *ResolverPool) AllConnections() []Connection {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Connection, 0, len(p.candidates))
	for i := range p.candidates {
		out = append(out, p.snapshotLocked(i))
	}
	return out
}

func (p *ResolverPool) ActiveResolvers() []Connection { return p.byState(StateActive) }
func (p *ResolverPool) StandbyPaths() []Connection    { return p.byState(StateStandby) }
func (p *ResolverPool) InactiveConnections() []Connection {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Connection, 0)
	for i := range p.candidates {
		if p.candidates[i].state == StateUntested || p.candidates[i].state == StateRejected {
			out = append(out, p.snapshotLocked(i))
		}
	}
	return out
}

func (p *ResolverPool) byState(state CandidateState) []Connection {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Connection, 0)
	for i := range p.candidates {
		if p.candidates[i].state == state {
			out = append(out, p.snapshotLocked(i))
		}
	}
	return out
}

func (p *ResolverPool) GetConnectionByKey(key string) (Connection, bool) {
	if p == nil {
		return Connection{}, false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	idx, ok := p.indexByKey[key]
	if !ok {
		return Connection{}, false
	}
	return p.snapshotLocked(idx), true
}

func (p *ResolverPool) SetStatsForKey(key string, stats *connectionStats) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if idx, ok := p.indexByKey[key]; ok {
		p.candidates[idx].stats = stats
	}
	p.mu.Unlock()
}

// BestConnection selects only from Active candidates using the same evaluator
// inputs and counters used by diagnostics. Equal scores rotate deterministically.
func (p *ResolverPool) BestConnection(excludeKey string) (Connection, bool) {
	if p == nil {
		return Connection{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	bestScore := -1.0
	var best []int
	for i := range p.candidates {
		c := &p.candidates[i]
		if c.state != StateActive || c.conn.Key == excludeKey {
			continue
		}
		score := p.scoreLocked(i)
		if score > bestScore {
			bestScore, best = score, best[:0]
		}
		if score == bestScore {
			best = append(best, i)
		}
	}
	if len(best) == 0 {
		return Connection{}, false
	}
	idx := best[p.scoreCursor%uint64(len(best))]
	p.scoreCursor++
	return p.snapshotLocked(idx), true
}

func (p *ResolverPool) BestConnections(count int) []Connection {
	if p == nil || count <= 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	indices := make([]int, 0, len(p.candidates))
	for i := range p.candidates {
		if p.candidates[i].state == StateActive {
			indices = append(indices, i)
		}
	}
	sort.SliceStable(indices, func(i, j int) bool { return p.scoreLocked(indices[i]) > p.scoreLocked(indices[j]) })
	out := make([]Connection, 0, min(count, len(indices)))
	seen := make(map[string]struct{}, len(indices))
	for _, idx := range indices {
		c := p.candidates[idx].conn
		if _, ok := seen[c.ResolverLabel]; ok {
			continue
		}
		seen[c.ResolverLabel] = struct{}{}
		out = append(out, p.snapshotLocked(idx))
		if len(out) >= count {
			break
		}
	}
	return out
}

func (p *ResolverPool) CandidateState(key string) (CandidateState, bool) {
	if p == nil {
		return StateUntested, false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	idx, ok := p.indexByKey[key]
	if !ok {
		return StateUntested, false
	}
	return p.candidates[idx].state, true
}

func (p *ResolverPool) CandidateEvaluation(key string) (ResolverEvaluationSnapshot, bool) {
	if p == nil {
		return ResolverEvaluationSnapshot{}, false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	idx, ok := p.indexByKey[key]
	if !ok {
		return ResolverEvaluationSnapshot{}, false
	}
	return evaluateConnectionObservation(p.candidates[idx].conn, p.candidates[idx].stats), true
}

// AcquireCandidateForChecking issues a generation-bound lease. A stale worker
// cannot overwrite a newer check or a state transition.
func (p *ResolverPool) AcquireCandidateForChecking(key string) (Connection, bool) {
	if p == nil {
		return Connection{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idx, ok := p.indexByKey[key]
	if !ok {
		return Connection{}, false
	}
	c := &p.candidates[idx]
	if c.state != StateUntested && c.state != StateRejected && c.state != StateStandby {
		return Connection{}, false
	}
	c.generation++
	c.checkingFrom = c.state
	c.state = StateChecking
	c.conn.checkGeneration = c.generation
	return c.conn, true
}

func (p *ResolverPool) CancelChecking(lease Connection) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idx, ok := p.indexByKey[lease.Key]
	if !ok {
		return
	}
	c := &p.candidates[idx]
	if c.state == StateChecking && c.generation == lease.checkGeneration {
		c.state = c.checkingFrom
	}
}

func (p *ResolverPool) CommitCandidateOutcome(lease Connection, qualified bool, uploadBytes, uploadChars, downloadBytes int, resolveTime time.Duration) bool {
	return p.CommitCandidateOutcomeWithMetrics(lease, qualified, uploadBytes, uploadChars, downloadBytes, resolveTime, 0, 0, 0, false)
}

func (p *ResolverPool) CommitCandidateOutcomeWithMetrics(lease Connection, qualified bool, uploadBytes, uploadChars, downloadBytes int, resolveTime time.Duration, throughputKBps, lossRatio float64, samples uint64, measured bool) bool {
	return p.CommitCandidateOutcomeWithAdmissionLimit(lease, qualified, uploadBytes, uploadChars, downloadBytes, resolveTime, throughputKBps, lossRatio, samples, measured, 0)
}

func (p *ResolverPool) CommitCandidateOutcomeWithAdmissionLimit(lease Connection, qualified bool, uploadBytes, uploadChars, downloadBytes int, resolveTime time.Duration, throughputKBps, lossRatio float64, samples uint64, measured bool, endpointLimit int) bool {
	if p == nil {
		return false
	}
	var notify func(Connection, bool)
	var snapshot Connection
	var active bool
	p.mu.Lock()
	idx, ok := p.indexByKey[lease.Key]
	if !ok {
		p.mu.Unlock()
		return false
	}
	c := &p.candidates[idx]
	if c.state != StateChecking || c.generation != lease.checkGeneration {
		p.mu.Unlock()
		return false
	}
	c.initialAttemptDone = true
	c.checkedAt = time.Now()
	c.conn.Probed = true
	c.conn.UploadMTUBytes = uploadBytes
	c.conn.UploadMTUChars = uploadChars
	c.conn.DownloadMTUBytes = downloadBytes
	c.conn.MTUResolveTime = resolveTime
	c.conn.BurstThroughputKBps = throughputKBps
	c.conn.BurstLossRatio = lossRatio
	c.conn.BurstSampleCount = samples
	c.conn.BurstMeasured = measured
	if qualified {
		if !p.supportsSessionMTULocked(c.conn) || (p.maxActive > 0 && p.activeCountLocked() >= p.maxActive) || (endpointLimit > 0 && p.activeEndpointCountLocked() >= endpointLimit && !p.hasActiveEndpointLocked(c.conn.ResolverLabel)) {
			c.state = StateStandby
		} else {
			c.state = StateActive
		}
	} else {
		c.state = StateRejected
	}
	snapshot, active, notify = p.snapshotLocked(idx), c.state == StateActive, p.onChange
	p.mu.Unlock()
	if notify != nil {
		notify(snapshot, active)
	}
	return true
}

func (p *ResolverPool) SetConnectionValidity(key string, valid bool) bool {
	if p == nil {
		return false
	}
	var notify func(Connection, bool)
	var snapshot Connection
	p.mu.Lock()
	idx, ok := p.indexByKey[key]
	if !ok {
		p.mu.Unlock()
		return false
	}
	c := &p.candidates[idx]
	if c.state == StateChecking {
		p.mu.Unlock()
		return false
	}
	c.initialAttemptDone = true
	c.checkedAt = time.Now()
	if valid {
		if !p.supportsSessionMTULocked(c.conn) {
			c.state = StateStandby
		} else if p.maxActive > 0 && p.activeCountLocked() >= p.maxActive && c.state != StateActive {
			c.state = StateStandby
		} else {
			c.state = StateActive
		}
	} else {
		c.state = StateRejected
		c.checkedAt = time.Now()
		c.initialAttemptDone = true
	}
	c.conn.Probed = c.initialAttemptDone
	snapshot, notify = p.snapshotLocked(idx), p.onChange
	p.mu.Unlock()
	if notify != nil {
		notify(snapshot, valid && snapshot.IsValid)
	}
	p.Optimize()
	return true
}

func (p *ResolverPool) ApplyMTUProbeResult(key string, upload, chars, download int, resolve time.Duration, active bool) bool {
	if p==nil{return false}
	var notify func(Connection,bool);var snapshot Connection;var admitted bool
	p.mu.Lock()
	idx,ok:=p.indexByKey[key];if !ok{p.mu.Unlock();return false}
	c:=&p.candidates[idx]
	if c.state == StateChecking { p.mu.Unlock(); return false }
	c.conn.UploadMTUBytes,c.conn.UploadMTUChars,c.conn.DownloadMTUBytes,c.conn.MTUResolveTime=upload,chars,download,resolve
	c.conn.Probed=true;c.initialAttemptDone=true;c.checkedAt=time.Now()
	if !active { c.state=StateRejected } else if !p.supportsSessionMTULocked(c.conn)||(p.maxActive>0&&p.activeCountLocked()>=p.maxActive&&c.state!=StateActive){c.state=StateStandby} else {c.state=StateActive}
	snapshot=p.snapshotLocked(idx);admitted=c.state==StateActive;notify=p.onChange
	p.mu.Unlock()
	if notify!=nil{notify(snapshot,admitted)}
	return true
}

func (p *ResolverPool) SetConnectionMTU(key string, upload, chars, download int, resolve ...time.Duration) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idx, ok := p.indexByKey[key]
	if !ok {
		return false
	}
	c := &p.candidates[idx]
	c.conn.UploadMTUBytes, c.conn.UploadMTUChars, c.conn.DownloadMTUBytes = upload, chars, download
	if len(resolve) > 0 {
		c.conn.MTUResolveTime = resolve[0]
	}
	return true
}

func (p *ResolverPool) AcquireNextInactiveForRecheck(now time.Time, interval time.Duration) (Connection, bool) {
	if p == nil {
		return Connection{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.candidates) == 0 {
		return Connection{}, false
	}
	for n := 0; n < len(p.candidates); n++ {
		i := (p.healthCursor + n) % len(p.candidates)
		c := &p.candidates[i]
		if c.state != StateUntested && c.state != StateRejected && c.state != StateStandby {
			continue
		}
		if c.state != StateUntested && !c.checkedAt.IsZero() && now.Sub(c.checkedAt) < interval {
			continue
		}
		p.healthCursor = (i + 1) % len(p.candidates)
		c.generation++
		c.checkingFrom = c.state
		c.state = StateChecking
		c.conn.checkGeneration = c.generation
		return c.conn, true
	}
	return Connection{}, false
}

func (p *ResolverPool) ReleaseRecheck(lease Connection) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idx, ok := p.indexByKey[lease.Key]
	if !ok {
		return
	}
	c := &p.candidates[idx]
	if c.state == StateChecking && c.generation == lease.checkGeneration {
		c.state = c.checkingFrom
		c.checkedAt = time.Now()
	}
}

func (p *ResolverPool) Optimize(_ ...int) bool {
	if p == nil {
		return false
	}
	var changes []struct {
		conn   Connection
		active bool
	}
	var notify func(Connection, bool)
	p.mu.Lock()
	oldStates := make([]CandidateState, len(p.candidates))
	for i := range p.candidates {
		oldStates[i] = p.candidates[i].state
		if p.candidates[i].state == StateActive && !p.supportsSessionMTULocked(p.candidates[i].conn) {
			p.candidates[i].state = StateStandby
		}
	}
	active := make([]int, 0)
	standby := make([]int, 0)
	for i := range p.candidates {
		switch p.candidates[i].state {
		case StateActive:
			active = append(active, i)
		case StateStandby:
			standby = append(standby, i)
		}
	}
	score := p.scoreLocked
	sort.SliceStable(active, func(i, j int) bool { return score(active[i]) > score(active[j]) })
	sort.SliceStable(standby, func(i, j int) bool { return score(standby[i]) > score(standby[j]) })
	limit := len(active)
	if p.maxActive > 0 && limit > p.maxActive {
		limit = p.maxActive
	}
	for _, idx := range active[limit:] {
		p.candidates[idx].state = StateStandby
	}
	active = active[:limit]
	for _, idx := range standby {
		if !p.supportsSessionMTULocked(p.candidates[idx].conn) {
			continue
		}
		if p.maxActive == 0 || len(active) < p.maxActive {
			p.candidates[idx].state = StateActive
			active = append(active, idx)
			continue
		}
		if len(active) == 0 {
			continue
		}
		worstPos := 0
		for pos := 1; pos < len(active); pos++ {
			if p.scoreLocked(active[pos]) < p.scoreLocked(active[worstPos]) {
				worstPos = pos
			}
		}
		if p.scoreLocked(idx) > p.scoreLocked(active[worstPos]) {
			p.candidates[active[worstPos]].state = StateStandby
			p.candidates[idx].state = StateActive
			active[worstPos] = idx
		}
	}
	for i := range p.candidates {
		c := &p.candidates[i]
		c.conn.IsValid = c.state == StateActive
		if oldStates[i] != c.state {
			changes = append(changes, struct {
				conn   Connection
				active bool
			}{p.snapshotLocked(i), c.state == StateActive})
		}
	}
	notify = p.onChange
	p.mu.Unlock()
	if notify != nil {
		for _, change := range changes {
			notify(change.conn, change.active)
		}
	}
	return len(changes) > 0
}

func (p *ResolverPool) supportsSessionMTULocked(conn Connection) bool {
	if p.sessionUploadMTU > 0 && conn.UploadMTUBytes < p.sessionUploadMTU {
		return false
	}
	if p.sessionDownloadMTU > 0 && conn.DownloadMTUBytes < p.sessionDownloadMTU {
		return false
	}
	return true
}

func (p *ResolverPool) RankedEndpoints(maxCount int) []config.ResolverAddress {
	if p == nil || maxCount <= 0 {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	idxs := make([]int, 0, len(p.candidates))
	for i := range p.candidates {
		if p.candidates[i].state == StateActive || p.candidates[i].state == StateStandby {
			idxs = append(idxs, i)
		}
	}
	sort.SliceStable(idxs, func(i, j int) bool { return p.scoreLocked(idxs[i]) > p.scoreLocked(idxs[j]) })
	if len(idxs) > maxCount {
		idxs = idxs[:maxCount]
	}
	out := make([]config.ResolverAddress, 0, len(idxs))
	seen := make(map[string]struct{}, len(idxs))
	for _, idx := range idxs {
		c := p.candidates[idx].conn
		k := c.ResolverLabel
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, config.ResolverAddress{IP: c.Resolver, Port: c.ResolverPort})
	}
	return out
}

func (p *ResolverPool) scoreLocked(idx int) float64 {
	c := p.candidates[idx].conn
	return evaluateConnectionObservation(c, p.candidates[idx].stats).CompositeScore
}

func (p *ResolverPool) activeCountLocked() int {
	n := 0
	for i := range p.candidates {
		if p.candidates[i].state == StateActive {
			n++
		}
	}
	return n
}

func (p *ResolverPool) activeEndpointCountLocked() int {
	seen := make(map[string]struct{})
	for i := range p.candidates {
		if p.candidates[i].state == StateActive {
			seen[p.candidates[i].conn.ResolverLabel] = struct{}{}
		}
	}
	return len(seen)
}

func (p *ResolverPool) hasActiveEndpointLocked(endpoint string) bool {
	for i := range p.candidates {
		if p.candidates[i].state == StateActive && p.candidates[i].conn.ResolverLabel == endpoint {
			return true
		}
	}
	return false
}

func (p *ResolverPool) snapshotLocked(idx int) Connection {
	c := p.candidates[idx].conn
	c.IsValid = p.candidates[idx].state == StateActive
	return c
}

func (p *ResolverPool) CoverageStats() ResolverPoolCoverageStats {
	if p == nil {
		return ResolverPoolCoverageStats{}
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	stats := ResolverPoolCoverageStats{Total: len(p.candidates)}
	for i := range p.candidates {
		switch p.candidates[i].state {
		case StateUntested:
			stats.RemainingUntested++
		case StateChecking:
			stats.Checking++
		case StateActive:
			stats.Active++
		case StateStandby:
			stats.Standby++
		case StateRejected:
			stats.Rejected++
		}
	}
	stats.FirstPassComplete = stats.RemainingUntested == 0 && stats.Checking == 0
	return stats
}

type ResolverPoolCoverageStats struct {
	Total, RemainingUntested, Checking, Active, Standby, Rejected int
	FirstPassComplete                                             bool
}
