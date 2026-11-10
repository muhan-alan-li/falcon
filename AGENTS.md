# AGENTS.md

## Prose style: ASD-STE100

Write all prose in Simplified Technical English (ASD-STE100). This applies to README files, comments, commit messages, pull request text, documentation, and chat replies.

### Rules

1. Use short sentences. Maximum 20 words for an instruction, 25 words for a description.
2. Use one instruction per sentence.
3. Use the active voice. Name the actor.
4. Use simple verb tenses: present, past, and future. Do not use the perfect tenses.
5. Use the imperative for instructions.
6. Use approved, common words. Use one word for one meaning. Do not use synonyms for variety.
7. Do not use jargon, idioms, or slang. If a technical term is necessary, use the correct term and keep it.
8. Do not use noun clusters longer than three nouns. Write "the pressure of the oil pump", not "oil pump pressure".
9. Do not use the `-ing` form as a noun or after a comma. Write "Before you install the unit, ...", not "Before installing the unit, ...".
10. Do not use contractions. Write "do not", "cannot", "it is".
11. Do not use vague words: "some", "several", "various", "etc.", "and so on". Give the number or the list.
12. Write one topic per paragraph. Maximum six sentences per paragraph.
13. Put the condition before the action. Write "If the test fails, replace the unit."
14. Give each step a number and one action.
15. Do not use the passive voice unless the actor is unknown or not important.
16. Use "that" to introduce a clause. Write "Make sure that the value is correct."
17. Use consistent terminology. Use the same name for the same thing in code, docs, and UI.
18. Write positively. Say what to do, not only what not to do.
19. Do not use a verb as a noun. Write "when you install the app", not "at installation time".
20. Do not use abbreviations unless they are standard and defined on first use.

### Examples

Bad: "The system will have been processing transactions which may have been created by workers before the sync completes."

Good: "Workers write transactions to the database. The client reads them after the sync completes."

Bad: "Before starting the migration, ensure configuration files have been updated by the team."

Good: "Before you start the migration, update the configuration files."

## Code changes

- Keep changes small and focused on the task.
- Read the existing code and match its patterns before you add new ones.
- Run the relevant tests and linters before you report that a change is complete.
- Report what you changed and what you could not verify.
