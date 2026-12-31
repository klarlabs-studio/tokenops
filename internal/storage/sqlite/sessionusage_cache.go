package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// SessionUsageCache is the store as analytics.Store, answering
// SessionUsage and WindowUsage from memory and reading from the store only
// what changed since its last answer (windowCache). The other reads go to
// the store.
//
// The hourly team upload, the waste report it carries and the anomaly
// read each list every session turn of the last month: on a busy machine
// that is hundreds of thousands of rows, each one's payload and attributes
// read through json_extract, tens of seconds per upload. Between two
// uploads a few hundred turns arrive.
//
// The boundary figures measure each budget's window every minute while
// events arrive, through WindowUsage: a week or a month of usage summed
// from the store each time, the same rows the session reads hold.
//
// It answers a Filter narrowed by Since, Until, the provider, workflow and
// agent a budget scopes to, and the excluded sources, from no further back
// than its span; any other read (a model, another event type), and any
// read on a store without a change log, it hands to the store. Its answer
// is the store's, in the store's order.
//
// A row it holds is a few numbers and a pointer to the strings it shares
// with the other turns of its session (sessionKey): no payload, no
// attributes. It holds every prompt event that carries usage, inside a
// session or not, since WindowUsage counts both. It drops them all after
// idle without a read.
type SessionUsageCache struct {
	windowCache[struct{}, sessionRow]
}

var _ analytics.Store = (*SessionUsageCache)(nil)

// DefaultSessionUsageIdle is how long a SessionUsageCache holds its rows
// without a read: past the hourly upload's interval, so its rows are
// there for the next one.
const DefaultSessionUsageIdle = 2 * time.Hour

// NewSessionUsageCache caches store's session usage for windows up to
// maxSpan back, dropping it after idle without a read. Zero values take
// the longest span the store logs changes for and
// DefaultSessionUsageIdle.
func NewSessionUsageCache(store *Store, maxSpan, idle time.Duration) *SessionUsageCache {
	if maxSpan <= 0 {
		maxSpan = maxCacheSpan
	}
	if idle <= 0 {
		idle = DefaultSessionUsageIdle
	}
	c := &SessionUsageCache{}
	c.init(store, windowReads[struct{}, sessionRow]{
		full: readSessionRows, past: readNewSessionRows, changed: readChangedSessionRows, compare: compareSessionRows,
	}, maxSpan, idle)
	return c
}

// SessionUsage returns what Store.SessionUsage returns.
func (c *SessionUsageCache) SessionUsage(ctx context.Context, f analytics.Filter) ([]analytics.SessionUsage, error) {
	scope, ok := cachedSessionFilter(f)
	if !ok {
		return c.store.SessionUsage(ctx, f)
	}
	until := int64(0)
	if !f.Until.IsZero() {
		until = f.Until.UTC().UnixNano()
	}
	var out []analytics.SessionUsage
	answered, err := c.view(ctx, struct{}{}, f.Since.UTC().UnixNano(), func(rows []sessionRow) {
		if len(rows) > 0 {
			// At most every row: one allocation, not a run of doublings.
			out = make([]analytics.SessionUsage, 0, len(rows))
		}
		for i := range rows {
			r := &rows[i]
			if until != 0 && r.at >= until {
				break
			}
			if r.flags&rowInSession == 0 || !scope.holds(r) {
				continue
			}
			out = append(out, r.usage())
		}
	})
	if err != nil {
		return nil, err
	}
	if !answered {
		return c.store.SessionUsage(ctx, f)
	}
	if len(out) == 0 {
		// The store answers nothing as nil.
		return nil, nil
	}
	return out, nil
}

// BucketUsage is Store.BucketUsage, uncached.
func (c *SessionUsageCache) BucketUsage(ctx context.Context, f analytics.Filter, widthSec int64, group analytics.Group) (analytics.BucketUsage, error) {
	return c.store.BucketUsage(ctx, f, widthSec, group)
}

// WindowUsage returns what Store.WindowUsage returns.
func (c *SessionUsageCache) WindowUsage(ctx context.Context, f analytics.Filter) (analytics.WindowUsage, error) {
	scope, ok := cachedSessionFilter(f)
	if !ok {
		return c.store.WindowUsage(ctx, f)
	}
	until := int64(0)
	if !f.Until.IsZero() {
		until = f.Until.UTC().UnixNano()
	}
	w := newWindowSums()
	answered, err := c.view(ctx, struct{}{}, f.Since.UTC().UnixNano(), func(rows []sessionRow) {
		var (
			u   usageRow
			tie []*sessionRow
		)
		// The store sums the costs in the order of events_usage_idx:
		// timestamp, then provider, model, source and the token counts.
		// The rows are held by timestamp and rowid, so the rows of one
		// instant are put in the index's order before they are added.
		for i := 0; i < len(rows); {
			j := i + 1
			for j < len(rows) && rows[j].at == rows[i].at {
				j++
			}
			if until != 0 && rows[i].at >= until {
				break
			}
			tie = tie[:0]
			for k := i; k < j; k++ {
				if r := &rows[k]; scope.holds(r) {
					tie = append(tie, r)
				}
			}
			if len(tie) > 1 {
				slices.SortStableFunc(tie, compareUsageIndex)
			}
			for _, r := range tie {
				r.usageRow(&u)
				w.add(&u)
			}
			i = j
		}
	})
	if err != nil {
		return analytics.WindowUsage{}, err
	}
	if !answered {
		return c.store.WindowUsage(ctx, f)
	}
	return w.usage(), nil
}

// CacheTotals is Store.CacheTotals, uncached.
func (c *SessionUsageCache) CacheTotals(ctx context.Context, f analytics.Filter) (analytics.CacheTotals, error) {
	return c.store.CacheTotals(ctx, f)
}

// sessionScope is the part of a Filter the cache answers by: the provider,
// workflow and agent a budget scopes to, and the sources it leaves out.
type sessionScope struct {
	provider, workflow, agent string
	excluded                  []string
}

// cachedSessionFilter reports whether the cache answers f, and its scope.
// A model, another event type, or a source excluded as "" is left to the
// store: the cache holds a NULL source as "", which the store keeps where
// an empty one is excluded.
func cachedSessionFilter(f analytics.Filter) (sessionScope, bool) {
	if f.Since.IsZero() || (f.EventType != "" && f.EventType != eventschema.EventTypePrompt) || f.Model != "" {
		return sessionScope{}, false
	}
	excluded := f.ExcludedSources()
	if slices.Contains(excluded, "") {
		return sessionScope{}, false
	}
	return sessionScope{provider: f.Provider, workflow: f.WorkflowID, agent: f.AgentID, excluded: excluded}, true
}

// holds reports whether r is in the scope, as the store's WHERE clause
// leaves it: a provider, workflow or agent the filter names must equal the
// row's column, and a NULL column (held as "") equals no name; a source
// excluded is left out, and a NULL source (held as "") is never excluded.
func (s *sessionScope) holds(r *sessionRow) bool {
	if s.provider != "" && r.key.provider != s.provider {
		return false
	}
	if s.workflow != "" && r.key.workflow != s.workflow {
		return false
	}
	if s.agent != "" && r.key.agent != s.agent {
		return false
	}
	return len(s.excluded) == 0 || !slices.Contains(s.excluded, r.key.source)
}

// sessionRow is one prompt event with usage as the cache holds it.
type sessionRow struct {
	rowid, at int64
	key       *sessionKey
	// in includes the cache portions.
	in, out, total, cacheRead, cacheWrite, cacheWrite1h int64
	cost                                                float64
	latency                                             int64
	planCovered                                         bool
	// flags say which columns the zero values above stood in for a NULL
	// of, and whether the event is in a session (rowFlagsColumn).
	flags uint8
}

// sessionRow.flags.
const (
	rowInSession uint8 = 1 << iota
	rowNullProvider
	rowNullModel
	rowNullSource
	rowNullInput
	rowNullOutput
	rowNullTotal
)

// rowFlagsColumn computes sessionRow.flags in SQL.
const rowFlagsColumn = `(COALESCE(session_id, '') <> '') + 2*(provider IS NULL) + 4*(model IS NULL) + 8*(source IS NULL)
			+ 16*(input_tokens IS NULL) + 32*(output_tokens IS NULL) + 64*(total_tokens IS NULL)`

// usageRow fills u with r as the store's usage scan reads it. A NULL cost
// is held as zero, and adding zero moves no sum (sqlSum), so it is added
// as one.
func (r *sessionRow) usageRow(u *usageRow) {
	*u = usageRow{
		ts:       r.at,
		provider: sql.NullString{String: r.key.provider, Valid: r.flags&rowNullProvider == 0},
		model:    sql.NullString{String: r.key.model, Valid: r.flags&rowNullModel == 0},
		in:       r.in, out: r.out, total: r.total,
		cost:      sql.NullFloat64{Float64: r.cost, Valid: true},
		cacheRead: r.cacheRead, cacheWrite: r.cacheWrite, cacheWrite1h: r.cacheWrite1h,
		source: sql.NullString{String: r.key.source, Valid: r.flags&rowNullSource == 0},
	}
	switch {
	case r.planCovered:
		u.accounted = accountedPlanCovered
	case r.cost == 0:
		u.accounted = accountedUncosted
	default:
		u.accounted = accountedStored
	}
}

// compareUsageIndex orders rows of one instant as events_usage_idx does
// after the timestamp: provider, model, source, the input, output and
// total tokens and the cost, each NULL first. Rows equal that far have the
// same cost, so where they fall among each other moves no sum; a NULL
// cost, held as zero, moves none wherever it falls.
func compareUsageIndex(a, b *sessionRow) int {
	return cmp.Or(
		compareNullable(a.flags&rowNullProvider != 0, b.flags&rowNullProvider != 0, strings.Compare(a.key.provider, b.key.provider)),
		compareNullable(a.flags&rowNullModel != 0, b.flags&rowNullModel != 0, strings.Compare(a.key.model, b.key.model)),
		compareNullable(a.flags&rowNullSource != 0, b.flags&rowNullSource != 0, strings.Compare(a.key.source, b.key.source)),
		compareNullable(a.flags&rowNullInput != 0, b.flags&rowNullInput != 0, cmp.Compare(a.in, b.in)),
		compareNullable(a.flags&rowNullOutput != 0, b.flags&rowNullOutput != 0, cmp.Compare(a.out, b.out)),
		compareNullable(a.flags&rowNullTotal != 0, b.flags&rowNullTotal != 0, cmp.Compare(a.total, b.total)),
		cmp.Compare(a.cost, b.cost),
	)
}

// compareNullable is SQLite's order of two values of one column: NULL
// first, else byValue.
func compareNullable(aNull, bNull bool, byValue int) int {
	switch {
	case aNull && bNull:
		return 0
	case aNull:
		return -1
	case bNull:
		return 1
	}
	return byValue
}

// sessionKey is what a session's turns share: most of a session's turns
// name the same session, model, client, agent and route.
type sessionKey struct {
	session, provider, model, workflow, agent, execution, source, endpoint string
}

func (r *sessionRow) usage() analytics.SessionUsage {
	return analytics.SessionUsage{
		SessionID: r.key.session, At: time.Unix(0, r.at).UTC(), Provider: r.key.provider, Model: r.key.model,
		InputTokens: r.in, OutputTokens: r.out, TotalTokens: r.total,
		CacheReadTokens: r.cacheRead, CacheWriteTokens: r.cacheWrite, CacheWrite1hTokens: r.cacheWrite1h,
		CostUSD: r.cost, WorkflowID: r.key.workflow, ExecutionID: r.key.execution,
		Source: r.key.source, Endpoint: r.key.endpoint, PlanCovered: r.planCovered, Latency: time.Duration(r.latency),
	}
}

func (r sessionRow) rowID() int64    { return r.rowid }
func (r sessionRow) unixNano() int64 { return r.at }

// compareSessionRows is SessionUsage's order: timestamp, then rowid.
func compareSessionRows(a, b sessionRow) int {
	switch {
	case a.at < b.at:
		return -1
	case a.at > b.at:
		return 1
	case a.rowid < b.rowid:
		return -1
	case a.rowid > b.rowid:
		return 1
	}
	return 0
}

// sessionRowsSQL selects the rows the cache holds: every usage-carrying
// prompt event, its rowid and flags first.
const sessionRowsSQL = `SELECT rowid, ` + rowFlagsColumn + `, COALESCE(agent_id, ''), COALESCE(session_id, ''), ` + sessionUsageTail + ` FROM events`

// sessionRowsWhere are the rows the cache holds; its argument is the
// prompt type.
const sessionRowsWhere = ` AND type = ? AND ` + usageOnly + ` AND timestamp_ns >= ?`

var (
	fullSessionRowsSQL    = sessionRowsSQL + ` WHERE 1` + sessionRowsWhere + ` ORDER BY timestamp_ns, rowid`
	newSessionRowsSQL     = sessionRowsSQL + ` NOT INDEXED WHERE rowid > ?` + sessionRowsWhere
	changedSessionRowsSQL = sessionRowsSQL + ` NOT INDEXED WHERE ` + changedRowIDs + sessionRowsWhere
)

// readSessionRows is windowReads.full for session usage.
func readSessionRows(ctx context.Context, q querier, in *interner, _ struct{}, from int64) ([]sessionRow, error) {
	return querySessionRows(ctx, q, in, fullSessionRowsSQL, string(eventschema.EventTypePrompt), from)
}

// readNewSessionRows is windowReads.past for session usage.
func readNewSessionRows(ctx context.Context, q querier, in *interner, _ struct{}, known, from int64) ([]sessionRow, error) {
	return querySessionRows(ctx, q, in, newSessionRowsSQL, known, string(eventschema.EventTypePrompt), from)
}

// readChangedSessionRows is windowReads.changed for session usage.
func readChangedSessionRows(ctx context.Context, q querier, in *interner, _ struct{}, seq, known, from int64) ([]sessionRow, error) {
	return querySessionRows(ctx, q, in, changedSessionRowsSQL, seq, known, string(eventschema.EventTypePrompt), from)
}

func querySessionRows(ctx context.Context, q querier, in *interner, query string, args ...any) ([]sessionRow, error) {
	rs, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: session usage cache: %w", err)
	}
	defer func() { _ = rs.Close() }()
	return scanSessionRows(rs, in)
}

func scanSessionRows(rs *sql.Rows, in *interner) ([]sessionRow, error) {
	var out []sessionRow
	for rs.Next() {
		var (
			rowid int64
			flags uint8
			agent string
		)
		u, err := scanSessionUsage(rs, &rowid, &flags, &agent)
		if err != nil {
			return nil, err
		}
		out = append(out, sessionRow{
			rowid: rowid, at: u.At.UnixNano(), flags: flags,
			key: in.sessionKey(sessionKey{session: u.SessionID, provider: u.Provider, model: u.Model,
				workflow: u.WorkflowID, agent: agent, execution: u.ExecutionID, source: u.Source, endpoint: u.Endpoint}),
			in: u.InputTokens, out: u.OutputTokens, total: u.TotalTokens,
			cacheRead: u.CacheReadTokens, cacheWrite: u.CacheWriteTokens, cacheWrite1h: u.CacheWrite1hTokens,
			cost: u.CostUSD, latency: int64(u.Latency), planCovered: u.PlanCovered,
		})
	}
	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: session usage cache: %w", err)
	}
	return out, nil
}

// sessionKey is k, as the copy handed out first.
func (in *interner) sessionKey(k sessionKey) *sessionKey {
	if c, ok := in.keys[k]; ok {
		return c
	}
	in.room()
	c := &sessionKey{session: in.str(k.session), provider: in.str(k.provider), model: in.str(k.model),
		workflow: in.str(k.workflow), agent: in.str(k.agent), execution: in.str(k.execution), source: in.str(k.source), endpoint: in.str(k.endpoint)}
	in.keys[*c] = c
	return c
}
