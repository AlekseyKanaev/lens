package resolver

import (
	"cmp"
	"fmt"
	"go/types"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

type edge struct {
	site   site
	target *projection.View
}

func (r *resolver) link(s site, target types.Type) *projection.View {
	v := r.ensure(target, s.parent.Projection, s.path, s.hint)
	r.edges[s.parent] = append(r.edges[s.parent], edge{s, v})
	return v
}

// A public root may be empty. Every edge to it still needs projected fields.
// Check the completed graph because a child may have been queued after its parent.
func (r *resolver) checkGraph() {
	const (
		visiting = 1
		done     = 2
	)
	state := make(map[*projection.View]int)
	var visit func(*projection.View)
	visit = func(v *projection.View) {
		state[v] = visiting
		for _, e := range r.edges[v] {
			child := e.target
			if len(child.Fields) == 0 {
				name := "nested struct"
				if n, ok := child.Source.(*types.Named); ok {
					name = n.Obj().Name()
				}
				r.fail(v, e.site.field, e.site.path, fmt.Sprintf("%s has no %s fields", name, cmp.Or(v.Projection, "default")))
			}
			switch state[child] {
			case visiting:
				r.fail(v, e.site.field, e.site.path, "recursive projection to "+child.Name)
			case done:
				continue
			default:
				visit(child)
			}
		}
		state[v] = done
	}
	for _, v := range r.plan.Views {
		if state[v] == 0 {
			visit(v)
		}
	}
}

// ancestors includes the view itself and every view with a path to it.
// Adding an edge to any of them would introduce a cycle. One reverse walk
// handles all candidates for a site, even when the interface is any.
func ancestors(parents map[*projection.View][]*projection.View, view *projection.View) map[*projection.View]bool {
	seen := map[*projection.View]bool{view: true}
	work := []*projection.View{view}
	for len(work) > 0 {
		last := len(work) - 1
		v := work[last]
		work = work[:last]
		for _, p := range parents[v] {
			if !seen[p] {
				seen[p] = true
				work = append(work, p)
			}
		}
	}
	return seen
}
