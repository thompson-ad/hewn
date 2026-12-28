# Hewn

The language of an agent-first workout tracker: the user's program, their movements, and what they actually did. Terms not yet listed here keep their meaning from `docs/ux-spec.md` §3.

## Language

### What is trained

**Movement**:
The user's identity for something they train: a lift or a cardio activity. All history attaches to it.
_Avoid_: Exercise, activity, lift (as the general word)

**Cardio**:
Work where what counts is how long it lasted and, optionally, how far it went, done continuously or as rounds. It is defined by what is measured, not by a list of activities.
_Avoid_: Conditioning, running (as the general word), endurance

**Mobility**:
Stretching and movement-quality work a program asks for and Hewn does not track. It is text carried with the program, never a movement, slot, session or workout.
_Avoid_: Mobility session, mobility workout

### The program's week

**Week**:
A numbered set of the program's sessions, done in any order over however many days it takes. It ends when every session in it is done or skipped, never because time has passed.
_Avoid_: Cycle, calendar week

**Session**:
A prescribed unit in the program, identified by position. A lifting day and a cardio day are both sessions.
_Avoid_: Workout (which is what was actually done)

**Day**:
A session's number within its week or rotation, counted from 1 without gaps. It says the order the program suggests, never a day of the calendar.
_Avoid_: Weekday, date

**Rest day**:
A day on which the user does no workout. It is not part of the program: Hewn never expects, records or infers one.

**Prescription**:
What a slot asks for: sets of a rep range or a time range. It is never a load, a distance or a pace.
_Avoid_: Target, dose

**Session notes**:
Text the program carries for one session, shown whenever that session is read. Effort cues, rests, lead-ins and that day's mobility live here.
_Avoid_: Day notes, coach notes

**Effort cue**:
The words that say how hard a cardio slot should feel, such as "conversational" or "near all-out". It is text in the session notes, never a field.
_Avoid_: Intensity, zone, pace target

### What was done

**Set**:
One continuous effort within a performance: its reps or seconds, and where they apply its load, side and distance. A ride is one set; each round of intervals is a set.
_Avoid_: Round, interval, bout (as things that are stored)

**Distance**:
How far a set went: a result of the work, never what a set counts or a slot prescribes. Recorded when known, with its own unit.

**Gym**:
Where a workout was done, in the user's words. A road, a park or a home counts.
_Avoid_: Location, venue
