package training

import "fmt"

// MovementTarget is the movement a slot, a performance or an alias will
// point at: an existing movement's ID, or the index of a planned movement
// (New >= 0).
type MovementTarget struct {
	ID  string
	New int // index into the plan's Create; -1 for an existing movement
}

// StoredID is the id the commit stores for t, once the planned movements
// have the ids created, in plan order; "" when t points at nothing.
func (t MovementTarget) StoredID(created []string) string {
	if t.New >= 0 {
		return created[t.New]
	}
	return t.ID
}

// plannedMovements are the movements one write will create, and what each
// reference in that write means given them (design §5.1, decision 0067). It
// knows every {create}, and every movement created by default, before it
// settles a name, so where in the write a name comes doesn't matter.
type plannedMovements struct {
	ms     Movements
	lib    *Library
	byName map[string]plannedMovement // Key(name) → what a {name} finds, before the library
	create []Movement                 // what the settled references create, in the order first settled
	shared map[string]int             // Key(name) → index into create
}

type plannedMovement struct {
	Resolution
	byDefault bool // created for a name that matches nothing, not by a {create}
}

// writeRef is one of a write's references to a movement.
type writeRef struct {
	ref      MovementRef
	defaults CreateDefaults
	orCreate bool // a {name} that matches nothing is created, unlinked, from defaults
}

// settledRef is what a reference means in its write.
type settledRef struct {
	Resolution
	Target    MovementTarget
	ByDefault bool // the planned movement is one created for a name that matches nothing
}

// planMovements finds the movements refs create, by a {create} or by default.
// A reference that is itself wrong creates nothing here: settle returns its
// error, in the caller's order.
func planMovements(refs []writeRef, ms Movements, lib *Library) *plannedMovements {
	p := &plannedMovements{ms: ms, lib: lib, byName: map[string]plannedMovement{}, shared: map[string]int{}}
	add := func(ref MovementRef, defaults CreateDefaults, byDefault bool) {
		res, err := Resolve(ref, ms, lib, defaults)
		if err != nil || !res.Planned() {
			return
		}
		k := Key(res.Movement.Name)
		if _, dup := p.byName[k]; !dup { // a different second one is a clash when it is settled
			p.byName[k] = plannedMovement{res, byDefault}
		}
	}
	for _, r := range refs {
		if r.ref.Create != nil {
			add(r.ref, r.defaults, false)
		}
	}
	// A name matches nothing only once every {create} is known.
	for _, r := range refs {
		if _, planned := p.byName[Key(r.ref.Name)]; planned || !r.orCreate {
			continue
		}
		if res, err := Resolve(r.ref, ms, lib, CreateDefaults{}); err == nil && res.Status == ResolvedUnresolved {
			add(MovementRef{Create: &MovementCreate{}}, r.defaults, true)
		}
	}
	return p
}

// settle says what r, one of the references p was planned from, means: the
// user's movement, a planned one, or the library's entry, in that order for a
// {name}. Every reference to a planned movement shares it. The caller words
// what settle leaves to it: the statuses unresolved, name_used and clash.
func (p *plannedMovements) settle(r writeRef) (settledRef, *Error) {
	var s settledRef
	// A planned movement never has a name the user's movements have, so
	// finding it first can't hide one of theirs.
	if m, ok := p.byName[Key(r.ref.Name)]; ok && r.ref == (MovementRef{Name: r.ref.Name}) {
		s.Resolution, s.ByDefault = m.Resolution, m.byDefault
	} else {
		var err *Error
		if s.Resolution, err = Resolve(r.ref, p.ms, p.lib, r.defaults); err != nil {
			return settledRef{}, err
		}
	}
	s.Target = MovementTarget{ID: s.Movement.ID, New: -1}
	if !s.Planned() {
		return s, nil
	}
	k := Key(s.Movement.Name)
	i, shared := p.shared[k]
	switch {
	case !shared:
		i = len(p.create)
		p.shared[k] = i
		p.create = append(p.create, s.Movement)
	case p.create[i] != s.Movement:
		s.Status = ResolvedClash
		return s, nil
	}
	s.Target = MovementTarget{New: i}
	return s, nil
}

// checkAliases refuses aliases that would claim one key twice, between them
// or with a planned movement's own name.
func (p *plannedMovements) checkAliases(aliases []PlannedAlias) *Error {
	names := make([]string, 0, len(p.create)+len(aliases))
	for _, m := range p.create {
		names = append(names, m.Name)
	}
	for _, a := range aliases {
		names = append(names, a.Alias)
	}
	seen := map[string]string{}
	for _, name := range names {
		k := Key(name)
		if other, dup := seen[k]; dup {
			return Conflict("resolutions", fmt.Sprintf("%q and %q would both become the name %q", other, name, k)).
				WithHint("resolve one of them to the other's movement, or give it a different name with {create: {name: …}}")
		}
		seen[k] = name
	}
	return nil
}
