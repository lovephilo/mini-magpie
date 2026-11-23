package memdistill

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"slices"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// initializeGatewayProgress carries old session marks forward conservatively:
// an old mark may represent any of the recordings then grouped under it.
func (r *ran) initializeGatewayProgress(st State) {
	r.gatewayInitialized = true
	r.gatewayPresent = make(map[string]bool)
	r.gatewayGroups = maps.Clone(st.GatewayGroups)
	if r.gatewayGroups == nil {
		r.gatewayGroups = make(map[string]GatewayGroupProgress)
	}
	r.gatewaySources = maps.Clone(st.GatewaySources)
	if r.gatewaySources == nil {
		r.gatewaySources = make(map[string]GatewaySourceProgress)
	}
	if !st.GatewayInitialized {
		for k, at := range st.Done {
			if _, ok := r.gatewaySources[k]; !ok {
				r.gatewaySources[k] = GatewaySourceProgress{Seen: at, Assumed: at}
			}
		}
	}
}

type gatewaySelection struct {
	sources []usage.GatewayRecordingSource
	seen    map[string]bool
	legacy  []string
}

// gatewayCandidates identifies changed or not-yet-read original sources.
// A short source already inspected without being sent is included when
// another source changes, so their turns can reach the learning threshold.
func (r *ran) gatewayCandidates(st State, s sessions.Session, visibility sessions.GatewayVisibility) gatewaySelection {
	g, ok := usage.GatewaySessionByID(s.Agent, s.ID, nil)
	if !ok {
		return gatewaySelection{}
	}
	for _, agent := range g.RecordingAgents() {
		r.gatewayPresent[gatewaySourceKey(agent, s.ID)] = true
	}
	sources := g.VisibleRecordingSources(visibility)
	if len(sources) == 0 {
		return gatewaySelection{}
	}
	group := key(s)
	groupProgress, known := r.gatewayGroups[group]
	if !known {
		// For an old projected mark there is no record of which sources it
		// covered. Treat the current group as read up to that mark.
		if at := st.Done[group]; !at.IsZero() {
			for _, source := range sources {
				k := gatewaySourceKey(source.Agent, s.ID)
				if _, ok := r.gatewaySources[k]; !ok {
					r.gatewaySources[k] = GatewaySourceProgress{Seen: at, Assumed: at}
				}
			}
		}
	}
	names := make([]string, len(sources))
	for i, source := range sources {
		names[i] = source.Agent
	}
	changed := !known || groupProgress.Pending || !slices.Equal(groupProgress.Sources, names)
	if s.Last.After(groupProgress.Last) {
		groupProgress.Last = s.Last
	}
	groupProgress.Sources = names
	r.gatewayGroups[group] = groupProgress
	for _, source := range sources {
		progress, seen := r.gatewaySources[gatewaySourceKey(source.Agent, s.ID)]
		if !seen || source.Last.After(progress.Seen) {
			changed = true
			break
		}
	}
	if !changed {
		// Keep old versions' projected session marks useful after a remap.
		if at := st.Done[group]; s.Last.After(at) {
			r.done[group] = s.Last
		}
		return gatewaySelection{}
	}
	var pending []usage.GatewayRecordingSource
	for _, source := range sources {
		progress, seen := r.gatewaySources[gatewaySourceKey(source.Agent, s.ID)]
		if !seen || source.Last.After(progress.Read) && source.Last.After(progress.Assumed) {
			pending = append(pending, source)
		}
	}
	groupProgress.Pending = len(pending) > 0
	r.gatewayGroups[group] = groupProgress
	if len(pending) == 0 {
		if s.Last.After(st.Done[group]) {
			r.done[group] = s.Last
		}
		return gatewaySelection{}
	}
	selection := gatewaySelection{sources: pending}
	selected := make(map[string]bool, len(pending))
	for _, source := range pending {
		selected[source.Agent] = true
		progress := r.gatewaySources[gatewaySourceKey(source.Agent, s.ID)]
		if !progress.Read.IsZero() || !progress.Assumed.IsZero() {
			// A continued source is read whole, as before.
			return selection
		}
	}
	for _, source := range sources {
		progress := r.gatewaySources[gatewaySourceKey(source.Agent, s.ID)]
		if len(progress.Sent) > 0 {
			if selection.seen == nil {
				selection.seen = make(map[string]bool)
			}
			for _, hash := range progress.Sent {
				selection.seen[hash] = true
			}
		} else if !selected[source.Agent] && (!progress.Read.IsZero() || !progress.Assumed.IsZero()) {
			selection.legacy = append(selection.legacy, source.Agent)
		}
	}
	return selection
}

func gatewaySourceKey(agent, id string) string { return agent + "/" + id }

// readGateway removes text already sent for the other sources in this group.
// An old mark has no fingerprints and cannot establish what the model saw.
func (r *ran) readGateway(s distillSession) (sessions.Transcript, []string, error) {
	if len(s.gateway.legacy) > 0 {
		// Preserve the uncertainty with the new sources too, including if
		// they are later split from this group. A later request to a source
		// is still read whole, as with every continued conversation.
		r.assumeGatewaySources(key(s.Session), s.ID, s.gateway.sources)
		r.done[key(s.Session)] = s.Last
		return sessions.Transcript{}, nil, fmt.Errorf("previously learned history for %s is unavailable for comparison", s.gateway.legacy[0])
	}
	seen := maps.Clone(s.gateway.seen)
	if seen == nil {
		seen = make(map[string]bool)
	}
	sources := make([]sessions.GatewaySource, 0, len(s.gateway.sources))
	for _, source := range s.gateway.sources {
		sources = append(sources, sessions.GatewaySource{Agent: source.Agent, After: source.After})
	}
	tr, err := sessions.GatewayTranscriptSources(sources, s.ID)
	if err != nil {
		return tr, nil, err
	}
	tr.Parts = slices.DeleteFunc(tr.Parts, func(part sessions.Part) bool {
		line, ok := transcriptLine(part)
		return ok && seen[gatewayTextHash(line)]
	})
	var hashes []string
	for hash := range seen {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	return tr, hashes, nil
}

func gatewayTextHash(line string) string {
	sum := sha256.Sum256([]byte(line))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

func mergeGatewayHashes(old, added []string) []string {
	if len(added) == 0 {
		return old
	}
	unique := make(map[string]bool, len(old)+len(added))
	for _, hash := range old {
		unique[hash] = true
	}
	for _, hash := range added {
		unique[hash] = true
	}
	out := make([]string, 0, len(unique))
	for hash := range unique {
		out = append(out, hash)
	}
	slices.Sort(out)
	return out
}

func (r *ran) finishGatewayGroup(group string) {
	groupProgress := r.gatewayGroups[group]
	groupProgress.Pending = false
	r.gatewayGroups[group] = groupProgress
}

func (r *ran) assumeGatewaySources(group, id string, sources []usage.GatewayRecordingSource) {
	r.finishGatewayGroup(group)
	for _, source := range sources {
		k := gatewaySourceKey(source.Agent, id)
		progress := r.gatewaySources[k]
		if source.Last.After(progress.Seen) {
			progress.Seen = source.Last
		}
		if source.Last.After(progress.Assumed) {
			progress.Assumed = source.Last
		}
		r.gatewaySources[k] = progress
	}
}

func (r *ran) markGatewaySources(group, id string, sources []usage.GatewayRecordingSource, sent bool, hashes []string) {
	r.finishGatewayGroup(group)
	for _, source := range sources {
		k := gatewaySourceKey(source.Agent, id)
		progress := r.gatewaySources[k]
		if source.Last.After(progress.Seen) {
			progress.Seen = source.Last
		}
		if sent && source.Last.After(progress.Read) {
			progress.Read = source.Last
		}
		progress.Sent = mergeGatewayHashes(progress.Sent, hashes)
		r.gatewaySources[k] = progress
	}
}
