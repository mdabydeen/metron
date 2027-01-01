package main

const helpText = `Commands:
  /help    show this message
  /config  show the active settings and where they came from
  /reset   clear the conversation history (keeps the system prompt)
  /history show how much conversation is being carried
  /model   list the model profiles, or switch with /model NAME
  /plan    turn plan mode on or off: reading only, no edits or commands
  /diff    show what has changed since the last commit
  /undo    reverse the edits from the last request that made any
  /budget  show the per-turn token limit; /budget 8000 sets it, /budget off removes it
  /map     rebuild the repo map, keeping the conversation
  /save    save this conversation now
  /sessions list saved sessions
  /clear-input-history  forget the requests the up arrow brings back
  /stats   show totals per model; /clear-stats deletes them
  /delete-session <id>  delete one
  /prune-sessions       delete sessions past the configured limits
  /tags    rebuild the ctags symbol index for the current directory
  /exit    quit (also: /quit, exit, quit, Ctrl-D)

Anything else is sent to the model. For several lines, start and end with """.

The model can only see your code through
list_files, find_symbol, search_text and view_slice, and can only change it through
apply_patch, which shows you the diff and waits for your approval.

Ctrl-C cancels a reply in progress; at an idle prompt it quits.`
