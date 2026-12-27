# 0068 — The landing page says what Hewn needs and leaves where to click to each host's guide

- **Status:** accepted
- **Date:** 2026-12-27
- **Context:** The page at `/` listed the menus to open in Claude and in ChatGPT. Hosts rename and move those menus without notice: by December 2026 the ChatGPT steps told people to turn on developer mode, which OpenAI's guide says is no longer needed. Nothing in the build can notice that, and the person it misleads is a new user on their first visit.
- **Decision:** The page states only what is true of Hewn, in words that fit any assistant: the address, OAuth with nothing to fill in, sign in, the id to send. For where to click and which plans allow it, it links to each host's own guide, by article id with no title in the URL. It names no host's menus, buttons or option labels.
- **Consequences:** A host can redesign its settings without making the page wrong, and another host is one more link. A new user follows two pages instead of one. A guide that is moved or deleted breaks a link, and no test checks that, because the build does not call the hosts. `TestLanding_FrontDoorSaysHowToConnect` holds the links and refuses the old menu names.
- **Links:** design §10.2; decisions 0014, 0020; `docs/runbook.md`, *Connect and enable a user*.
