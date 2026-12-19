---
title: Agent Skills
summary: Package reusable instructions that Crush can discover, invoke, and control.
description: Load Agent Skills from global and project directories, manage paths and disabled skills, invoke user commands, and control model invocation for custom instructions.
tags: Agent Skills, SKILL.md, user-invocable, disable-model-invocation
---

### Disabling Skills

You can prevent Crush from using certain skills entirely. Disabled skills are
hidden from the agent, including builtin skills and skills discovered from
disk.

<code-group>

```bash title="crushrc"
option disable-skill lany-config
```

```json title="crush.json"
{
  "options": { "disabled_skills": ["lany-config"] }
}
```

</code-group>

### Agent Skills

Crush supports the [Agent Skills](https://agentskills.io) open standard for
extending agent capabilities with reusable skill packages. Skills are folders
containing a `SKILL.md` file with instructions that Crush can discover and
activate on demand.

Keep each skill's `description` trigger-focused: the model sees it in the
available-skills prompt, and descriptions are capped at 200 runes there. Put
the words a user would say to invoke the skill near the start of the
description.

The global paths we looks for skills are:

- `$CRUSH_SKILLS_DIR`
- `$XDG_CONFIG_HOME/agents/skills` or `~/.config/agents/skills/`
- `$XDG_CONFIG_HOME/crush/skills` or `~/.config/crush/skills/`
- `~/.agents/skills/`
- `~/.claude/skills/`
- On Windows, we _also_ look at
  - `%LOCALAPPDATA%\agents\skills\` or `%USERPROFILE%\AppData\Local\agents\skills\`
  - `%LOCALAPPDATA%\crush\skills\` or `%USERPROFILE%\AppData\Local\crush\skills\`
- Additional paths configured with `option skill-path`

To use your own set of global directories instead of the defaults above, list
them with `option global-skill-path`, once per directory.
`option reset global-skill-path` restores the defaults. Setting
`$CRUSH_SKILLS_DIR` replaces the global directories too, with that single
directory, and wins over the option.

On top of that, we _also_ load skills in your project from the following
relative paths:

- `.agents/skills`
- `.crush/skills`
- `.claude/skills`
- `.cursor/skills`

Or load directories of skills specifically in your config. `option
skill-path` takes one directory per call, so repeat it to add more:

<code-group>

```bash title="crushrc"
option skill-path "$HOME/squid-skills"
option skill-path ./other-skills
```

```json title="crush.json"
{
  "options": {
    "skills_paths": ["$HOME/squid-skills", "./other-skills"]
  }
}
```

</code-group>

You can get started with example skills from [anthropics/skills](https://github.com/anthropics/skills):

<code-group>

```bash title="Unix"
# Unix
mkdir -p ~/.config/crush/skills
cd ~/.config/crush/skills
git clone https://github.com/anthropics/skills.git _temp
mv _temp/skills/* . && rm -rf _temp
```

```powershell title="Windows (PowerShell)"
# Windows (PowerShell)
mkdir -Force "$env:LOCALAPPDATA\crush\skills"
cd "$env:LOCALAPPDATA\crush\skills"
git clone https://github.com/anthropics/skills.git _temp
mv _temp/skills/* . ; rm -r -force _temp
```

</code-group>

#### User-Invocable Skills

Skills are invocable as slash commands by default; set `user-invocable: false`
to hide a skill from user invocation. Invoke one inline by typing
`/skill-name` at the start of a prompt (with optional arguments, e.g.
`/code-review src/app.go`). The `/` completion popup groups built-in slash
commands (`/clear`, `/compact [instructions]`, `/context`, `/usage`, `/model`,
`/effort`, `/plan`, `/mode`, `/sessions`, `/mcp`, `/skills`, `/theme`) and
user-invocable skills under separate sections as you type; selecting an entry
inserts `/name ` into the prompt. Non-user-invocable skills are omitted from
the popup and are not resolved from slash prompts. When a skill or custom
command has the same name as a built-in command, the user-defined command
wins and the built-in is hidden and shadowed.

Skills are also listed in the commands palette (<kbd>ctrl+p</kbd>) with a
`user:` or `project:` prefix:

- Skills from global directories show as `user:skill-name`
- Skills from project directories show as `project:skill-name`

When invoked, the skill's instructions are loaded into the conversation context.
`$ARGUMENTS` in the skill body is replaced by the user's arguments; otherwise
the text is appended as the skill's arguments. Optional `argument-hint` text is
shown alongside the skill in the `/` completion popup.

To prevent the model from auto-triggering a skill (while still allowing user invocation), add `disable-model-invocation: true`:

```yaml
---
name: my-skill
description: Only invocable by users, not the model.
disable-model-invocation: true
---
```

Skills with `disable-model-invocation` won't appear in the model's available skills list but can still be invoked manually by users.

