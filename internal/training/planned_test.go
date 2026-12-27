package training

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// A {name} finds a movement the same import creates, before the library and
// wherever the creation is in the document (design §5.1, decision 0067).
func TestPlanImportNamesFindPlannedMovements(t *testing.T) {
	t.Parallel()
	unlinked := func(name string, unit MeasureUnit) Movement {
		return Movement{Name: name, RepUnit: unit, Laterality: Bilateral}
	}
	pullUp := Movement{Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}
	paused := pullUp
	paused.Name = "Paused Pull Up"
	create := func(name string, c MovementCreate) []NameResolution {
		return []NameResolution{{Name: name, Movement: MovementRef{Create: &c}}}
	}
	toName := func(name, other string) []NameResolution {
		return []NameResolution{{Name: name, Movement: MovementRef{Name: other}}}
	}
	noneMatch := "1 name matches none of your movements and no library entry, " +
		"so it will become an unlinked movement (no demo, family or equipment): Sled Push"

	tests := []struct {
		name         string
		slots        []DraftSlot
		resolutions  []NameResolution
		wantCreate   []Movement
		wantTargets  []int // per slot, an index into wantCreate
		wantAliases  []string
		wantResolved ResolvedCounts
		wantUnlinked []string
		wantWarnings []string
	}{
		{"the document's own name follows another name's creation, not the library",
			[]DraftSlot{reps("Bar Thing", 3, 5, 8), reps("Pull Up", 3, 5, 8)}, create("Bar Thing", MovementCreate{Name: "Pull Up"}),
			[]Movement{unlinked("Pull Up", Reps)}, []int{0, 0}, []string{"Bar Thing"},
			ResolvedCounts{UnlinkedNew: 2}, []string{"Bar Thing", "Pull Up"}, []string{}},
		{"the document's own name comes before the creation",
			[]DraftSlot{reps("Pull Up", 3, 5, 8), reps("Bar Thing", 3, 5, 8)}, create("Bar Thing", MovementCreate{Name: "Pull Up"}),
			[]Movement{unlinked("Pull Up", Reps)}, []int{0, 0}, []string{"Bar Thing"},
			ResolvedCounts{UnlinkedNew: 2}, []string{"Pull Up", "Bar Thing"}, []string{}},
		{"a creation in seconds shared by a name prescribed in reps",
			[]DraftSlot{reps("Sled Hold", 3, 5, 8), secs("Prowler", 3, 20, 30)}, create("Prowler", MovementCreate{Name: "Sled Hold"}),
			[]Movement{unlinked("Sled Hold", Seconds)}, []int{0, 0}, []string{"Prowler"},
			ResolvedCounts{UnlinkedNew: 2}, []string{"Sled Hold", "Prowler"},
			[]string{"Sled Hold is prescribed in reps (first at Week 1 Day 1 slot 1), but its movement Sled Hold counts seconds"}},
		{"a name prescribed in both units needs no unit of its own",
			[]DraftSlot{reps("Sled Hold", 3, 5, 8), secs("Sled Hold", 1, 30, 30), reps("Prowler", 3, 5, 8)}, create("Prowler", MovementCreate{Name: "Sled Hold"}),
			[]Movement{unlinked("Sled Hold", Reps)}, []int{0, 0, 0}, []string{"Prowler"},
			ResolvedCounts{UnlinkedNew: 2}, []string{"Sled Hold", "Prowler"},
			[]string{"Sled Hold is prescribed in seconds (first at Week 1 Day 1 slot 2), but its movement Sled Hold counts reps"}},
		{"a resolution names a movement created by default",
			[]DraftSlot{reps("Prowler", 3, 5, 8), reps("Sled Push", 3, 5, 8)}, toName("Prowler", "sled push"),
			[]Movement{unlinked("Sled Push", Reps)}, []int{0, 0}, []string{"Prowler"},
			ResolvedCounts{UnlinkedNew: 2}, []string{"Prowler", "Sled Push"}, []string{noneMatch}},
		{"a variant of a library entry stays separate from the entry's own name",
			[]DraftSlot{reps("Paused Pull Up", 3, 5, 8), reps("Pull Up", 3, 5, 8)}, create("Paused Pull Up", MovementCreate{Name: "Paused Pull Up", LibraryID: "pull-up"}),
			[]Movement{paused, pullUp}, []int{0, 1}, nil,
			ResolvedCounts{LibraryNew: 2}, []string{}, []string{}},
		{"a planned movement linked to the library counts as library_new",
			[]DraftSlot{reps("Prowler", 3, 5, 8), reps("Sled Push", 3, 5, 8)}, create("Prowler", MovementCreate{Name: "Sled Push", LibraryID: "pull-up"}),
			[]Movement{{Name: "Sled Push", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}}, []int{0, 0}, []string{"Prowler"},
			ResolvedCounts{LibraryNew: 2}, []string{}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			imp := plan(t, ImportRequest{Draft: draft(tt.slots), Resolutions: tt.resolutions}, Movements{}, nil)
			if diff := cmp.Diff(tt.wantCreate, imp.Create); diff != "" {
				t.Errorf("create (-want +got):\n%s", diff)
			}
			for i, sl := range imp.Sessions[0].Slots {
				if want := (MovementTarget{New: tt.wantTargets[i]}); sl.Target != want {
					t.Errorf("slot %d target = %+v, want %+v", i+1, sl.Target, want)
				}
			}
			var aliases []string
			for _, a := range imp.Aliases {
				aliases = append(aliases, a.Alias)
			}
			if diff := cmp.Diff(tt.wantAliases, aliases); diff != "" {
				t.Errorf("aliases (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantResolved, imp.Plan.Resolved); diff != "" {
				t.Errorf("resolved (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantUnlinked, imp.Plan.Unlinked); diff != "" {
				t.Errorf("unlinked (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantWarnings, imp.Warnings); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPlanImportPlannedMovementErrors(t *testing.T) {
	t.Parallel()
	named := func(name, other string) NameResolution {
		return NameResolution{Name: name, Movement: MovementRef{Name: other}}
	}
	created := func(name string, c MovementCreate) NameResolution {
		return NameResolution{Name: name, Movement: MovementRef{Create: &c}}
	}
	slots := func() []DraftSlot { return []DraftSlot{reps("Prowler", 3, 5, 8), reps("Sled Push", 3, 5, 8)} }
	tests := []struct {
		name        string
		resolutions []NameResolution
		want        string
	}{
		{"two unknown names that point at each other", []NameResolution{named("Prowler", "Sled Push"), named("Sled Push", "Prowler")},
			`invalid_input: resolutions[0].movement.name: "Sled Push" matches none of your movements and no library entry`},
		{"a name that will only be an alias", []NameResolution{named("Prowler", "Sled Push"), created("Sled Push", MovementCreate{Name: "Sled"})},
			`invalid_input: resolutions[0].movement.name: "Sled Push" matches none of your movements and no library entry`},
		{"two different creations with one name", []NameResolution{
			created("Prowler", MovementCreate{Name: "Sled"}), created("Sled Push", MovementCreate{Name: "Sled", RepUnit: Seconds})},
			`conflict: resolutions[1]: "Sled Push" and another name would create two different movements named Sled Next: give one of them a different name`},
		{"an alias that a new movement takes as its name", []NameResolution{
			created("Prowler", MovementCreate{Name: "Sled Push"}), created("Sled Push", MovementCreate{Name: "Sled"})},
			`conflict: resolutions: "Sled Push" and "Sled Push" would both become the name "sled push"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := planErr(t, ImportRequest{Draft: draft(slots()), Resolutions: tt.resolutions}, Movements{})
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("error\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestPlanWorkoutNamesFindPlannedMovements(t *testing.T) {
	t.Parallel()
	added := func(ref MovementRef) PerformanceIn {
		return PerformanceIn{Status: Added, Movement: &ref, Sets: []SetIn{{Value: 10}}}
	}
	create := func(c MovementCreate) PerformanceIn { return added(MovementRef{Create: &c}) }
	name := func(n string) PerformanceIn { return added(MovementRef{Name: n}) }
	sled := MovementCreate{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral}
	unlinkedPullUp := MovementCreate{Name: "Pull Up", RepUnit: Reps, Laterality: Bilateral}

	tests := []struct {
		name        string
		perfs       []PerformanceIn
		wantCreate  []string // each planned movement's name and library id
		wantTargets []int
	}{
		{"named after it is created", []PerformanceIn{create(sled), name("sled  push")}, []string{"Sled Push "}, []int{0, 0}},
		{"named before it is created", []PerformanceIn{name("sled push"), create(sled)}, []string{"Sled Push "}, []int{0, 0}},
		{"ahead of the library", []PerformanceIn{create(unlinkedPullUp), name("Pull Up")}, []string{"Pull Up "}, []int{0, 0}},
		{"ahead of the library, named first", []PerformanceIn{name("Pull Up"), create(unlinkedPullUp)}, []string{"Pull Up "}, []int{0, 0}},
		{"a variant stays separate", []PerformanceIn{create(MovementCreate{Name: "Paused Pull Up", LibraryID: "pull-up"}), name("Pull Up")},
			[]string{"Paused Pull Up pull-up", "Pull Up pull-up"}, []int{0, 1}},
		{"movements are created in the order first named", []PerformanceIn{name("Push Up"), name("Sled Push"), create(unlinkedPullUp), create(sled)},
			[]string{"Push Up push-up", "Sled Push ", "Pull Up "}, []int{0, 1, 2, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := planWorkout(t, Recap{In: WorkoutIn{Gym: "Home", Performances: tt.perfs}, Profile: DefaultProfile("2026-10-01T00:00:00Z")})
			var created []string
			for _, m := range p.Create {
				created = append(created, m.Name+" "+m.LibraryID)
			}
			if diff := cmp.Diff(tt.wantCreate, created); diff != "" {
				t.Errorf("create (-want +got):\n%s", diff)
			}
			for i, target := range p.Targets {
				if want := (MovementTarget{New: tt.wantTargets[i]}); target != want {
					t.Errorf("performance %d target = %+v, want %+v", i+1, target, want)
				}
			}
		})
	}
}

// A creation that is itself an error plans nothing, so the name before it is
// still the first error.
func TestAMalformedCreationPlansNothing(t *testing.T) {
	t.Parallel()
	name := MovementRef{Name: "Sled Push"}
	create := &MovementCreate{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral}
	tests := []struct {
		name string
		ref  MovementRef
	}{
		{"a name and a create", MovementRef{Name: "Sled Push", Create: create}},
		{"an id and a create", MovementRef{ID: "mov_x", Create: create}},
		{"a create without its unit", MovementRef{Create: &MovementCreate{Name: "Sled Push", Laterality: Bilateral}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := planWorkoutErr(t, Recap{Profile: DefaultProfile("2026-10-01T00:00:00Z"), In: WorkoutIn{Gym: "Home", Performances: []PerformanceIn{
				{Status: Added, Movement: &name, Sets: []SetIn{{Value: 10}}},
				{Status: Added, Movement: &tt.ref, Sets: []SetIn{{Value: 8}}},
			}}})
			want := `invalid_input: performances[0].movement.name: "Sled Push" matches none of your movements and no library entry`
			if !strings.HasPrefix(got, want) {
				t.Errorf("error\n got %s\nwant %s", got, want)
			}
		})
	}
}

func TestMovementTargetStoredID(t *testing.T) {
	t.Parallel()
	created := []string{"mov_a", "mov_b"}
	tests := []struct {
		name   string
		target MovementTarget
		want   string
	}{
		{"an existing movement", MovementTarget{ID: "mov_x", New: -1}, "mov_x"},
		{"a planned movement", MovementTarget{New: 1}, "mov_b"},
		{"nothing, as for a dropped slot", MovementTarget{New: -1}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.target.StoredID(created); got != tt.want {
				t.Errorf("StoredID = %q, want %q", got, tt.want)
			}
		})
	}
}
