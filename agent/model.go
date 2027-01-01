package agent

// SetModel switches to another model and starts a new conversation: the old one
// was fitted to the other model's context window, and its tool calls may be in a
// form the new server rejects.
func (a *Agent) SetModel(client Chatter, contextWindow, reservedOutput int) {
	a.client = client
	a.opts.ContextWindow, a.opts.ReservedOutputTokens = contextWindow, reservedOutput
	a.bytesPerToken = 0
	a.Reset()
}
