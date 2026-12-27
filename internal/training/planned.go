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
// knows every creation before it settles a name, so where in the write a
// name comes doesn't matter.
type plannedMovements struct {
	ms     Movements
	lib    *Library
	byName map[string]plannedMovement // Key(name) → what a {name} finds, before the library
	create []Movement                 // what the settled references create, in the order first settled
	index  map[string]int             // Key(name) → index into create
}

type plannedMovement struct {
	Movement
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

// planMovements finds every movement refs create. A reference that is
// itself wrong creates nothing here: settle returns its error, in the
// caller's order.
func planMovements(refs []writeRef, ms Movements, lib *Library) *plannedMovements {
	p := &plannedMovements{ms: ms, lib: lib, byName: map[string]plannedMovement{}, index: map[string]int{}}
	add := func(create MovementCreate, defaults CreateDefaults, byDefault bool) {
		res, err := Resolve(MovementRef{Create: &create}, ms, lib, defaults)
		if err != nil || !res.Planned() {
			return
		}
		if k := Key(res.Movement.Name); p.byName[k].Name == "" { // a different second one is a clash when it is settled
			p.byName[k] = plannedMovement{res.Movement, byDefault}
		}
	}
	for _, r := range refs {
		if r.ref.Create != nil {
			add(*r.ref.Create, r.defaults, false)
		}
	}
	// A name matches nothing only once every {create} is known.
	for _, r := range refs {
		if !r.orCreate || p.byName[Key(r.ref.Name)].Name != "" {
			continue
		}
		if res, err := Resolve(r.ref, ms, lib, CreateDefaults{}); err == nil && res.Status == ResolvedUnresolved {
			add(MovementCreate{}, r.defaults, true)
		}
	}
	return p
}

// settle says what ref means: the user's movement, a planned one, or the
// library's entry, in that order for a {name}. Every reference to a planned
// movement shares it. The caller words what settle leaves to it: the
// statuses unresolved, name_used and clash.
func (p *plannedMovements) settle(ref MovementRef, defaults CreateDefaults) (settledRef, *Error) {
	var s settledRef
	// A planned movement never has a name the user's movements have, so
	// finding it first can't hide one of theirs.
	if m, ok := p.byName[Key(ref.Name)]; ok && ref == (MovementRef{Name: ref.Name}) {
		s.Resolution, s.ByDefault = Resolution{Status: plannedStatus(m.Movement), Movement: m.Movement}, m.byDefault
	} else {
		var err *Error
		if s.Resolution, err = Resolve(ref, p.ms, p.lib, defaults); err != nil {
			return settledRef{}, err
		}
	}
	s.Target = MovementTarget{ID: s.Movement.ID, New: -1}
	if !s.Planned() {
		return s, nil
	}
	k := Key(s.Movement.Name)
	i, shared := p.index[k]
	switch {
	case !shared:
		i = len(p.create)
		p.index[k] = i
		p.create = append(p.create, s.Movement)
	case p.create[i] != s.Movement:
		s.Status = ResolvedClash
		return s, nil
	}
	s.Target = MovementTarget{New: i}
	return s, nil
}

func plannedStatus(m Movement) ResolveStatus {
	if m.LibraryID != "" {
		return ResolvedLibraryNew
	}
	return ResolvedUnlinkedNew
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
