package search

import (
	"fmt"
	"math"
	"slices"

	"github.com/forsakenhug/rinha-backend-2026/internal/features"
)

const (
	Neighbors = 5
	scale     = 10_000
	leafSize  = 32
)

type packed [features.Dimensions]int16

type record struct {
	vector packed
	id     uint32
	fraud  bool
}

type branch struct {
	low, high   packed
	from, to    int
	left, right int
}

type Index struct {
	rows []record
	tree []branch
}

type Neighbor struct {
	Row             uint32
	Fraud           bool
	SquaredDistance float64
}

func pack(values []float64) (packed, error) {
	var out packed
	if len(values) != len(out) {
		return out, fmt.Errorf("expected %d dimensions, got %d", len(out), len(values))
	}
	for j, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < -1 || value > 1 {
			return out, fmt.Errorf("dimension %d is out of range", j)
		}
		rounded := math.Round(value * scale)
		if math.Abs(value-rounded/scale) > 1e-12 {
			return out, fmt.Errorf("dimension %d exceeds reference precision", j)
		}
		out[j] = int16(rounded)
	}
	return out, nil
}

func (x *Index) Len() int { return len(x.rows) }

func (x *Index) build(from, to int) int {
	b := branch{low: x.rows[from].vector, high: x.rows[from].vector, from: from, to: to}
	part := x.rows[from:to]
	for _, r := range part[1:] {
		for j, v := range r.vector {
			b.low[j], b.high[j] = min(b.low[j], v), max(b.high[j], v)
		}
	}
	id := len(x.tree)
	x.tree = append(x.tree, b)
	if len(part) <= leafSize {
		return id
	}
	dimension := 0
	for j := 1; j < len(b.low); j++ {
		if b.high[j]-b.low[j] > b.high[dimension]-b.low[dimension] {
			dimension = j
		}
	}
	pivot := b.low[dimension] + (b.high[dimension]-b.low[dimension])/2
	i, j := 0, len(part)-1
	for i <= j {
		if part[i].vector[dimension] <= pivot {
			i++
			continue
		}
		part[i], part[j] = part[j], part[i]
		j--
	}
	if i < len(part)/8 || i > len(part)-len(part)/8 {
		slices.SortFunc(part, func(a, b record) int {
			return int(a.vector[dimension]) - int(b.vector[dimension])
		})
		i = len(part) / 2
	}
	left := x.build(from, from+i)
	right := x.build(from+i, to)
	x.tree[id].left, x.tree[id].right = left, right
	return id
}

func (b branch) lowerBound(q features.Vector) float64 {
	var distance float64
	for j, value := range q {
		lo, hi := float64(b.low[j])/scale, float64(b.high[j])/scale
		d := value - min(max(value, lo), hi)
		distance += d * d
	}
	return distance
}

func (x *Index) Nearest(q features.Vector) (result [Neighbors]Neighbor) {
	for n := range result {
		result[n] = Neighbor{Row: math.MaxUint32, SquaredDistance: math.Inf(1)}
	}
	if x.Len() != 0 {
		x.visit(0, q, &result)
	}
	return result
}

func (x *Index) visit(node int, q features.Vector, result *[Neighbors]Neighbor) {
	b := x.tree[node]
	if b.left == 0 {
		for _, r := range x.rows[b.from:b.to] {
			var distance float64
			for j, value := range q {
				d := value - float64(r.vector[j])/scale
				distance += d * d
			}
			pos := Neighbors - 1
			worst := result[pos]
			if distance > worst.SquaredDistance || (distance == worst.SquaredDistance && r.id >= worst.Row) {
				continue
			}
			for pos > 0 {
				prev := result[pos-1]
				if distance > prev.SquaredDistance || (distance == prev.SquaredDistance && r.id >= prev.Row) {
					break
				}
				result[pos] = prev
				pos--
			}
			result[pos] = Neighbor{Row: r.id, Fraud: r.fraud, SquaredDistance: distance}
		}
		return
	}
	first, second := b.left, b.right
	near, far := x.tree[first].lowerBound(q), x.tree[second].lowerBound(q)
	if far < near {
		first, second, near, far = second, first, far, near
	}
	if near <= result[Neighbors-1].SquaredDistance {
		x.visit(first, q, result)
	}
	if far <= result[Neighbors-1].SquaredDistance {
		x.visit(second, q, result)
	}
}
