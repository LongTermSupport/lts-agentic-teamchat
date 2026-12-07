## 11:06 · finding · — — layout, plugin markdown, CI evidence

Task 1.2's layout is written to LAYOUT.md from fedora-desktop `a588f2e9e`: the 24 packages of
its `teamchatAPI` list are public at the module root, the other 62 teamchat packages go under
`internal/`, three commands (`teamchat-loadgen` is in the teamchat group too) and the plugin under
`plugin/`. The trees import sixteen fedora-desktop packages outside teamchat, every one in the kit
group; the Dependencies list named eight, and now names all sixteen. Two v1 packages,
`migrate/v1` and `v1names`, are imported by moving packages, so a lift and shift cannot leave them
behind while Task 2.1 refuses any v1 name: left to the reviewer.

Task 1.3's probe ran the `markdown_organization` handler (daemon 3.76.0) directly on Write
payloads with this repository's own `.claude/hooks-daemon.yaml`, as this clone has no daemon
installed. Without `extra_allowed_markdown_paths` both `plugin/teamchat/skills/*/SKILL.md` were
denied (the plugin-root rule needs `.claude-plugin/plugin.json` on disk, which arrives only with
the import); with `^plugin/teamchat/.*\.md$` both are allowed, while `plugin/notes.md` and
`src/notes.md` stay denied.

Tasks 5.1 and 5.2 are ticked from `gh api` reads: `main` holds the reusable-workflow commits, its
protection requires the eight `requiredChecks` names, and the full-mode arm64 go-qa job of run
47409270157 installed golangci-lint and ast-grep itself with no seed step.
