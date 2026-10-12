# 0012 — Programs arrive as canonical markdown that the agent produces

- **Status:** accepted
- **Date:** 2026-10-02
- **Context:** Users bring programs as PDFs, spreadsheets, CSVs, notes and markdown. Parsing all of them server-side is open-ended work; asking the agent to emit a 540-slot JSON document in one tool call is error-prone; the reference 30-week program is already markdown.
- **Decision:** One small grammar: week headers, day headers, a table with an exercise column and a sets × reps column. The agent converts anything else into it. The parser is pure, line-numbered, fuzzed, and keeps the submitted text byte for byte alongside the parsed form.
- **Consequences:** New input formats cost nothing server-side. Supersets, tempo and coach notes stay in the retained source for the agent to consult rather than being structured. Roadmap step 6 widens the grammar for programs without weeks and for prescribed loads without changing what exists.
- **Links:** design §5.2, §5.3; UX §5.1, §9.
