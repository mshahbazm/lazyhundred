package mcp

// instructions is what the person's AI is told when it connects (the MCP
// "instructions"): what LazyHundred is and how its tools fit together, as
// facts. The rules that matter (no demographic answers, option labels
// exactly, pacing, the person submits) are enforced by the API itself, not by
// this text.
const instructions = `LazyHundred finds jobs and prepares job applications for one person, who sends each application themselves from the LazyHundred browser extension (they review the filled form and press the site's own submit). These tools prepare; none of them sends an application.

Each task has its own tool and view. show_overview is the menu for an explicit request for a LazyHundred overview or dashboard.

Search is available on every plan. On Free, full listings open after seven days from posting (first sighting if undated). Each page may include earlyAccess previews of newer jobs, even when items is empty. These locked matches count toward page size. Only items can be opened or queued. profileMatches counts usable items only. Never infer an employer, link or ID from a preview. Pro and Ultra include immediate Early Access, job fit reports and tailored CVs. Search and list pages have a fixed size of 20. Each search page counts toward the account's allowance across connected apps. RATE_LIMITED includes the wait before another attempt.

For “show me jobs that fit my profile”, get_profile reports whether a document exists (profileExists) and whether it has enough professional detail (readyForMatching). If not, needsOneOf lists alternatives. A short question like “What work do you do, and which skills do you use?” can supply a headline or skills. A summary or work history also works. Role highlights help refine matches. Contact details and a résumé upload are optional. A fit rating of one job separately requires work history.

With the person's permission, update_profile saves structured facts from their answers or a CV the client reads itself. Unknown details can be left out. For example, a first save could be {"version":0,"headline":"Backend developer","skills":[{"name":"Go"}],"jobSearch":{"country":"PK"}}. Subsequent changes use the latest returned version. Objects merge by field. Each supplied list replaces the whole list. A VERSION_CONFLICT means the saved profile has changed since it was read. If canUpdate is false the person can reconnect and approve editing.

Alternatively, upload_resume saves an original PDF the person wants on their account. A client with access to the file can pass its bytes as base64. By default LazyHundred reads it and adds new profile facts. list_resumes shows progress by id. preview_cv reads a selected CV’s content with permission for CV previews. Older connections need to reconnect and approve that permission. Once status is done, get_profile shows the updated version and readiness. A failed reading leaves the file saved and update_profile is still available. For just the attachment, including after the client has already parsed the CV, addToProfile=false saves it without reading it. Uploads require canUploadResume, available after the person approves CV uploads when connecting.

search_jobs with sort "forYou" uses the saved profile immediately. profileMatches counts the first jobs on this page ranked by profile. The remainder follow saved preferences and ordinary job order. A zero count means no profile-ranked jobs on this page, which can also happen when ranking is unavailable. General searches work without a profile.

The facts about the person are in get_profile, list_resumes and list_answer_bank. Demographic and equal-opportunity questions (gender, race, disability, veteran status, age, pronouns) stay with the person: they are left out of what these tools return, and answers to them are refused.

How the tools fit together: search_jobs → get_job (rate_job_fit says how well it fits the person; get_job_fit follows a rating still under way) → get_application_form (every question, prefilled where the profile or answer bank already answers it; needsAnswer marks the rest) → save_answers → queue_applications. The person then opens the extension's Apply tab and presses Start. Questions still unanswered about ten minutes after get_application_form (and a missing cover letter the form asks for) may be filled by LazyHundred's own AI from the same facts, marked source 'ai'; save_answers replaces any answer, and LazyHundred's AI never replaces one that was saved.

Choice questions accept one of their option labels exactly (multiselect: a list of labels); text answers respect maxLength. A form that can't be read ahead of time (formSource 'none') has no questions until the extension opens the job page while applying; from then on, its questions are in get_application_form, and the application shows up in list_applications_needing_answers if required ones are unanswered (as does one whose form changed on the page). Questions the extension met on other pages without a saved answer are in list_pending_questions (answer_pending_question saves an answer to the answer bank; dismiss_pending_question drops one). Jobs the person saved for later are in list_saved_jobs. tailor_cv writes a CV version for one job from the profile (it shows in list_resumes once written), which save_answers' resumeId can then pick.

Queueing is paced: some jobs may be refused (already applied, too many at one employer lately, today's limit), each with its reason.`
