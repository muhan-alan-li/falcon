# AGENTS.md

## Prose style: ASD-STE100

Write all prose in Simplified Technical English (ASD-STE100). This rule applies
to README files, comments, commit messages, pull request text, documentation,
and chat replies.

### Rules

- Use short sentences. Maximum 20 words for an instruction and 25 words for a description.
- Use one action per sentence. Use the imperative for instructions.
- Use the active voice and simple tenses: present, past, and future.
- Use the passive voice only when the actor is unknown or not important.
- Use common words. Keep one word for one meaning.
- Do not use contractions, jargon, idioms, or slang.
- Do not use vague words. Give the number or the list.
- Do not use the `-ing` form as a noun. Write "Before you install the unit", not "Before installing the unit".
- Do not use noun clusters longer than three nouns.
- Put the condition before the action.
- Use "that" to introduce a clause.
- Write one topic per paragraph.
- Write positively. Use consistent names.
- Do not use a verb as a noun.
- Define an abbreviation on first use.

## Code changes

- Keep changes small and focused on the task.
- Read the existing code and match its patterns before you add new ones.
- Run the relevant tests and linters before you report that a change is complete.
- Report what you changed and what you could not verify.

## Commit format

Use `<tag>: <description>`.

Tags: `fix`, `task`, `feat`, `chore`.

Example: `feat: add a Plaid item limit`.
