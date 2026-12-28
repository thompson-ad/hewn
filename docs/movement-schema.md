# Movement Library Schema

**Schema version 1.3.0 · 609 movements**

This document describes `movement_library.json`: a flat, enriched movement dataset designed so an AI agent (or a human coach) can select, substitute, sequence, and dose exercises programmatically. Every movement from the source Hewn library retains its original demo video URL. The seven beginner staples added in 1.2.0 and the fourteen cardio entries added in 1.3.0 have none yet.

## Root structure

```json
{
  "schema_version": "1.3.0",
  "generated": "2026-12-28",
  "source": "…",
  "movement_count": 609,
  "movements": [ { …movement… } ]
}
```

The original export nested movements under six body-part groups with a single overloaded `variation` string. That grouping is preserved as a plain `body_region` field on each record, and everything the `variation` field used to imply (equipment, pattern, position) has been decomposed into explicit typed fields.

## Movement record

```json
{
  "id": "barbell-rdl",
  "name": "Barbell RDL",
  "source_name": "…only present when the name was cleaned…",
  "body_region": "legs",
  "primary_muscles": ["hamstrings", "glutes"],
  "secondary_muscles": ["spinal_erectors"],
  "movement_pattern": "hinge",
  "family": "rdl",
  "equipment": ["barbell"],
  "mechanic": "compound",
  "laterality": "bilateral",
  "resistance_profile": "lengthened",
  "fatigue_cost": "high",
  "skill_demand": "high",
  "rep_range_fit": [5, 12],
  "rep_unit": "reps",
  "load_progression": "microloadable",
  "caution_tags": ["loaded_hip_hinge"],
  "client_demo": "https://www.youtube.com/watch?v=…"
}
```

### Field reference

| Field | Type | Notes |
|---|---|---|
| `id` | string | Stable slug derived from `name`. Unique across the library. New to this dataset — does not correspond to any Hewn database ID. |
| `name` | string | Cleaned display name. Typos fixed, gym-brand names genericised. |
| `source_name` | string? | The exact original name, present only on the 33 records whose name changed. Use it to trace back to the source export. |
| `body_region` | enum | `arms · back · cardio · chest · core · legs · shoulders`. Coarse grouping from the source, plus `cardio`; use `primary_muscles` for real targeting. |
| `primary_muscles` | enum[] | Muscles the movement is chosen *for*. Count these when tallying weekly volume. Empty for cardio, which never counts as lifting volume. |
| `secondary_muscles` | enum[] | Meaningful assistance work. Common convention: count at 0.5× (or 0×) toward volume. |
| `movement_pattern` | enum | Biomechanical category, for balancing a program (push/pull/hinge/squat…). 40 values, listed below. |
| `family` | enum | Substitution group. Two movements sharing a family fill the same slot in a program — swap freely when equipment is taken or unavailable. 72 values. |
| `equipment` | enum[] | Everything external the movement needs, all of it at once (there are no alternatives). `bodyweight` appears alone when nothing is required. |
| `mechanic` | enum | `compound` (multi-joint) or `isolation` (single-joint). |
| `laterality` | enum | `bilateral · unilateral · alternating`. Unilateral includes per-side work performed one limb at a time (split squats, single-arm rows, B-stance variants). |
| `resistance_profile` | enum | Where in the range of motion tension is highest relative to muscle length: `lengthened · mid · shortened · even`. Heuristic — see caveats. |
| `fatigue_cost` | enum | Systemic/recovery cost: `low · medium · high`. Axially-loaded barbell hinges and squats are high; supported machine and cable isolation is low. |
| `skill_demand` | enum | Technical barrier to a productive set: `low · medium · high`. Gates exercise selection by client training age. |
| `rep_range_fit` | [int, int] | Sensible hypertrophy-oriented dosing window, inclusive. Not a hard limit. For cardio, 600–3,600 seconds, as a guide only. |
| `rep_unit` | enum | `reps` or `seconds`. Timed holds (planks, Copenhagen holds) and cardio use `seconds`. |
| `load_progression` | enum | How load advances: `microloadable · fixed_increments · loadable_bodyweight · bodyweight_only`. |
| `caution_tags` | enum[] | Screening flags for injury history and constraints. Empty array means no notable flags. |
| `client_demo` | string | YouTube demo URL. **Byte-identical to the source export — never regenerated or edited.** A few URLs are intentionally shared between closely related movements, as in the source. An empty string when the movement has no demo: only the seven entries added in 1.2.0 and the fourteen added in 1.3.0, which are not in the source export. |

## Enums

### Muscles (24)

`abs · adductors · biceps · calves · chest · forearms · front_delts · glute_med · glutes · hamstrings · hip_flexors · lats · lower_traps · obliques · quads · rear_delts · rotator_cuff · serratus_anterior · side_delts · spinal_erectors · tibialis_anterior · triceps · upper_back · upper_traps`

Granularity choices worth knowing: `upper_back` bundles rhomboids and mid-traps (row-emphasis work); the three trap regions are otherwise split because shrugs (`upper_traps`), Y-raises (`lower_traps`) and face pulls target them differently. `glutes` means glute max; `glute_med` is split out because abduction and kickback work is programmed separately. `calves` covers both heads — seated versus standing bias is captured by `family` instead. `rotator_cuff` appears only as a secondary (external-rotation components).

### Movement patterns (40)

Lower body: `squat · hinge · hip_thrust · lunge · split_squat · step_up · leg_extension · leg_curl · hip_abduction · hip_adduction · glute_kickback · hip_flexion · calf_raise · tibialis_raise`

Upper push/pull: `horizontal_push · vertical_push · chest_fly · horizontal_pull · vertical_pull · straight_arm_pulldown`

Shoulders/scapula: `lateral_raise · front_raise · y_raise · rear_delt_fly · face_pull · upright_row · scapular_elevation · scapular_protraction · scapular_retraction`

Arms: `elbow_flexion · elbow_extension · wrist_flexion · wrist_extension`

Trunk: `trunk_flexion · trunk_extension · trunk_rotation · trunk_lateral_flexion · anti_extension · anti_lateral_flexion`

Cardio: `cardio`

Notes: leg press and hack squat carry the `squat` pattern (machine-supported knee-plus-hip extension) and are distinguished by family. `hip_thrust` is deliberately separate from `hinge` because its loading, profile and lumbar demands differ. Dips are `vertical_push`. In this library "Lat Raise" always means *lateral* raise (side delts), never lats.

### Families (72)

The substitution layer. Values: `back_extension_hip · back_extension_spinal · biceps_curl · cable_crunch · calf_raise_seated · calf_raise_standing · cardio · chest_fly · chest_press_decline · chest_press_flat · chest_press_incline · close_grip_bench_press · copenhagen · cross_body_triceps_extension · crucifix_raise · crunch · deadlift · dips · face_pull · front_raise · glute_kickback · good_morning · hack_squat · hip_abduction · hip_adduction · hip_flexion_iso · hip_thrust · kettlebell_swing · lateral_raise · leg_curl · leg_extension · leg_press · lunge · lying_triceps_extension · overhead_triceps_extension · plank · preacher_curl · press_around · pull_up · pulldown · push_press · push_up · rdl · rear_delt_fly · rear_delt_row · reverse_crunch · rollout · rotation · row · scapular_protraction · scapular_retraction · shoulder_press · shrug · side_bend · side_plank · single_leg_rdl · sit_up · spider_curl · spinal_articulation · split_squat · squat_db_bw · squat_free_bar · squat_smith · step_up · straight_arm_pulldown · tibialis_raise · triceps_press · triceps_pushdown · upright_row · wrist_extension · wrist_flexion · y_raise`

Distinctions that matter: `back_extension_hip` (hinge at the hips on a 45°/GHD bench — glutes and hamstrings) versus `back_extension_spinal` (articulating the spine — erectors). Chest presses split by angle because incline and flat are not interchangeable slots. `single_leg_rdl` is separate from `rdl` because its balance demand and loading ceiling make it a different programming slot. `squat_free_bar`, `squat_smith` and `squat_db_bw` split the squat family by stability demand. `row` is intentionally one large family — narrow further with `equipment`, `fatigue_cost` and the emphasis encoded in names ("Upper Back Focus", "Lat Focus" also shift `primary_muscles`). `cardio` is one family because any cardio activity can fill a cardio slot; narrow it with `equipment`.

### Equipment (29)

`air_bike · back_extension_bench · band · barbell · bench · bicycle · bodyweight · box · cable · dip_station · dumbbell · elliptical · ez_bar · ghd · jump_rope · kettlebell · machine · pool · preacher_bench · pull_up_bar · rack · rower · ski_erg · smith_machine · stair_climber · stationary_bike · trap_bar · treadmill · trx`

`machine` is generic on purpose: whether a station loads by pin or plates is captured in `load_progression` rather than the equipment tag, so gym-availability filtering stays simple. `band` appears alongside a base implement for banded and reverse-banded variants.

Cardio machines have their own values rather than `machine`: `air_bike`, `elliptical`, `rower`, `ski_erg`, `stair_climber`, `stationary_bike` and `treadmill`. `bicycle` is one ridden outdoors, `pool` is anywhere to swim, and `jump_rope` is the rope. Running and walking outdoors need only `bodyweight`.

`bench` is a flat, incline or decline bench; `rack` is a squat rack, power rack or stands that hold a barbell at height. A bench-press station is both. `back_extension_bench` and `preacher_bench` are separate stations, and a `machine` or `smith_machine` carries its own seat, pad or rack.

- `bench` is on movements whose name or standard setup puts the body on a bench: flat, incline and decline presses, flies, extensions and curls; skull crushers and JM presses; hip thrusts; rear-foot-elevated and Bulgarian split squats; Copenhagen planks; chest-supported work; "Bench Kneeling", "Bench Lying" and bench-assisted dips; "Lying" cable work ("Floor Lying" means the floor); "Seated" work other than at a cable-row station; incline sit-ups and reverse crunches. A cable name with "Incline", "Decline" or "Upright" has it only when the library also has a "Standing" version of that name.
- `rack` is on free-barbell movements that start from a rack: back, front, Zercher and box squats; barbell split squats, lunges and step-ups; good mornings; barbell shoulder presses and the push press; the rack pull; bench presses, the JM press and the floor press.
- Neither is on an elevation any step or plate serves: front-foot or heel elevated split squats, feet-elevated or incline push-ups, feet-elevated inverted rows, deficits.

### Caution tags (8)

| Tag | Flags movements that… |
|---|---|
| `axial_compression` | place a bar (or smith bar) on the torso under vertical load |
| `loaded_hip_hinge` | load the posterior chain in a hinged position (lumbar shear) |
| `loaded_spinal_flexion` | flex the spine under meaningful load |
| `overhead_shoulder` | require loaded shoulder flexion at or near end range |
| `deep_knee_flexion` | drive deep knee angles under load (deficits, heel-elevated, hack/pendulum, front squat) |
| `balance_demanding` | have a real balance component (heel-floating, hover, single-leg RDL) |
| `grip_demanding` | are limited by grip before the target muscle (deadlifts, swings, pull-ups) |
| `ballistic_or_impact` | are explosive or involve impact (swings, jump lunge, push press, running, jump rope) |

These are screening aids, not medical judgments. A client note like "lumbar disc history" maps to excluding or carefully dosing `loaded_hip_hinge` and `loaded_spinal_flexion`; "knee irritation" maps to `deep_knee_flexion`.

## How an agent should use this

**Volume counting.** Tally weekly sets per muscle from `primary_muscles` (1 set = 1 set) and optionally credit `secondary_muscles` at half. `body_region` is too coarse for this — a Romanian deadlift lives in `legs` but is hamstring/glute volume, not "leg" volume.

**Slot design and substitution.** Build sessions as pattern slots (e.g. hinge → horizontal push → vertical pull → …), fill each slot from a `family`, and substitute within the family first when a machine is busy or absent. Cross-family substitution should hold `movement_pattern` and `primary_muscles` constant.

**Equipment filtering.** A client's gym is a set of available `equipment` values; a movement is usable when its equipment array is a subset. Movements listing only `bodyweight` are always available. Name the bench and the rack when the gym has them: without `bench`, the bench press, hip thrust and seated dumbbell work are filtered out, and without `rack`, every free-barbell squat is.

**Profile balancing.** Within a muscle across the week, prefer covering more than one `resistance_profile` — e.g. pair a lengthened-biased press with an even-tension cable fly, or a shortened-biased hip thrust with a lengthened RDL. Reverse-banded variants are tagged `shortened` because the band unloads the stretched position.

**Fatigue and skill budgeting.** Cap `high` fatigue movements per session and per week, sequence them first, and back-fill with `low` cost isolation. Gate `high` skill movements by training age; `low` skill movements are safe defaults for beginners and for high-fatigue contexts like the end of a session.

**Dosing.** Start prescriptions inside `rep_range_fit`, respecting `rep_unit` (planks and Copenhagen holds are prescribed in seconds). Use `load_progression` to pick the progression scheme: add small increments weekly (`microloadable`), progress reps-then-load (`fixed_increments`), add external load to bodyweight (`loadable_bodyweight`), or progress via reps, time, or leverage only (`bodyweight_only`).

## Known limitations

`resistance_profile`, `fatigue_cost`, `skill_demand` and `rep_range_fit` are expert heuristics inferred from names and setups, not measurements — treat them as strong defaults that a coach can override per client. Rep ranges are hypertrophy-oriented; strength or power blocks should override them (a few explicitly ballistic or maximal movements like the push press and rack pull already carry lower ranges). `resistance_profile` in particular compresses real biomechanical nuance into four buckets.

`bench` and `rack` were tagged from names and standard setups (see Equipment). Where a name doesn't say, such as the One-Arm DB Row, side-lying raises or braced cable work, the entry doesn't list a bench even if one is often used. Plates, push-up handles, ab mats and core pads are not in the vocabulary. Because an entry lists everything it needs with no alternatives, the goblet squat lists `dumbbell`, and a kettlebell-only gym won't find it.

## Changes

- **1.3.0 (2026-12-28).** Fourteen cardio entries, in one new family and one new movement pattern, both `cardio`: Stationary Bike, Air Bike, Outdoor Ride, Rowing Machine, Ski Erg, Treadmill Run, Treadmill Walk, Incline Treadmill Walk, Outdoor Run, Outdoor Walk, Stair Climber, Elliptical, Swim and Jump Rope. Each counts seconds, is bilateral, lists no muscles, and has no `source_name` and an empty `client_demo`. `body_region` gains `cardio`, and the equipment vocabulary gains `air_bike`, `bicycle`, `elliptical`, `jump_rope`, `pool`, `rower`, `ski_erg`, `stair_climber`, `stationary_bike` and `treadmill`. Every existing entry is unchanged (decision 0071).
- **1.2.0 (2026-10-25).** Seven beginner staples that a commercial gym's first week uses, each in an existing family: Tricep Pushdown (`triceps_pushdown`, the straight bar or V-bar; the rope is Rope Tricep Extension), Machine Assisted Pull Up (`pull_up`), Pec Deck Fly (`chest_fly`), Dead Bug and Bird Dog (`plank`), Glute Bridge (`hip_thrust`, on the floor with no bar) and DB Walking Lunge (`lunge`). They are not in the source export, so they have no `source_name` and an empty `client_demo`. The vocabularies, and every existing entry, are unchanged (decision 0066).
- **1.1.0 (2026-10-24).** `bench` and `rack` join the equipment vocabulary. 146 entries gain `bench` and 23 gain `rack` (8 gain both). The two goblet squats list `dumbbell` instead of `bodyweight`. Ids, names and every other field are unchanged (decision 0043).
- **1.0.0 (2026-07-04).** The first version.
