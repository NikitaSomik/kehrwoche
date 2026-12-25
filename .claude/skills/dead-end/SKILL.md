---
name: dead-end
description: Step out of a dead end instead of trying another fix. Use when the same symptom comes back after its fix, the same place is edited a third time, an own change is reverted, three attempts at one problem have failed, or Nikita says "stop, meta-position".
---

# Dead end

Stop editing. Look at how the search went, not at the next fix.

1. Write down three lists: what a fact has verified, what is refuted, what is only assumed.
2. Name the loop that keeps the search going in circles: failed attempts anchoring the
   context, a patch on the symptom instead of a diagnosis, guesses instead of observations.
3. Find the assumption every failed attempt shares, and test it first, by the cheapest
   measurement: a unit test with the SQL layer faked, `task test:integration`, a temporary
   log line, the Telegram Bot API or pgx documentation. Never by a task `CLAUDE.md` marks
   "run manually only": ask Nikita to run it.
4. If a fact is missing, observe it. If the knowledge was there but not used, restate the
   task from scratch. Another guess cures neither.
5. If the context is full of failed attempts, propose a new session and hand it the verified
   facts only, without the attempts or your hypotheses.
6. Tell Nikita in three lines: the loop, the shared assumption, the next step.

Delete temporary tests and log lines afterwards.
