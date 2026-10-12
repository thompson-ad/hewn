# 0003 — The agent is the interface; MCP tools and the manual are the whole UX

- **Status:** accepted
- **Date:** 2026-10-01
- **Context:** The product promise is "track any program with your own agent". Every earlier Hewn had a UI that competed with the agent for the user's attention and doubled the surface to maintain.
- **Decision:** No UI. The server exposes read and write tools and a short manual that any MCP host loads as instructions. The app stores facts and returns them; the agent interprets, renders, advises only when asked, and owns the confirm-before-write conversation. The two hero operations are the morning read and the post-workout recap; everything else exists to support them.
- **Consequences:** Tool names, descriptions, error hints and effect strings are the user interface and are treated as a contract (snapshotted, widened only). Behaviour that different hosts must share lives in the manual and in tool descriptions, not in prompts the owner writes.
- **Links:** UX §2, §8; design §7, §8.
