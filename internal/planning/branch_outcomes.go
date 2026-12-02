package planning

import (
	"fmt"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const (
	maxOutcomeGateways = 6
	maxOutcomeRows     = 20
	maxOutcomeChain    = 4
	maxOutcomeWalk     = 12
	maxOutcomeRowRunes = 360
	outcomeRadius      = 2
)

// branchOutcomeTable lists every outgoing path of the diverging gateways near
// a change, derived only from the before/after BPMN graphs. Each row ends with
// NEW, UNCHANGED, CHANGED or REMOVED so the planner and reviewer see which
// sibling outcomes the change must leave as they are (e.g. a manual reject
// beside a new automatic check). No source or evaluation material is used.
func branchOutcomeTable(pc *domain.ProcessContext, ids []string) []string {
	if pc == nil || pc.After == nil {
		return nil
	}
	gateways := nearbyDivergingGateways(pc, ids)
	var rows []string
	for _, gw := range gateways {
		after := gatewayRows(pc.After, gw)
		var before map[string]outcomeRow
		if pc.Before != nil {
			before = gatewayRows(pc.Before, gw)
		}
		flows := make([]string, 0, len(after))
		for flow := range after {
			flows = append(flows, flow)
		}
		sort.Strings(flows)
		for _, flow := range flows {
			status := "NEW"
			if old, ok := before[flow]; ok {
				if old == after[flow] {
					status = "UNCHANGED"
				} else if old.cond != after[flow].cond {
					status = fmt.Sprintf("CHANGED; before [%s] -> %s", old.cond, old.chain)
				} else {
					status = "CHANGED; before -> " + old.chain
				}
			}
			rows = append(rows, boundedRunes(after[flow].String()+" => "+status, maxOutcomeRowRunes))
		}
		var removed []string
		for flow, old := range before {
			if _, ok := after[flow]; !ok {
				removed = append(removed, boundedRunes(old.String()+" => REMOVED", maxOutcomeRowRunes))
			}
		}
		sort.Strings(removed)
		rows = append(rows, removed...)
		if len(rows) >= maxOutcomeRows {
			return rows[:maxOutcomeRows]
		}
	}
	return rows
}

func graphOutgoing(g *domain.Graph, id string) []string {
	if g == nil {
		return nil
	}
	if g.Outgoing != nil {
		if out, ok := g.Outgoing[id]; ok {
			return out
		}
	}
	var out []string
	for fid, f := range g.Flows {
		if f != nil && f.SourceRef == id {
			out = append(out, fid)
		}
	}
	sort.Strings(out)
	return out
}

func graphIncoming(g *domain.Graph, id string) []string {
	if g == nil {
		return nil
	}
	if g.Incoming != nil {
		if in, ok := g.Incoming[id]; ok {
			return in
		}
	}
	var in []string
	for fid, f := range g.Flows {
		if f != nil && f.TargetRef == id {
			in = append(in, fid)
		}
	}
	sort.Strings(in)
	return in
}

func isDivergingGateway(g *domain.Graph, id string) bool {
	el := g.Elements[id]
	return el != nil && strings.Contains(strings.ToLower(el.Type), "gateway") && len(graphOutgoing(g, id)) > 1
}

// nearbyDivergingGateways walks both graphs up to outcomeRadius elements away
// from the changed elements (flows count through their endpoints) and returns
// the diverging gateways it meets, nearest first.
func nearbyDivergingGateways(pc *domain.ProcessContext, ids []string) []string {
	dist := map[string]int{}
	var queue []string
	push := func(id string, d int) {
		if id == "" {
			return
		}
		if old, ok := dist[id]; ok && old <= d {
			return
		}
		dist[id] = d
		queue = append(queue, id)
	}
	for _, id := range ids {
		for _, g := range []*domain.Graph{pc.After, pc.Before} {
			if g == nil {
				continue
			}
			if f := g.Flows[id]; f != nil {
				push(f.SourceRef, 0)
				push(f.TargetRef, 0)
			} else if g.Elements[id] != nil {
				push(id, 0)
			}
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		d := dist[id]
		if d >= outcomeRadius {
			continue
		}
		for _, g := range []*domain.Graph{pc.After, pc.Before} {
			if g == nil {
				continue
			}
			for _, fid := range graphOutgoing(g, id) {
				if f := g.Flows[fid]; f != nil {
					push(f.TargetRef, d+1)
				}
			}
			for _, fid := range graphIncoming(g, id) {
				if f := g.Flows[fid]; f != nil {
					push(f.SourceRef, d+1)
				}
			}
		}
	}
	var gateways []string
	for id := range dist {
		if isDivergingGateway(pc.After, id) || (pc.Before != nil && isDivergingGateway(pc.Before, id)) {
			gateways = append(gateways, id)
		}
	}
	sort.Slice(gateways, func(i, j int) bool {
		if dist[gateways[i]] != dist[gateways[j]] {
			return dist[gateways[i]] < dist[gateways[j]]
		}
		return gateways[i] < gateways[j]
	})
	if len(gateways) > maxOutcomeGateways {
		gateways = gateways[:maxOutcomeGateways]
	}
	return gateways
}

func outcomeLabel(el *domain.Element) string {
	name := el.Name
	if name == "" {
		name = el.ID
	}
	kind := strings.ToLower(el.Type)
	label := fmt.Sprintf("%q", name)
	switch {
	case strings.Contains(kind, "endevent"):
		label = "end " + label
	case strings.Contains(kind, "gateway"):
		label = "gateway " + label
	}
	if el.State != "" {
		label += " [state " + el.State + "]"
	}
	return label
}

type outcomeRow struct{ gateway, cond, chain string }

func (r outcomeRow) String() string {
	return fmt.Sprintf("%s [%s] -> %s", r.gateway, r.cond, r.chain)
}

// gatewayRows renders, per outgoing flow of gateway id in g, the condition and
// the first elements reached until an end, a loop or the next decision. Joins
// are walked through but not printed; they carry no outcome of their own.
func gatewayRows(g *domain.Graph, id string) map[string]outcomeRow {
	gw := g.Elements[id]
	if gw == nil {
		return nil
	}
	rows := map[string]outcomeRow{}
	for _, fid := range graphOutgoing(g, id) {
		f := g.Flows[fid]
		if f == nil {
			continue
		}
		cond := strings.TrimSpace(f.Condition)
		if cond == "" {
			cond = strings.TrimSpace(f.Name)
		}
		if gw.DefaultFlow == fid {
			if cond == "" {
				cond = "default"
			} else {
				cond += " (default)"
			}
		}
		if cond == "" {
			cond = "unconditional"
		}
		chain := []string{}
		seen := map[string]bool{id: true}
		cur := f.TargetRef
		for step := 0; step < maxOutcomeWalk && cur != "" && len(chain) < maxOutcomeChain; step++ {
			el := g.Elements[cur]
			if el == nil {
				break
			}
			if seen[cur] {
				chain = append(chain, "(loops back)")
				break
			}
			seen[cur] = true
			out := graphOutgoing(g, cur)
			diverging := isDivergingGateway(g, cur)
			if diverging || !strings.Contains(strings.ToLower(el.Type), "gateway") {
				chain = append(chain, outcomeLabel(el))
			}
			if diverging || len(out) != 1 {
				break
			}
			next := g.Flows[out[0]]
			if next == nil {
				break
			}
			cur = next.TargetRef
		}
		rows[fid] = outcomeRow{gateway: outcomeLabel(gw), cond: cond, chain: strings.Join(chain, " -> ")}
	}
	return rows
}

// attachBranchOutcomes fills the bundle-level outcome table once for the
// decisions near any change, so batch and combined prompts carry it once.
func attachBranchOutcomes(b *EvidenceBundle) {
	b.BranchOutcomes = nil
	if b.ProcessContext == nil {
		return
	}
	var ids []string
	for _, c := range b.Changes {
		ids = append(ids, c.ElementID)
		ids = append(ids, c.SupportingFlowIDs...)
	}
	b.BranchOutcomes = branchOutcomeTable(b.ProcessContext, ids)
}
