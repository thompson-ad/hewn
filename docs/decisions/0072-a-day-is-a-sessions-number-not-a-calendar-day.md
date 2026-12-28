# 0072 — A day is a session's number, not a calendar day, and Hewn knows nothing of rest days

- **Status:** accepted; reverses one consequence of 0069 (a day number no week has is a rest day, and draws no warning) and restores 0036's reading of a gap, said once for the program
- **Date:** 2026-12-28
- **Context:**
  - On the first day of a real 11-week program, a user's import preview told them "rest day was on Wednesday". They rest on Sundays, and had not asked. The program's source fixes rest on its Day 3, a Monday start made that Wednesday, and the manual said to keep the program's own day numbers.
  - The server was right throughout. A rest day was never a session, position never waited for one, and any order was allowed. The calendar came in through words: a gap between Day 2 and Day 4, weekdays in titles, dates in week titles, and a week note naming the rest day. Every session read would have repeated them.
  - 0069 gave a gap in day numbers a meaning, "a rest day", so Hewn did have an opinion about which day was for what. UX principle 5 says there is no calendar.
- **Decision:**
  1. **A day is a session's number** within its week or rotation, from 1 without gaps. A week is a set of sessions done in any order over however many days it takes.
  2. **Hewn knows nothing of rest days.** It never expects, records or infers one. Rest is the time between workouts.
  3. **The agent numbers the days and leaves the calendar out**: no rest days, and no weekdays or dates in titles and notes unless the user says their days are fixed. What a rest day asks for, such as mobility, goes in the week notes with no day named.
  4. **The agent doesn't bring it up.** Unless asked, it says nothing of rest days, of when a session is due, or of the user being behind.
  5. **The preview warns once when no week has a day number** from 1 to the last. A number that only some weeks lack still warns for each of those weeks.
- **Consequences:**
  - The manual does the work and the warning is the backstop, for hosts that cut the manual short. The warning also covers a day lost from every week, which 0069 let pass.
  - Before 0069 this gap warned in every week, eleven times for this program. It is one line now.
  - **Hewn doesn't renumber.** Its "Day 4" would stop matching the document's, and the source document, `resume_at` and what the user calls the session would disagree. A gap imports as written.
  - Without weekdays, "show me Wednesday's session" may need a question back. That is the price of titles that stay true after a missed day.
  - A week is closed only by its sessions. Moving on to the next week with one left over leaves it next until it is done or skipped, as before: closing it would drop a session without anyone saying so.
  - Nothing stored changes. A program already imported keeps its numbers, titles and notes until it is imported again.
  - No tool contract, table or position rule changes.
  - **Rejected:** inferring a rest day when the next week begins. It would be a fact nobody stated, about a day on which nobody used Hewn, and nothing would read it.
- **Links:** `GLOSSARY.md` (Week, Day, Rest day); UX §2, §3, §5.1, §6, §7, §8; design §5.2, §8, §11.2 (A59, A90); decisions 0036, 0053, 0069; `docs/qa-script.md` part 11.
