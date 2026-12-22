# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root.
- **`docs/decisions/`**: Hewn's decision records (its ADRs). Read the index in `docs/decisions/README.md`, then the records that touch the area you're about to work in.

If `GLOSSARY.md` doesn't exist, **proceed silently**. Don't flag its absence; don't suggest creating it upfront. The `/domain-modeling` skill creates it lazily when terms actually get resolved.

## Recording a decision

Decision records live in `docs/decisions/`, never `docs/adr/`. A new one:

- takes the next free number after the highest in the directory (`NNNN-slug.md`),
- follows the template in `docs/decisions/README.md` (Status, Date, Context, Decision, Consequences, Links),
- gets a row in that README's index.

A written record is frozen. A reversed decision gets a new record that supersedes the old one, and the old one's Status becomes `superseded by NNNN`; nothing else in it changes. The README says which changes warrant a record.

## File structure

Single-context:

```
/
├── GLOSSARY.md            ← created lazily by /domain-modeling
├── docs/
│   ├── decisions/
│   │   ├── README.md      ← template and index
│   │   ├── 0001-go-single-binary-sqlite-on-the-droplet.md
│   │   └── …
│   ├── ux-spec.md
│   └── system-design.md
└── internal/
```

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids. Until the glossary exists, take terms from `docs/ux-spec.md` and the shared vocabulary in `docs/system-design.md` §7.3.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag decision conflicts

If your output contradicts an existing decision record, surface it explicitly rather than silently overriding:

> _Contradicts decision 0014 (tools are the only way data changes), but worth reopening because…_
