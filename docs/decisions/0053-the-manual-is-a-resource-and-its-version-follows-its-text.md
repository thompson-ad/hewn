# 0053 — The manual is a resource, and its version follows its text

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - `get_next_session` carries the 7 KB manual on every call. A 6-slot session with no history is 12 KB, so over a long conversation the manual is the largest repeated cost (`docs/stress-test-2026-10-24.md`, finding 11). The report suggested a `known_manual_version` input, and the manual as an MCP resource (roadmap step 8), which go-sdk v1.8.0 supports with `Server.AddResource`.
  - The manual's version was the constant `"v2"`. The manual's text changed several times since (decisions 0045, 0047, 0048) while its version stayed `"v2"`. A version that doesn't change with the text can't tell a caller whether the copy it holds is current.
- **Decision:**
  - **The manual is the resource `hewn://manual`,** `text/markdown`, listed with its title, its size and its version in the description. Reading it returns the text with `ttlMs` 3,600,000 and `cacheScope` public, because it is fixed for the life of the binary and the same for every user. The SDK infers the resources capability from it.
  - **`manual.version` is the title's edition, then the first 8 hex digits of the text's SHA-256:** `v2.` and 8 hex digits. The binary computes it from the embedded text when it starts, so any change to the text changes the version, with no step anyone can forget. The edition in the title (`(v2)`) changes by hand only when the manual is rewritten. A test checks that the version starts with the title's edition.
  - **`get_next_session` takes an optional `known_manual_version`.** When it equals the current version, `manual.text` is `""`, and the field stays present (roadmap rule 2). Any other value returns the full text, `"v2"` included, so a stale or guessed version costs only the bytes it was trying to save.
  - **The manual's opening names both places** and says to pass `manual.version` back as `known_manual_version` once it has been read. It still stands in the first 2,048 bytes with the confirm rule (decision 0040).
  - **The server instructions are unchanged.** They are the same text, with no version in them: a version computed from the text can't be part of it.
- **Consequences:**
  - An agent that follows the manual pays for it once per conversation: the first session read carries it, and later ones carry 30 bytes.
  - An agent whose context lost the manual but kept the version would get an empty text. The manual's opening and the resource are the way back. That risk is the price of the saving, and it is the agent's own choice to pass the version.
  - `manual.version` reads `v2.` and a hash instead of `v2`. Its schema doesn't change: it is still a string. A53 checks the edition, and A72 the rest.
  - S15 and every later change to the manual change its version without anyone touching it.
- **Links:** design §7.1, §7.4, §8, §11.2 (A40, A53, A72); `docs/stress-test-2026-10-24.md` finding 11 and the SDK table; roadmap step 8; decisions 0015, 0040.
