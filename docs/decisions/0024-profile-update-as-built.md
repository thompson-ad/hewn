# 0024 — Profile update as built: replace is exact, append trims, and the body has a ceiling

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** W4 added `update_profile` (design §5.6, §7.4): `replace` sets the body to the input, which is required and may be empty; `append` joins the trimmed old body, a blank line and the trimmed input; units are kg or lb and the timezone must load. The design was silent on telling an absent body from an empty one, on appending nothing, on the size of the body, and on what the effects say.
- **Decision:**
  - `body` is a nullable string (`*string`): absent or null is "no body", `""` is an empty one. `replace` without a body is `invalid_input` on `body`; `replace` stores the input byte for byte (no trim). `append` with a body that trims to nothing only trims the old body; `append` with no body, units or timezone is `invalid_input`; `append` onto an empty body is just the trimmed input, with no leading blank line.
  - The body is at most 20,000 characters after the update (`invalid_input` with a hint to condense it). `timezone` must load with `time.LoadLocation` and must not be `Local`, which names the server's zone rather than the user's; `time/tzdata` is embedded, so the answer does not depend on the host.
  - Effects: `Replaces the profile body`, `Clears the profile body`, `Appends N characters to the profile body`, `Sets units to lb (was kg)`, `Sets timezone to … (was …)`, or `Leaves the profile as it is`. Changing units warns that recorded loads keep their own units. The commit reads the profile back and returns it as `Committed<Profile>`; `updated_at` is the request's time.
- **Consequences:** An agent cannot wipe the profile by forgetting the body on a replace. A profile that grows without condensing is stopped at a size the session read can still return. A body's exact formatting survives a replace, so the user's markdown is theirs.
- **Links:** design §5.6, §5.7, §7.3, §7.4, §8 (keep the profile condensed); UX §3 (Profile), §5.1, §5.6; decision 0015.
