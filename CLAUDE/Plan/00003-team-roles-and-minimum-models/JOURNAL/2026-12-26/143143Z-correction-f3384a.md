## 14:31 · correction · 13:25 — unit 1 writes the key in every report

Unit 1 as built writes the `model_verdict` key in every report, null when the launch has no floor or has not been judged yet; it is never absent. The entry it corrects said the key is absent when no floor is declared. A report written before the key existed has none, and the host reads it as null.
