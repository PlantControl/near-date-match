package flow

import (
	"math"
	"math/bits"

	"github.com/PlantControl/near-date-match/internal/int128"
)

// The 64-bit kernel runs the same algorithm as the 128-bit one when its
// values are provably bounded. With n residual nodes, maximum |kernel cost| C
// (plan.cost, all nonnegative on available residual edges) and
// total excess S, every potential is a shortest residual path length from the
// source capped at the sink distance, so it lies in [0, (n-1)·C]. Reduced
// costs then lie within ±n·C and tentative labels below 2n·C. Each residual
// capacity is at most its arc capacity or S. Heap keys pack a label and a
// node as label<<shift | node with 2^shift > n, so 4n·C·2^shift must fit, and
// S must fit. The margin is deliberate; a violated bound is reported as
// ErrInternal.

// forceWide disables the 64-bit kernel in tests; onPhase, when set, runs at
// each shortest-path phase.
var (
	forceWide = false
	onPhase   func()
)

func (p *plan) narrow() bool {
	if forceWide {
		return false
	}
	_, ok := p.unsent.Int64()
	size := uint64(p.size())
	return ok && p.maxCost <= (math.MaxInt64>>keyShift(p.size()))/(4*size)
}

func keyShift(size int) uint { return uint(bits.Len(uint(size))) }

type edge64 struct {
	capacity int64
	cost     int64
	head     int32
	mate     int32
}

type network64 struct {
	offsets []int32
	edges   []edge64
}

func newNetwork64(p *plan) (*network64, []int32) {
	g := &network64{offsets: p.offsets, edges: make([]edge64, p.offsets[p.size()])}
	next := p.cursors()
	positions := p.build(func(tail, head int, forward, reverse int128.Int, cost int64) int32 {
		f, r := next[tail], next[head]
		next[tail]++
		next[head]++
		fc, _ := forward.Int64()
		rc, _ := reverse.Int64()
		g.edges[f] = edge64{fc, cost, int32(head), r}
		g.edges[r] = edge64{rc, -cost, int32(tail), f}
		return f
	})
	return g, positions
}

const unreached = math.MaxInt64

func (g *network64) augment(source, sink int) ([]int64, error) {
	size := len(g.offsets) - 1
	shift := keyShift(size)
	mask := int64(1)<<shift - 1
	var unsent int64
	for _, e := range g.edges[g.offsets[source]:g.offsets[source+1]] {
		unsent += e.capacity
	}
	potential := make([]int64, size)
	distance := make([]int64, size)
	pred := make([]int32, size)
	cur := make([]int32, size)
	state := make([]uint8, size)
	var h heap64
	overflow := false
	for unsent > 0 {
		if onPhase != nil {
			onPhase()
		}
		for i := range distance {
			distance[i] = unreached
		}
		h.keys = h.keys[:0]
		distance[source] = 0
		h.push(int64(source))

		for len(h.keys) > 0 {
			key := h.pop()
			node, dist := int(key&mask), key>>shift
			if distance[node] != dist {
				continue
			}
			if node == sink {
				break
			}
			pn := potential[node] + dist
			for index := g.offsets[node]; index < g.offsets[node+1]; index++ {
				e := &g.edges[index]
				if e.capacity == 0 {
					continue
				}
				head := int(e.head)
				next := e.cost + pn - potential[head]
				if next < dist {
					return nil, ErrInternal
				}
				if next < distance[head] {
					distance[head] = next
					pred[head] = index
					h.push(next<<shift | int64(head))
				}
			}
		}
		target := distance[sink]
		if target == unreached {
			return nil, ErrInfeasible
		}
		for i, d := range distance {
			s := potential[i] + min(d, target)
			overflow = overflow || s < potential[i]
			potential[i] = s
		}
		if overflow {
			return nil, ErrInternal
		}

		if err := g.blockingFlow(source, sink, potential, distance, target, &unsent, pred, cur, state); err != nil {
			return nil, err
		}
	}
	return potential, nil
}

const (
	open    = 0
	onPath  = 1
	blocked = 2
)

// blockingFlow augments along the Dijkstra path, then along further
// zero-reduced-cost residual paths, depth first
// with a current edge per node, until none remains or unsent is zero. Every
// such path is a shortest path, so reduced costs stay nonnegative. The search
// stays within nodes labeled at most the sink distance, which the preceding
// Dijkstra settled, so it costs no more than that search.
func (g *network64) blockingFlow(source, sink int, potential, distance []int64, target int64, unsent *int64, pred, cur []int32, state []uint8) error {
	if g.send(source, sink, unsent, pred, state) <= 0 {
		return ErrInternal
	}
	if *unsent == 0 || !g.tightInto(sink, potential, distance, target) {
		return nil
	}
	copy(cur, g.offsets[:len(cur)])
	clear(state)
	state[source] = onPath
	node := source
	for *unsent > 0 {
		if node == sink {
			if g.send(source, sink, unsent, pred, state) <= 0 {
				return ErrInternal
			}
			node = source
			continue
		}
		advanced := false
		pn := potential[node]
		for end := g.offsets[node+1]; cur[node] < end; cur[node]++ {
			e := &g.edges[cur[node]]
			head := int(e.head)
			if e.capacity > 0 && state[head] == open && distance[head] <= target && e.cost+pn == potential[head] {
				pred[head] = cur[node]
				state[head] = onPath
				node = head
				advanced = true
				break
			}
		}
		if advanced {
			continue
		}
		if node == source {
			break
		}
		state[node] = blocked
		node = int(g.edges[g.edges[pred[node]].mate].head)
		cur[node]++
	}
	return nil
}

// send pushes the bottleneck along the pred path ending at sink, reopens its
// nodes, and returns the amount.
func (g *network64) send(source, sink int, unsent *int64, pred []int32, state []uint8) int64 {
	amount := *unsent
	for v := sink; v != source; {
		e := &g.edges[pred[v]]
		amount = min(amount, e.capacity)
		v = int(g.edges[e.mate].head)
	}
	for v := sink; v != source; {
		e := &g.edges[pred[v]]
		e.capacity -= amount
		g.edges[e.mate].capacity += amount
		state[v] = open
		v = int(g.edges[e.mate].head)
	}
	*unsent -= amount
	return amount
}

// tightInto reports whether a settled node still has a zero-reduced-cost
// residual edge into v; every further shortest path needs one into the sink.
func (g *network64) tightInto(v int, potential, distance []int64, target int64) bool {
	for _, back := range g.edges[g.offsets[v]:g.offsets[v+1]] {
		e := &g.edges[back.mate]
		u := back.head
		if e.capacity > 0 && distance[u] <= target && e.cost+potential[u] == potential[v] {
			return true
		}
	}
	return false
}

// heap64 is a binary min-heap of packed (label, node) keys. Keys order
// exactly as (label, node) pairs, so the pop order matches the 128-bit kernel.
type heap64 struct{ keys []int64 }

func (h *heap64) push(x int64) {
	h.keys = append(h.keys, x)
	h.up(len(h.keys)-1, x)
}

func (h *heap64) up(i int, x int64) {
	keys := h.keys
	for i > 0 {
		parent := (i - 1) / 2
		if x >= keys[parent] {
			break
		}
		keys[i] = keys[parent]
		i = parent
	}
	keys[i] = x
}

// pop moves the hole to a leaf along smaller children, then sifts the last
// key up from there; the last key usually belongs near the bottom.
func (h *heap64) pop() int64 {
	keys := h.keys
	top := keys[0]
	n := len(keys) - 1
	last := keys[n]
	keys = keys[:n]
	h.keys = keys
	if n == 0 {
		return top
	}
	i := 0
	for child := 1; child < n; child = 2*i + 1 {
		if right := child + 1; right < n && keys[right] < keys[child] {
			child = right
		}
		keys[i] = keys[child]
		i = child
	}
	h.up(i, last)
	return top
}
