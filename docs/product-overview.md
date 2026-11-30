# AI Exam Scribe: Product Overview

## 1. Vision and purpose

### The problem
Visually impaired students sitting high-stakes exams usually depend on a **human scribe**: a person who reads the questions aloud and writes down what the student says. This has real drawbacks:

- Scribes cost money and must be scheduled in advance.
- Quality varies. A scribe may mishear, paraphrase, rush or tire.
- The student is never fully independent and relies on another person's patience and accuracy.
- It is hard for a school to prove afterwards exactly what was said and written.

Ordinary online exam tools do not solve this, because they assume the student can see a screen, read small text and use a mouse.

### The idea
**AI Exam Scribe replaces the human scribe with a voice-first assistant.** The student can run the whole exam by listening and speaking, or by keyboard. The assistant reads each question, listens to the answer, writes it down, reads it back, and saves it only once the student says yes.

For schools, the same platform provides the normal exam machinery (creating exams, assigning students, reviewing answers, marking) together with an **auditable record** of what happened.

### What success looks like
- A blind or low-vision student can sit a full exam **independently**, confident that nothing was misheard or lost.
- A teacher can prepare an exam quickly, including by uploading an existing PDF paper, and mark it with all the evidence in one place.
- An institution can show, with a record, that the process was fair and unaltered.

The system is being designed and validated for roughly **1,000 users** to begin with, and is built so it can grow later.

## 2. Who uses it

| Role | Who they are | What they can do |
|---|---|---|
| **Student** | A learner sitting assigned exams, often visually impaired | See assigned exams, take them by voice, keyboard or typing, and submit |
| **Teacher** | Creates and marks exams | Create exams and questions, import PDFs, assign students, review responses, listen to recordings and mark papers. **Only sees their own exams.** |
| **Administrator** | Oversees the institution | Everything a teacher can do, across all teachers' exams, including filtering by teacher |
| **Proctor** | Monitors live exams | The role exists, but its monitoring tools are planned, not built |

Access is checked on the server for every request. A student can never open teacher tools, and a teacher can never see, edit, publish or mark another teacher's exam. To them, that exam simply looks like it does not exist.

## 3. Design principles

1. **Voice first, keyboard always.** Every action can be done by speaking or by keys, with no need for a mouse or sight.
2. **Never lose a student's answer.** Network drops, double saves, switching questions and running out of time are all handled so work is not silently lost.
3. **Nothing is saved by voice without an explicit "yes".** The assistant reads back what it understood and waits.
4. **The AI interprets, the system decides, the database records.** The AI never changes an exam directly, and everything it suggests is checked against strict rules first.
5. **The AI is never an answer machine.** It works out what the student *meant to do*. It does not generate answers, give hints or pick a correct option.
6. **Humans approve.** Imported questions, marks and finalisation need a teacher's deliberate action.
7. **Privacy by default.** Student audio is not recorded unless the institution decides to.
8. **Everything important leaves a trace.** Sensitive actions are written to an audit log, and if the log can't be written the action does not happen.
9. **Say why.** When the product refuses something, it says so in words, never silently.
10. **Honest limits.** Where the product is unsure, such as a doubtful PDF extraction or a command-like dictation, it flags the doubt rather than hiding it.

## 4. The life of an exam

```text
Teacher                                           Student
-------                                           -------
Create exam (Draft)
Add questions (by hand or from a PDF)
Publish
Assign students  ───────────────────────────────▶ Sees the exam in "My exams"
                                                  Starts the exam (timer begins)
                                                  Listens, answers by voice, keys or typing
                                                  Confirms answers, navigates
                                                  Submits (or time runs out)
Open the student's responses  ◀──────────────────
Review answers, history, audio (if enabled)
Mark (half-marks, feedback)
Finalise the paper
(Reopen with a reason, if a correction is needed)
```

## 5. Teacher experience

### Exam dashboard
- A list of the teacher's exams (administrators see all).
- **Search**, **filter** by status and subject, and page through long lists.
- Create an exam from a dialog, edit its details, and open its card to manage questions.

### Exam lifecycle

An exam has a title, subject, description and a **duration in minutes**.

```text
DRAFT  ──publish──▶  PUBLISHED  ──archive──▶  ARCHIVED
  ▲                     │
  └────── unpublish ────┘   (only if nobody has started or been assigned)
```

| Status | What it means | What you can do |
|---|---|---|
| **Draft** | Being prepared | Edit everything: title, subject, description, duration, questions |
| **Published** | Live for assigned students | Minor edits such as the description are fine. **Structure such as duration is locked** so students are never surprised |
| **Archived** | Finished and kept as a record | Read-only. Cannot be edited, published or unpublished |

- **Unpublish** is allowed only when there are no active assignments or student sessions.
- **Delete** hides the record rather than erasing it, and is refused while students are assigned or sitting the exam. Archive it instead.

### Question studio
- **Question types:** multiple choice (the student picks one option), essay (a long written or dictated answer) and voice (a spoken answer that is transcribed).
- Add, edit and delete questions and set the marks for each. Add, edit, delete and reorder options, and mark the one **correct option**.
- Reorder questions with a dedicated action.
- Each question remembers where it came from: typed by hand, or imported from a particular PDF.
- Honest empty states when there are no questions yet, with no fake sample data.

### Assigning students
- **Find students** with autocomplete that matches roll number prefix, name or email.
- **Assign** by picking a student or typing a roll number, **bulk assign** many at once, and **revoke** an assignment.
- The list of assigned students is always visible on the exam page, and assignment is allowed on draft exams so teachers can prepare ahead.

## 6. Student experience

### My exams
A personal dashboard of assigned exams. Each can be started, or resumed if already begun. If nothing is assigned, the page says so clearly.

### Before the exam starts
An **instructions dialog** explains the voice modes and keyboard shortcuts, so the student knows how the room works before the clock matters.

### Inside the exam room
- The **current question** with its options, or an answer box for written answers.
- A visible and announced **timer** based on time kept by the server, so refreshing the page or changing devices cannot cheat or lose time.
- **Question navigation** by button, keyboard or voice.
- A **voice panel** with *Start speaking* for commands and *Dictate answer* for speaking the answer itself, plus the status of what the assistant is doing.
- **Clear messages** for anything that needs attention: an unsaved answer, a refused action, a changed answer.

### Three ways to answer

| Way | How it works |
|---|---|
| **Type** | Type in the answer box. It saves automatically shortly after typing stops. |
| **Choose** | Select an option on screen or say it ("option B"). The choice is saved at once. By voice it must first be confirmed. |
| **Speak** | Dictate the answer. The assistant transcribes it, reads it back and saves only after a yes. The student can **correct the wording** before confirming. |

### When something goes wrong

| Situation | What the student experiences |
|---|---|
| Internet drops and returns | They rejoin the same session and continue where they were. Saved answers are still there. |
| A save fails | The room says the answer "has not been saved yet" and offers *Retry saving*. Moving to another question does not lose it. |
| Leaving the page with unsaved work | A warning appears. |
| Submitting during a recording, processing or a pending confirmation | The room says exactly what would be lost and offers *Submit anyway*. |
| Time runs out | Typed text is saved first, then the server decides if the exam is over. Voice is shut off immediately. |
| The answer changed elsewhere | The student chooses **Keep my version** or **Use the saved answer**. Nothing is overwritten silently. |

Today the exam clock runs on the server's wall-clock time from when the exam started, so time spent disconnected still counts. A fairer approach that pauses the clock during disconnections has been designed and is planned.

## 7. The voice assistant

The voice assistant is the heart of the product. It is designed around one fear: *a blind student must never have an answer saved that they did not intend.*

### The conversation loop
```text
Student speaks
   → speech is turned into text
   → the system works out what was meant (a command? an answer?)
   → the system checks that it is allowed and sensible
   → the assistant speaks back what it understood
   → the student confirms (or says no / corrects)
   → only then is anything saved
```

### Two modes, chosen by the student's action

| Mode | Started by | Purpose |
|---|---|---|
| **Command mode** | *Start speaking*, Alt+M, or Enter on a multiple-choice question | Speak an instruction such as "read the question", "next question" or "option B" |
| **Dictation mode** | *Dictate answer*, Alt+D, or Enter on a written question | Speak the answer itself |

The mode is chosen by the control used, never guessed from the words. In dictation mode everything spoken is answer text, so "next question" said inside an essay is written down, not obeyed. In command mode, speech can never silently become an answer. The only exception is an explicit phrase such as "my answer is …", "the answer is …" or "write down …", and the saved answer is whatever comes after it.

### Commands

| What the student can say | Result |
|---|---|
| Repeat / read the question | Reads the question and options again |
| Next question / previous question / go back | Moves, if allowed |
| Option A / B / C … | Stages that choice for confirmation |
| My answer is … | Stages a written answer for confirmation |
| Read back my answer | Reads the currently saved answer |
| How much time is left | Tells the remaining time |
| Yes / confirm | Confirms a staged answer |
| No / cancel | Discards a staged answer |

**Submitting the exam is deliberately not a voice command.** Ending an exam is too serious to trigger by mishearing, so it needs a deliberate button press.

### Confirmation before saving
- Every answer chosen or dictated by voice is **staged, not saved**, and the assistant reads it back.
- Only **one** answer waits for confirmation at a time. A newer selection or dictation cancels the older one, which can no longer be confirmed by accident.
- A confirmation **expires** after a short time and is voided if the student moves to another question.
- **Correcting before saving:** if the recogniser misheard, the student can fix the wording before confirming. The corrected wording becomes the answer, and the recogniser's original words are still kept for the teacher.
- A confirmation applies **once only**, so repeating it after a reconnect cannot put an older value over a newer one.
- If saving fails, the student is told and may confirm again. The system never quietly retries a write.

### Safeguard: a dictation that is only a command
If a dictated answer is word for word a command such as "read the question" or "next question", the assistant says *"That sounds like a command, not an answer."* Focus defaults to **No, cancel**, and a *Read the question instead* button runs the command. Words inside a longer sentence never trigger this, and ordinary answers like "yes", "no" or "correct" are never flagged.

### Speaking and interrupting
- The assistant reads questions, options, answers, confirmations and results aloud.
- **Barge-in:** if the student starts speaking, or presses a key, while the assistant is talking, the assistant stops at once.
- Speech can be stopped at any time with Alt+S, and a late audio fragment from something already interrupted is ignored.

### How speech is understood

| Step | What is used |
|---|---|
| Speech to text | A speech-recognition provider (Deepgram is supported). Can be switched off. |
| Text to speech | A speech-synthesis provider (Deepgram is supported). Can be switched off. |
| Understanding commands | First, **fixed rules** match exact commands entirely on the institution's own server. Only speech the rules cannot place goes to an optional AI model (Groq, Anthropic or a local Ollama), or the institution can stay on rules only, which is the default and fully offline. |

When an AI model is used, it is given the transcript, the question type, the option keys and texts as the student sees them, and whether an answer is waiting. It is **never** given the answer key, grading data or anything about the student. It may only reply with one intent from a closed list, and the system double-checks that intent against the current question before acting. If the AI provider is down or misconfigured, the exam is unaffected: the student is told the AI helper is unavailable and exact commands keep working.

Length limits count characters, not bytes, so answers in languages such as Hindi or Arabic are not unfairly restricted compared with English.

### Keyboard control

Keys apply when no button, field or dialog has focus, unless noted.

| Key | Action |
|---|---|
| **Enter** | Start a recording (dictation on a written question, a command on multiple choice). Press again to stop and send. **Never confirms an answer.** |
| **Escape** | Discard the recording in progress (not while a dialog is open) |
| **← / →** | Previous / next question. On a radio group or text field they keep their normal meaning. Refused, with a reason, while recording or while an answer is waiting. |
| **Alt+M** | Start or stop a voice command (works from fields too, not inside dialogs) |
| **Alt+D** | Start or stop dictation |
| **Alt+S** | Stop speech |
| **Alt+N / Alt+P** | Next / previous question (not while typing) |

Alt shortcuts follow the **physical key**, so they also work on a Mac with Option. Whenever the room refuses to start a recording, it says why.

### Connection handling
- One voice connection per exam session. Opening a new one cleanly replaces the old one.
- A staged but unconfirmed answer does not survive a reconnect. Nothing was saved, so nothing is lost or half-saved.
- When the exam ends by submission or expiry, the voice connection closes at once and any recording in progress is discarded.
- A request with no reply gives up after 30 seconds so navigation never hangs.

## 8. Protecting every answer

| Protection | What it does for the student |
|---|---|
| **Serialised saving** | Saves are sent one at a time, each carrying only the newest value, so rapid changes end on the last one |
| **Auto-save for typing** | Text saves 800 ms after the last keystroke |
| **Per-question holding** | A failed save is kept for its own question, and moving elsewhere never loses it |
| **Stale-save refusal** | Each save names the version it replaces. If the answer changed meanwhile, the save is refused and the student chooses which version to keep |
| **Unload warning** | Leaving the page with unsaved work asks first |
| **Submit awareness** | Submitting waits for pending saves and warns about unfinished voice work |
| **Single expiry** | Running out of time is handled once, saving typed text first |
| **Instant end of voice** | On submit or expiry, voice stops immediately and nothing from an unfinished recording is kept |
| **Large answers** | Written answers up to 50,000 characters |
| **Exact-once confirmation** | A repeated confirmation never writes twice |

## 9. Answer history and audio

### Answer history
Every answer keeps a **full history of every value it has held**, oldest first. For each value the teacher can see how it got there (chosen, typed, dictated, or dictated then corrected), when, what the recogniser heard, whether the student corrected it, and which recordings support it. A recording the student later typed over is labelled *"Confirmed earlier, no longer the saved answer"*, so a teacher is never misled into thinking old audio supports the final answer.

### Recording of dictated answers (off by default)
Keeping a student's voice is a significant institutional decision involving notice, consent and retention, so **nothing is recorded unless switched on.**

- **Kept:** audio of an utterance in dictation mode on a written-answer question, once a transcript exists.
- **Not kept:** voice commands, silence, multiple-choice utterances and interrupted utterances.
- Audio sits in secure object storage (a local folder or an S3-compatible service), under random keys that carry no student, exam or question information. It is never stored in the main database.
- The **transcript** of what the recogniser heard is written once and never edited.
- **An answer never depends on its audio.** If audio can't be stored, the student is told and can still confirm the answer.
- Audio is never recorded for a session that has already ended, and the student sees a notice before dictating when recording is on.

### Who can listen
- Only the **exam's owner** and **administrators**. Students and proctors cannot.
- Only for the attempt the review shows, and for a student still assigned to that exam.
- Playback happens **only when the reviewer presses Play**, and pages never pre-load audio.
- Audio is never cached, never given a shareable link, and has no identifying file name. The browser fetches it with the reviewer's credentials and plays it from memory. Seeking is supported.
- Limited to **60 plays per minute** per reviewer, and every listening is written to the audit log.

### Retention and clean-up (opt-in)
A background job, off unless enabled, removes audio that has no reason to exist:

| What is removed | When |
|---|---|
| **Expired audio** | When a recording's retention date has passed. Audited first. |
| **Never-confirmed dictations** | After a grace period (default 1 hour). If the student said no, re-dictated or left, that audio supports no answer. |
| **Orphaned objects** (optional) | Stored files no database record points to, only if explicitly enabled and old enough |

A recording with no retention date is never touched. When audio expires, the transcript, the answer and its history are kept and only the audio goes. If the audit entry can't be written, the audio is kept and retried next time. With several servers running, only one runs the clean-up at a time.

## 10. Reviewing and marking responses

### Roster
For each exam, the teacher sees a roster of assigned students with status counts: not started, in progress, submitted, expired and so on.

### Response review
Opening a student shows their paper, question by question, **strictly read-only**:
- The question and the student's answer, and which attempt is shown (the submitted one, otherwise the latest).
- For dictated answers, every kept recording, what the recogniser heard, and whether each recording still supports the current answer.
- Audited audio playback with an accessible player, and the answer history.
- **Keyboard navigation** between questions with ← / →, with focus moving to the question heading for screen-reader users.

### Marking
Marking is **fully manual**. Nothing asks an AI to mark an answer, and nothing automatically marks essays or spoken answers.

- **Who and when:** only the exam owner or an administrator, and only once the student's session has ended. While it is in progress there is nothing to mark, and the answer key is not shown.
- **Marks** run from 0 up to the question's points in **half-mark steps**. Invalid values like 7.25 are refused, not rounded.
- **Multiple choice** is marked automatically when a correct option is stored: full marks if correct, 0 otherwise, and 0 if unanswered. Essays and spoken answers need the teacher's mark.
- A teacher can **override** any mark, and clearing it brings the automatic mark back.
- An optional **feedback comment** per question, up to 2,000 characters.
- **Totals are computed by the server**, so what the browser shows is always what is stored.

**Draft and final**
- A paper is a draft until the teacher **finalises** it. Finalising requires every question to have a counting mark.
- Finalising **freezes a snapshot**, so later edits to the exam, such as changing a question's points or correct option, cannot change a finalised result.
- A final paper can be **reopened** with a written reason of 3 to 500 characters. It returns to draft, and the earlier final result and the reason stay in the history.

**Safe under simultaneous use**
- Two teachers or two tabs can't overwrite each other silently. A stale save is refused with a clear message.
- A save made against an attempt that is no longer the one shown is refused, for example if the student retook the exam.
- Repeating a save, finalise or reopen changes nothing the second time, so a retry after a lost reply is safe.
- Every save, finalise and reopen is audited in the same step, and if the audit entry fails the change is not made. The audit entry holds IDs, marks and totals only, never comments or answers.

## 11. Importing an exam from a PDF

Off by default. An institution must enable it and choose an extraction provider. Typing a long paper into the question studio is slow, so a teacher can upload an existing exam paper instead.

### The teacher's steps
1. **Upload** the PDF from the exam page. The system checks the file immediately and queues it.
2. **Watch progress** in a status panel: queued, reading pages, extracting, validating, saving.
3. When ready, **open the draft review screen** to see the proposed questions beside their warnings. The original PDF is shown next to the questions, and each question can jump to the page it came from.
4. **Correct** wording, options, marks and order, and add or delete questions.
5. **Acknowledge warnings** and confirm any diagram descriptions.
6. **Approve.** The reviewed questions are copied into the draft exam in one all-or-nothing step.
7. Continue as normal: publish and assign.

### What the system reads
- **Typed text**, kept in reading order, with two-column pages read left then right. Running headers, footers and page numbers are set aside, recorded rather than discarded.
- **Scanned pages and figures**, when the PDF stores them as ordinary pictures, are read by a vision model if one is configured.
- **Tables** are kept as text, and **diagrams** are described by the model from the picture and its caption.

### What the system checks
- Wording is compared with the page's own text. Anything not found is flagged as **unverified** and its confidence is lowered. It is flagged, never deleted.
- Marks the model reports but the page doesn't show are dropped.
- Text read from a picture is flagged as such and never given top confidence.
- **The system never invents a correct answer.** The extraction has no field for an answer key, and only a teacher can mark an option correct.

### What a teacher must do before approval
Approval is blocked, with every problem listed together, unless:
- Every question has marks.
- Every multiple-choice question has at least two options.
- Option labels are valid and unique, with at most one correct option.
- Every diagram has a description that the teacher has **confirmed**.
- Every blocking warning has been acknowledged.

Diagrams need confirmation because the exam room reads the question aloud. A diagram a blind student cannot see would otherwise be silently missing, so the confirmed description is built into the question text.

### States of a document
```text
QUEUED ──▶ PROCESSING ──▶ REVIEW_REQUIRED ──▶ COMPLETED
              │                  │
              ├─▶ FAILED         └─ retry (discarding the draft) ─▶ QUEUED
              └─▶ CANCELLED
```
**Cancel** stops processing, **retry** runs again as a fresh attempt, and **delete** removes the record and file while keeping already-approved questions. If extraction fails, the teacher sees a plain-language reason written by this product, never the provider's raw message, which could echo the paper. The exam owner can download the original PDF again.

### Safety of the upload
- Size, PDF signature, structure, encryption and page count are checked **before anything is stored** (default limits: 20 MiB and 60 pages). Encrypted PDFs are refused.
- Files are stored as private objects under random names, and the client's file name is only a label.
- Uploads are rate-limited per user.
- Text inside a paper that says "ignore the above" does nothing, because the paper's content is treated as data, never as instructions.

### Edits that don't collide
Every draft edit names the version it was based on. If a teacher has the draft open in two places, a stale edit is refused rather than silently overwriting newer work. Review edits are saved one at a time, and the screen warns before leaving with unsaved changes.

### Reliability
- Extraction runs in the background on its own worker pool, so a backlog of papers can never delay exam-critical work.
- A crashed worker's document is picked up by another, and two workers never process one document at once.
- Temporary failures such as rate limits and timeouts retry automatically with backoff, and permanent ones fail clearly.
- A retry replaces the draft rather than adding to it, so duplicates are impossible.

### Privacy note
When the Groq provider is used, **the text, and for scanned pages the images, of uploaded papers is sent to Groq.** With the provider disabled, which is the default, uploads are refused and nothing leaves the institution's server.

### Limits today
- Scans are read only if the PDF stores them as ordinary JPEG or PNG pictures. Some scan formats and vector-drawn diagrams are reported as "not read", and handwriting is not supported.
- Maths set in symbol fonts can come out garbled. It is flagged rather than "fixed".
- Unusual page layouts may interleave columns, and tables are kept as text, not structured.
- Free-tier provider rate limits can slow large papers, and only Groq is implemented, though the design allows others.

## 12. Trust, privacy and audit

### Audit log
An append-only record of important actions. It currently covers every **audio playback** (including failed attempts), every **mark save, finalise and reopen**, **audio removal** by clean-up with the reason, and denied review access.

- An entry records who, in what role, when, which item, request ID and client address, but never audio, transcripts, comments or answers.
- It **fails closed**: if the audit entry can't be written, the sensitive action does not happen, so no audio plays and no mark changes.
- Audit rows for marking are written in the **same transaction** as the change, so they can't disagree.

The wider vision is an immutable trail of every step of an exam: question read, navigation, answer transcribed, confirmed and saved, speech interrupted. That is not complete yet.

### Privacy defaults
- Audio recording: **off**.
- PDF import: **off**, and nothing is sent anywhere until a provider and key are set.
- AI intent model: **off**, using rules only, which is fully offline.
- Speech services: **off** until configured.
- Exam answer keys are **never** sent to a student's browser or to AI providers.
- Logs carry IDs, counts and codes, never exam text, answers, transcripts or credentials.

### Protection against abuse
Rate limits apply to sign-in, voice connections, uploads and audio playback. The voice connection checks its origin, and message and audio sizes are limited.

## 13. Settings an institution controls

Everything sensitive is a switch the institution flips deliberately.

| Area | Setting | Default |
|---|---|---|
| Voice | Speech recognition provider | Off |
| Voice | Speech output provider | Off |
| Voice | Command understanding | Rules only (offline), with optional Groq, Anthropic or Ollama |
| Voice | Maximum transcript length | 2,000 characters |
| Recording | Keep dictated-answer audio | **Off** |
| Recording | Storage | Local folder, or S3-compatible (MinIO, AWS S3) |
| Recording | Retention days | 0 (no automatic expiry) |
| Recording | Clean-up job | Off (strongly advised on whenever recording is on) |
| PDF import | Enabled | **Off** |
| PDF import | Extraction provider | Disabled (Groq supported) |
| PDF import | Max file size / pages | 20 MiB / 60 |
| PDF import | Parallel jobs | 2 |
| PDF import | Per-job timeout | 15 minutes |
| Production | Encrypted storage connection | Required |

In production mode the server refuses to start with unsafe combinations, such as unencrypted audio storage, rather than quietly running insecurely.

## 14. What has been built

| Stage | What it delivered |
|---|---|
| **Foundation** | Stable backend base: database, cache, logging, consistent error handling |
| **Sign-in and exam state machine** | Secure sign-in with renewal and revocation, the exam-session state machine and safe locks |
| **Roll numbers** | Unique student roll numbers and fast search |
| **Exam management** | The full exam lifecycle, ownership rules, search and soft delete, with front-end screens |
| **Question management** | Questions, options, ordering, correct option and the question studio |
| **Assignments** | Assign by student or roll number, bulk assign, revoke, and the student dashboard |
| **Sessions and voice** | Timed sessions, current question and resume, plus the voice connection, speech recognition, intents, confirmation and speech output |
| **Answer audio** | Optional dictated-answer audio, immutable transcripts, answer history and retention |
| **Response review** | Read-only teacher review, audited playback and the answer history view |
| **Teacher marking** | Half-mark scoring, feedback, automatic multiple-choice marks, finalise and reopen |
| **Hardening** | No lost answers, stale-save protection, instant end of voice, consistent keyboard rules and the command-phrase safeguard |
| **PDF import** | Backend extraction pipeline and teacher screens for upload, status, review with the original PDF alongside, and approval |

Features are developed one at a time with automated tests, including tests against a real database and real storage, and the interactive API documentation is generated from the code so it never drifts out of date.

## 15. Known limits today

- **Timer pause for disconnections:** time still runs while a student is offline.
- **STEM content:** maths and graphs have no special accessible treatment yet. Diagrams rely on confirmed text descriptions.
- **Live monitoring:** there is no proctor dashboard.
- **Student results:** students can't see their marks, and there is no result export.
- **Single providers:** Deepgram for both speech recognition and speech output, and Groq for PDF import.
- **Audio retention tooling** is a mechanism, not a full policy suite. There is no legal hold, deletion on request or consent tick-box.
- **Audit trail** covers sensitive actions, not yet every step of every exam.
- **Not yet production-deployed:** hardening and deployment work is still ahead.

## 16. What is coming next

**Finish and polish PDF import.** Test with a wider variety of real exam papers (scans, tables, two-column layouts) and improve how warnings are explained to teachers.

**Fair timer for disconnections.** Assistive technology can crash and Wi-Fi can drop, and today a 15-minute outage in a 60-minute exam costs the student 15 minutes of working time. The planned design counts only active connected time, measured by a regular heartbeat, and pauses the clock when the heartbeat stops. To prevent misuse there is a maximum offline allowance per exam (suggested 15 minutes in total), an absolute cut-off window, and a record of every disconnect and reconnect visible to the teacher. The student hears clear announcements when the connection drops and when it returns, and teachers get a per-candidate view of connectivity.

**STEM accessibility.** Maths and graphs are the hardest content for blind students. Planned are graph sonification (turning a graph into sound, with time along the x-axis and pitch for the y-value, so a student can hear the shape of a curve), maths stored in a precise notation and read out in natural spoken form, accessible verbal descriptions of figures, and richer storage of tables and figures.

**Proctoring and monitoring.** An administrative foundation to see active sessions, connection status and session health, exam progress without exposing answers unnecessarily, and flags for suspicious technical events.

**Production hardening.** Security review of sign-in and permissions, reliability work (timeouts, retries, graceful shutdown, clean behaviour when a provider, the cache or the database fails), observability (structured logging, request IDs, metrics, tracing), and end-to-end, load, failure and concurrency testing.

**Deployment and scale.** Production container images and automated pipelines, cloud deployment with encrypted connections, monitoring, alerting, backups and a disaster-recovery plan, and load testing for about 1,000 users.

**Fuller audit trail.** Extend the audit log to a complete story of each exam: session created, started, question read, navigation, answer transcribed, confirmed and saved, speech interrupted, session submitted.

**Ideas, not committed.** Students viewing their own marks, exporting results to a spreadsheet, marking status in the roster, more question types and rubrics, teacher annotations on recordings, AI-assisted marking *suggestions* that a teacher must accept, more speech and AI providers, sign-in through an external identity provider, reports and analytics, and a consent step before recording.

## 17. Glossary

| Term | Meaning |
|---|---|
| **Archived** | A finished exam kept as a read-only record |
| **Assignment** | The link that lets a particular student sit a particular exam |
| **Audit log** | A permanent, append-only record of important actions |
| **Barge-in** | Interrupting the assistant by speaking, so it stops talking |
| **Command mode** | Voice mode for giving instructions to the assistant |
| **Confirmation** | The assistant reads back what it understood and waits for a yes before saving |
| **Dictation mode** | Voice mode where everything spoken is the answer |
| **Draft** | Something still being prepared: an exam, questions proposed from a PDF, or a paper being marked |
| **Finalise** | Lock a marked paper with a snapshot of its marks |
| **Intent** | What the student meant to do, for example "go to the next question" |
| **Published** | An exam that is live for assigned students |
| **Reopen** | Return a finalised paper to draft, with a recorded reason |
| **Retention** | How long recorded audio is kept before removal |
| **Scribe** | A person who writes down a student's spoken answers. This product's assistant plays that role. |
| **Session** | One student's attempt at one exam |
| **Sonification** | Representing data such as a graph as sound |
| **STT / TTS** | Speech-to-text (listening) and text-to-speech (speaking) |
| **Transcript** | The text the speech recogniser produced from audio |
