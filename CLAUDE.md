# i18n

See README.md for what this repository holds.

## Skills

- This package's skill is `.claude/skills/i18n/SKILL.md` and neozp's design rules are `.claude/skills/neozp/SKILL.md`; Claude Code loads both in every session here, on a laptop or in the cloud. Identical copies for agy are in `.agents/skills/`, and `GEMINI.md` points Gemini to them. CI fails when the copies differ.
- Update this package's skill in the same pull request as any public API change, and copy it to `.agents/skills/i18n/`. `.claude/skills/neozp/` is vendored from epistemer/neozp: change it there.
- The skills of the neozp packages this one uses are in their own repositories: [cfgx](https://github.com/epistemer/cfgx/blob/main/.claude/skills/cfgx/SKILL.md), [genx](https://github.com/epistemer/genx/blob/main/.claude/skills/genx/SKILL.md). Read the ones your change touches.
