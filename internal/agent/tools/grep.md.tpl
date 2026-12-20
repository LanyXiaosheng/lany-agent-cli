Search file contents by regex or literal text; returns matching lines grouped by file, newest files first (max {{ .MaxResults }} matches by default; raise with total_max_matches). Respects .gitignore. Use glob to filter by filename, not contents.

Output marks matches as "Line N: ..." and surrounding context lines as "Line N- ...".
- context sets lines before and after each match; before and after set them individually.
- When there are 1-3 matches and no context was requested, surrounding lines are added automatically, so you often do not need a follow-up read.
- names_only returns just the paths of files with matches.
- Prefer this tool over shell grep: it is faster and its output is bounded.
