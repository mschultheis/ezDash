## What and why

<!-- What does this change and why? Link the issue: "Closes #123". -->

## Checklist

- [ ] The PR title follows [Conventional Commits](https://www.conventionalcommits.org/) (`feat(scope): ...`, `fix(scope): ...`)
- [ ] `just test` passes (Go race tests, vitest, svelte-check)
- [ ] Config changes: `just schema` is run and the docs are updated
- [ ] UI text goes through `web/messages/en.json` and `de.json`
- [ ] No secrets, tokens or private hostnames in code, tests or screenshots
