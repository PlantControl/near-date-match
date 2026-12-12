package flow

import "github.com/PlantControl/near-date-match/internal/int128"

type edge128 struct {
	capacity int128.Int
	cost     int128.Int
	head     int32
	mate     int32
}

type network128 struct {
	offsets []int32
	edges   []edge128
}

func newNetwork128(p *plan) (*network128, []int32) {
	g := &network128{offsets: p.offsets, edges: make([]edge128, p.offsets[p.size()])}
	next := p.cursors()
	positions := p.build(func(tail, head int, forward, reverse int128.Int, cost int64) int32 {
		f, r := next[tail], next[head]
		next[tail]++
		next[head]++
		c := int128.From64(cost)
		neg, _ := int128.Int{}.Sub(c)
		g.edges[f] = edge128{forward, c, int32(head), r}
		g.edges[r] = edge128{reverse, neg, int32(tail), f}
		return f
	})
	return g, positions
}

// augment sends unsent units from source to sink along successive shortest
// paths, maintaining nonnegative reduced costs with node potentials. Every
// operation is overflow-checked.
func (g *network128) augment(source, sink int, unsent int128.Int) ([]int128.Int, error) {
	size := len(g.offsets) - 1
	potential := make([]int128.Int, size)
	distance := make([]int128.Int, size)
	reached := make([]bool, size)
	pred := make([]int32, size)
	cur := make([]int32, size)
	state := make([]uint8, size)
	var h heap128
	var c checked
	for unsent.Sign() > 0 {
		clear(reached)
		h.items = h.items[:0]
		distance[source], reached[source] = int128.Int{}, true
		h.push(item128{node: int32(source)})

		for len(h.items) > 0 {
			top := h.pop()
			node := int(top.node)
			if distance[node] != top.dist {
				continue
			}
			if node == sink {
				break
			}
			pn := potential[node]
			first, last := g.offsets[node], g.offsets[node+1]
			for index := first; index < last; index++ {
				e := &g.edges[index]
				if e.capacity.IsZero() {
					continue
				}
				head := int(e.head)
				reduced := c.add(e.cost, c.sub(pn, potential[head]))
				if c.overflow {
					return nil, ErrOverflow
				}
				if reduced.Sign() < 0 {
					return nil, ErrInternal
				}
				next := c.add(top.dist, reduced)
				if c.overflow {
					return nil, ErrOverflow
				}
				if !reached[head] || next.Less(distance[head]) {
					distance[head], reached[head] = next, true
					pred[head] = index
					h.push(item128{dist: next, node: int32(head)})
				}
			}
		}
		if !reached[sink] {
			return nil, ErrInfeasible
		}
		target := distance[sink]

		// Capping labels at the sink distance keeps every residual reduced
		// cost nonnegative, including edges out of unreached components and
		// nodes not finalized before the early exit.
		for i := range potential {
			d := target
			if reached[i] && distance[i].Less(target) {
				d = distance[i]
			}
			potential[i] = c.add(potential[i], d)
		}
		if c.overflow {
			return nil, ErrOverflow
		}

		if err := g.blockingFlow(source, sink, potential, distance, reached, target, &unsent, pred, cur, state); err != nil {
			return nil, err
		}
	}
	return potential, nil
}

// blockingFlow is network64.blockingFlow with checked 128-bit values.
func (g *network128) blockingFlow(source, sink int, potential, distance []int128.Int, reached []bool, target int128.Int, unsent *int128.Int, pred, cur []int32, state []uint8) error {
	var c checked
	settled := func(v int) bool { return reached[v] && !target.Less(distance[v]) }
	tight := func(e *edge128, u int) bool {
		return e.capacity.Sign() > 0 && settled(u) && c.add(e.cost, potential[u]) == potential[e.head]
	}
	if err := g.send(source, sink, unsent, pred, state); err != nil {
		return err
	}
	open128 := false
	for _, back := range g.edges[g.offsets[sink]:g.offsets[sink+1]] {
		if tight(&g.edges[back.mate], int(back.head)) {
			open128 = true
			break
		}
	}
	if c.overflow {
		return ErrOverflow
	}
	if unsent.IsZero() || !open128 {
		return nil
	}
	copy(cur, g.offsets[:len(cur)])
	clear(state)
	state[source] = onPath
	node := source
	for unsent.Sign() > 0 {
		if node == sink {
			if err := g.send(source, sink, unsent, pred, state); err != nil {
				return err
			}
			node = source
			continue
		}
		advanced := false
		for end := g.offsets[node+1]; cur[node] < end; cur[node]++ {
			e := &g.edges[cur[node]]
			head := int(e.head)
			if state[head] == open && settled(head) && tight(e, node) {
				pred[head] = cur[node]
				state[head] = onPath
				node = head
				advanced = true
				break
			}
		}
		if c.overflow {
			return ErrOverflow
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

// send pushes the bottleneck along the pred path ending at sink and reopens
// its nodes.
func (g *network128) send(source, sink int, unsent *int128.Int, pred []int32, state []uint8) error {
	var c checked
	amount := *unsent
	for v := sink; v != source; {
		e := &g.edges[pred[v]]
		if e.capacity.Less(amount) {
			amount = e.capacity
		}
		v = int(g.edges[e.mate].head)
	}
	if amount.Sign() <= 0 {
		return ErrInternal
	}
	for v := sink; v != source; {
		e := &g.edges[pred[v]]
		e.capacity = c.sub(e.capacity, amount)
		mate := &g.edges[e.mate]
		mate.capacity = c.add(mate.capacity, amount)
		state[v] = open
		v = int(mate.head)
	}
	*unsent = c.sub(*unsent, amount)
	if c.overflow {
		return ErrOverflow
	}
	return nil
}

type item128 struct {
	dist int128.Int
	node int32
}

func (a item128) less(b item128) bool {
	if c := a.dist.Cmp(b.dist); c != 0 {
		return c < 0
	}
	return a.node < b.node
}

type heap128 struct{ items []item128 }

func (h *heap128) push(x item128) {
	h.items = append(h.items, x)
	i := len(h.items) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if !x.less(h.items[parent]) {
			break
		}
		h.items[i] = h.items[parent]
		i = parent
	}
	h.items[i] = x
}

func (h *heap128) pop() item128 {
	top := h.items[0]
	last := h.items[len(h.items)-1]
	h.items = h.items[:len(h.items)-1]
	n := len(h.items)
	if n == 0 {
		return top
	}
	i := 0
	for {
		child := 2*i + 1
		if child >= n {
			break
		}
		if right := child + 1; right < n && h.items[right].less(h.items[child]) {
			child = right
		}
		if !h.items[child].less(last) {
			break
		}
		h.items[i] = h.items[child]
		i = child
	}
	h.items[i] = last
	return top
}
